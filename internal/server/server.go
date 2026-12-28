// Package server answers HTTP requests.
package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"linklet/internal/blocklist"
	"linklet/internal/clicks"
	"linklet/internal/links"
	"linklet/internal/store"
)

const (
	maxBody      = 32 << 10
	linksPerHour = 20
	linksPerDay  = 60
)

type Server struct {
	handler http.Handler
	store   *store.Store
	dist    fs.FS
	index   []byte
	baseURL string // without a trailing slash, may be empty
	host    string // host name of baseURL
	proxies []netip.Prefix
	logins  *throttle
	captcha *captcha
	// links made per visitor
	creations *limiter
	reports   *limiter
	lists     *blocklist.Manager
	clicks    *clicks.Counter
	settings  atomic.Pointer[settings]
	saving    sync.Mutex    // held while the settings change
	hashing   chan struct{} // limits how many passwords are checked at once
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.handler.ServeHTTP(w, r) }

// New returns the whole site. dist is the built front end.
func New(st *store.Store, lists *blocklist.Manager, counter *clicks.Counter, dist fs.FS, baseURL string, trustedProxies []string) (*Server, error) {
	s := &Server{store: st, lists: lists, clicks: counter, dist: dist, baseURL: strings.TrimRight(baseURL, "/"),
		logins: newThrottle(), captcha: newCaptcha(), creations: newLimiter(linksPerHour, linksPerDay),
		reports: newLimiter(reportsPerHour, reportsPerDay), hashing: make(chan struct{}, 2)}
	for _, p := range trustedProxies {
		prefix, err := parsePrefix(p)
		if err != nil {
			return nil, fmt.Errorf("trusted_proxies: %q is not an address or network", p)
		}
		s.proxies = append(s.proxies, prefix)
	}
	cross := http.NewCrossOriginProtection()
	if baseURL != "" {
		u, err := url.Parse(s.baseURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" || u.RawQuery != "" {
			return nil, errors.New(`base_url must look like "https://example.com"`)
		}
		s.host = u.Hostname()
		if err := cross.AddTrustedOrigin(u.Scheme + "://" + u.Host); err != nil {
			return nil, fmt.Errorf("base_url: %w", err)
		}
	}
	var err error
	if s.index, err = fs.ReadFile(dist, "index.html"); err != nil {
		return nil, errors.New("the front end is not built, run make web first")
	}
	if err := s.loadSettings(context.Background()); err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		set := s.settings.Load()
		if text := set.pausedText(); text != "" {
			s.page(w, http.StatusOK, "home", "paused", text)
			return
		}
		s.page(w, http.StatusOK, "home", "expire", strconv.Itoa(set.ExpireDays))
	})
	s.adminRoutes(mux)
	mux.HandleFunc("GET /{slug}", s.follow)
	mux.HandleFunc("GET /", s.notFound)
	mux.HandleFunc("POST /api/links", s.create)
	mux.HandleFunc("GET /api/captcha", s.getCaptcha)
	mux.HandleFunc("GET /report", func(w http.ResponseWriter, r *http.Request) { s.page(w, http.StatusOK, "report") })
	mux.HandleFunc("POST /api/reports", s.report)
	mux.HandleFunc("GET /manage", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Robots-Tag", "noindex")
		s.page(w, http.StatusOK, "manage")
	})
	mux.HandleFunc("POST /api/manage", s.own(s.showOwn))
	mux.HandleFunc("POST /api/manage/destination", s.own(s.changeOwn))
	mux.HandleFunc("POST /api/manage/revive", s.own(s.reviveOwn))
	mux.HandleFunc("POST /api/manage/stats", s.ownStats)
	mux.HandleFunc("POST /api/manage/delete", s.own(s.deleteOwn))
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
	s.handler = headers(cross.Handler(mux))
	return s, nil
}

func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; img-src 'self' data:; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

// page sends the front end and tells it which page to show, in data-page.
// data is more names and values, for example the destination for a warning.
func (s *Server) page(w http.ResponseWriter, status int, name string, data ...string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(status)
	attrs := `<html data-page="` + name + `" `
	for i := 0; i < len(data); i += 2 {
		attrs += "data-" + data[i] + `="` + html.EscapeString(data[i+1]) + `" `
	}
	w.Write(bytes.Replace(s.index, []byte("<html "), []byte(attrs), 1))
}

func (s *Server) notFound(w http.ResponseWriter, r *http.Request) {
	s.page(w, http.StatusNotFound, "missing")
}

