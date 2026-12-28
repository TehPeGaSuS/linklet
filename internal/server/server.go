// Package server answers HTTP requests.
package server

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"

	"linklet/internal/links"
	"linklet/internal/store"
)

const maxBody = 32 << 10

type Server struct {
	store   *store.Store
	dist    fs.FS
	index   []byte
	baseURL string // without a trailing slash, may be empty
	host    string // host name of baseURL
}

// New returns the handler for the whole site. dist is the built front end.
func New(st *store.Store, dist fs.FS, baseURL string) (http.Handler, error) {
	s := &Server{store: st, dist: dist, baseURL: strings.TrimRight(baseURL, "/")}
	if baseURL != "" {
		u, err := url.Parse(s.baseURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" || u.RawQuery != "" {
			return nil, errors.New(`base_url must look like "https://example.com"`)
		}
		s.host = u.Hostname()
	}
	var err error
	if s.index, err = fs.ReadFile(dist, "index.html"); err != nil {
		return nil, errors.New("the front end is not built, run make web first")
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { s.page(w, http.StatusOK) })
	mux.HandleFunc("GET /{slug}", s.follow)
	mux.HandleFunc("GET /", s.notFound)
	mux.HandleFunc("POST /api/links", s.create)
	files := http.FileServerFS(dist)
	mux.HandleFunc("GET /assets/{file}", func(w http.ResponseWriter, r *http.Request) {
		if _, err := fs.Stat(dist, "assets/"+r.PathValue("file")); err != nil {
			s.notFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		files.ServeHTTP(w, r)
	})
	mux.Handle("GET /favicon.svg", files)
	return headers(mux), nil
}

func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; img-src 'self' data:; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) page(w http.ResponseWriter, status int) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(status)
	w.Write(s.index)
}

func (s *Server) notFound(w http.ResponseWriter, r *http.Request) { s.page(w, http.StatusNotFound) }

func (s *Server) follow(w http.ResponseWriter, r *http.Request) {
	dest, err := s.store.Destination(r.Context(), r.PathValue("slug"))
	if errors.Is(err, store.ErrNotFound) {
		s.notFound(w, r)
		return
	}
	if err != nil {
		log.Printf("look up link: %v", err)
		http.Error(w, "Something went wrong here. Try again in a moment.", http.StatusInternalServerError)
		return
	}
	// 302 and no-store: every click reaches us, and edits work at once.
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, dest, http.StatusFound)
}

func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	// Other sites cannot send JSON here without asking first, so this also
	// stops them from making links in a visitor's name.
	if t, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); t != "application/json" {
		fail(w, http.StatusUnsupportedMediaType, "", "Send the link as JSON.")
		return
	}
	var in struct{ URL, Slug string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&in); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			fail(w, http.StatusRequestEntityTooLarge, "url", "That link is too long. The limit is 8192 characters.")
			return
		}
		fail(w, http.StatusBadRequest, "", "That request could not be read.")
		return
	}
	dest, err := links.CleanURL(in.URL, s.host, hostname(r.Host))
	slug := strings.TrimSpace(in.Slug)
	if err == nil && slug != "" {
		err = links.CheckSlug(slug)
	}
	if err == nil {
		slug, err = s.save(r, slug, dest)
	}
	var le *links.Error
	switch {
	case err == links.ErrTaken:
		fail(w, http.StatusConflict, "slug", links.ErrTaken.Error())
	case errors.As(err, &le):
		fail(w, http.StatusUnprocessableEntity, le.Field, le.Message)
	case err != nil:
		log.Printf("create link: %v", err)
		fail(w, http.StatusInternalServerError, "", "The link could not be saved. Try again in a moment.")
	default:
		reply(w, http.StatusCreated, map[string]string{"slug": slug, "short_url": s.base(r) + "/" + slug, "url": dest})
	}
}

// save stores the link under slug, or under a random one if slug is empty.
func (s *Server) save(r *http.Request, slug, dest string) (string, error) {
	if slug != "" {
		err := s.store.Create(r.Context(), slug, dest)
		if errors.Is(err, store.ErrExists) {
			err = links.ErrTaken
		}
		return slug, err
	}
	for range 10 {
		slug = links.RandomSlug()
		if err := s.store.Create(r.Context(), slug, dest); !errors.Is(err, store.ErrExists) {
			return slug, err
		}
	}
	return "", errors.New("no free random slug after 10 tries")
}

func (s *Server) base(r *http.Request) string {
	if s.baseURL != "" {
		return s.baseURL
	}
	if r.TLS != nil {
		return "https://" + r.Host
	}
	return "http://" + r.Host
}

func hostname(hostport string) string {
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		return h
	}
	return hostport
}

func fail(w http.ResponseWriter, status int, field, message string) {
	reply(w, status, map[string]string{"field": field, "error": message})
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