func (s *Server) follow(w http.ResponseWriter, r *http.Request) {
	// A plus at the end shows where the link goes. Slugs never contain one.
	slug, look := strings.CutSuffix(r.PathValue("slug"), "+")
	to, err := s.store.Destination(r.Context(), slug, s.settings.Load().WarnAfter)
	switch {
	case errors.Is(err, store.ErrNotFound):
		s.notFound(w, r)
		return
	case errors.Is(err, store.ErrDisabled):
		s.page(w, http.StatusGone, "disabled")
		return
	case errors.Is(err, store.ErrDeleted):
		s.page(w, http.StatusGone, "deleted")
		return
	case errors.Is(err, store.ErrExpired):
		s.page(w, http.StatusGone, "expired", "expire", strconv.Itoa(s.settings.Load().ExpireDays),
			"until", strconv.FormatInt(to.ExpiredAt+int64(store.Grace.Seconds()), 10))
		return
	case err != nil:
		log.Printf("look up link: %v", err)
		http.Error(w, "Something went wrong here. Try again in a moment.", http.StatusInternalServerError)
		return
	}
	if look {
		w.Header().Set("X-Robots-Tag", "noindex")
		s.page(w, http.StatusOK, "preview", "to", to.URL, "short", s.base(r)+"/"+slug,
			"made", strconv.FormatInt(to.CreatedAt, 10), "warn", strconv.FormatBool(to.Warn))
		return
	}
	if v, ok := clicks.Read(r, s.host, hostname(r.Host)); ok {
		s.clicks.Add(to.ID, v)
	}
	if to.Warn {
		w.Header().Set("X-Robots-Tag", "noindex")
		s.page(w, http.StatusOK, "warning", "to", to.URL)
		return
	}
	// 302 and no-store: every click reaches us, and edits work at once.
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, to.URL, http.StatusFound)
}

// read decodes a JSON request into v. On failure it answers and returns false.
func read(w http.ResponseWriter, r *http.Request, v any) bool {
	// Other sites cannot send JSON here without asking first, so this also
	// stops them from acting in a visitor's name.
	if t, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); t != "application/json" {
		fail(w, http.StatusUnsupportedMediaType, "", "Send the request as JSON.")
		return false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(v); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			fail(w, http.StatusRequestEntityTooLarge, "url", "That is too long. The limit for a link is 8192 characters.")
		} else {
			fail(w, http.StatusBadRequest, "", "That request could not be read.")
		}
		return false
	}
	return true
}

func (s *Server) create(w http.ResponseWriter, r *http.Request) { s.createFor(w, r, 0) }

// createFor makes a link. Admins are not limited, visitors (owner 0) are.
func (s *Server) createFor(w http.ResponseWriter, r *http.Request, owner int64) {
	var in struct {
		URL, Slug string
		Captcha   solution
	}
	if !read(w, r, &in) {
		return
	}
	set := s.settings.Load()
	if text := set.pausedText(); owner == 0 && text != "" {
		fail(w, http.StatusServiceUnavailable, "", text)
		return
	}
	dest, err := s.destination(r, in.URL)
	slug := strings.TrimSpace(in.Slug)
	if err == nil && slug != "" {
		err = links.CheckSlug(slug)
		// Admins can use the endings they reserved.
		if err == nil && owner == 0 && set.isReserved(slug) {
			err = links.ErrReserved
		}
	}
	var le *links.Error
	if errors.As(err, &le) {
		fail(w, http.StatusUnprocessableEntity, le.Field, le.Message)
		return
	}
	undo := func() {}
	if owner == 0 {
		if !s.captcha.accept(in.Captcha) {
			badCaptcha(w)
			return
		}
		var wait time.Duration
		if wait, undo = s.creations.take(s.visitor(r)); wait > 0 {
			slowDown(w, "Your network made a lot of links.", wait)
			return
		}
	}
	var token string
	var manage []byte
	if owner == 0 {
		token = rand.Text()
		manage = hashToken(token)
	}
	slug, err = s.save(r, slug, dest, owner, manage)
	switch {
	case err == links.ErrTaken:
		undo()
		fail(w, http.StatusConflict, "slug", links.ErrTaken.Error())
	case err != nil:
		undo()
		log.Printf("create link: %v", err)
		fail(w, http.StatusInternalServerError, "", "The link could not be saved. Try again in a moment.")
	default:
		out := map[string]string{"slug": slug, "short_url": s.base(r) + "/" + slug, "url": dest}
		if token != "" {
			out["manage_url"] = s.manageURL(r, token)
		}
		reply(w, http.StatusCreated, out)
	}
}

// destination checks a link someone wants to shorten.
func (s *Server) destination(r *http.Request, raw string) (string, error) {
	dest, err := links.CleanURL(raw, s.host, hostname(r.Host))
	if err != nil {
		return "", err
	}
	if v := s.lists.Check(dest); v != blocklist.Fine {
		return "", &links.Error{Field: "url", Message: v.Message()}
	}
	return dest, nil
}

// save stores the link under slug, or under a random one if slug is empty.
func (s *Server) save(r *http.Request, slug, dest string, owner int64, manage []byte) (string, error) {
	if slug != "" {
		err := s.store.Create(r.Context(), slug, dest, owner, manage)
		if errors.Is(err, store.ErrExists) {
			err = links.ErrTaken
		}
		return slug, err
	}
	for range 10 {
		slug = links.RandomSlug()
		if s.settings.Load().isReserved(slug) {
			continue
		}
		if err := s.store.Create(r.Context(), slug, dest, owner, manage); !errors.Is(err, store.ErrExists) {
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
