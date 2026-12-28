package server

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"linklet/internal/links"
	"linklet/internal/password"
	"linklet/internal/store"
)

const (
	sessionLife = 30 * 24 * time.Hour
	pageSize    = 50
	maxBulk     = 1000
)

type adminHandler func(http.ResponseWriter, *http.Request, store.User)

func (s *Server) adminRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /admin", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Robots-Tag", "noindex")
		s.page(w, http.StatusOK, "admin")
	})
	mux.Handle("GET /admin/{$}", http.RedirectHandler("/admin", http.StatusFound))
	mux.HandleFunc("POST /api/admin/login", s.login)
	mux.HandleFunc("POST /api/admin/logout", s.admin(s.logout))
	mux.HandleFunc("GET /api/admin/session", s.admin(func(w http.ResponseWriter, r *http.Request, u store.User) {
		reply(w, http.StatusOK, map[string]string{"username": u.Username})
	}))
	mux.HandleFunc("GET /api/admin/reports", s.admin(s.listReports))
	mux.HandleFunc("GET /api/admin/blocklists", s.admin(s.listBlocklists))
	mux.HandleFunc("POST /api/admin/blocklists/update", s.admin(s.updateBlocklists))
	mux.HandleFunc("POST /api/admin/blocklists/enable", s.admin(s.enableBlocklist))
	mux.HandleFunc("POST /api/admin/blocklists/rules", s.admin(s.setDomainRule))
	mux.HandleFunc("GET /api/admin/keys", s.admin(s.listKeys))
	mux.HandleFunc("POST /api/admin/keys", s.admin(s.addKey))
	mux.HandleFunc("POST /api/admin/keys/delete", s.admin(s.deleteKey))
	mux.HandleFunc("GET /api/admin/settings", s.admin(s.getSettings))
	mux.HandleFunc("POST /api/admin/settings", s.admin(s.saveSettings))
	mux.HandleFunc("GET /api/admin/links/{id}/stats", s.admin(s.adminStats))
	mux.HandleFunc("GET /api/admin/links", s.admin(s.listLinks))
	mux.HandleFunc("POST /api/admin/links", s.admin(func(w http.ResponseWriter, r *http.Request, u store.User) {
		s.createFor(w, r, u.ID)
	}))
	mux.HandleFunc("POST /api/admin/links/destination", s.admin(s.setDestination))
	mux.HandleFunc("POST /api/admin/links/{action}", s.admin(s.changeLinks))
}

// admin lets a request through only with a valid session.
func (s *Server) admin(next adminHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(s.cookieName())
		if err != nil {
			fail(w, http.StatusUnauthorized, "", "Log in first.")
			return
		}
		u, err := s.store.SessionAdmin(r.Context(), hashToken(c.Value))
		if errors.Is(err, store.ErrNotFound) {
			fail(w, http.StatusUnauthorized, "", "Your session has ended. Log in again.")
			return
		}
		if err != nil {
			s.broken(w, "check session", err)
			return
		}
		next(w, r, u)
	}
}

func (s *Server) broken(w http.ResponseWriter, what string, err error) {
	log.Printf("%s: %v", what, err)
	fail(w, http.StatusInternalServerError, "", "Something went wrong here. Try again in a moment.")
}

// Checked when the username does not exist, so both cases take as long.
var nobody = sync.OnceValue(func() string { return password.Hash(rand.Text()) })

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Username, Password string }
	if !read(w, r, &in) {
		return
	}
	from := s.visitor(r)
	if wait := s.logins.try(from); wait > 0 {
		slowDown(w, "Too many tries.", wait)
		return
	}
	u, err := s.store.Admin(r.Context(), strings.TrimSpace(in.Username))
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.broken(w, "log in", err)
		return
	}
	known := err == nil && u.PasswordHash != ""
	hash := u.PasswordHash
	if !known {
		hash = nobody()
	}
	select {
	case s.hashing <- struct{}{}:
	case <-r.Context().Done():
		return
	}
	right := len(in.Password) <= 1024 && password.Matches(hash, in.Password)
	<-s.hashing
	if !known || !right {
		log.Printf("wrong login from %s", from)
		fail(w, http.StatusUnauthorized, "", "Wrong username or password.")
		return
	}
	token := rand.Text() + rand.Text()
	expires := time.Now().Add(sessionLife)
	if err := s.store.AddSession(r.Context(), hashToken(token), u, expires); err != nil {
		s.broken(w, "start session", err)
		return
	}
	s.logins.succeeded(from)
	s.setCookie(w, token, int(sessionLife.Seconds()))
	reply(w, http.StatusOK, map[string]string{"username": u.Username})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request, u store.User) {
	var in struct{ Everywhere bool }
	if !read(w, r, &in) {
		return
	}
	var err error
	if in.Everywhere {
		err = s.store.EndAllSessions(r.Context(), u.ID)
	} else {
		c, _ := r.Cookie(s.cookieName())
		err = s.store.EndSession(r.Context(), hashToken(c.Value))
	}
	if err != nil {
		s.broken(w, "log out", err)
		return
	}
	s.setCookie(w, "", -1)
	reply(w, http.StatusOK, struct{}{})
}

func (s *Server) secure() bool { return strings.HasPrefix(s.baseURL, "https://") }

func (s *Server) cookieName() string {
	if s.secure() {
		return "__Host-linklet"
	}
	return "linklet"
}

func (s *Server) setCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: s.cookieName(), Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: s.secure(), SameSite: http.SameSiteStrictMode})
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// linkItem is a link as the panel sees it.
type linkItem struct {
	ID        int64  `json:"id"`
	Slug      string `json:"slug"`
	ShortURL  string `json:"short_url"`
	URL       string `json:"url"`
	CreatedAt int64  `json:"created_at"`
	Disabled  bool   `json:"disabled"`
	Clicks    int    `json:"clicks"`
	Permanent bool   `json:"permanent"`
	DeletesAt int64  `json:"deletes_at"` // set once it has expired
	EndsAt    int64  `json:"ends_at"`    // chosen by the maker, or 0
}

func (s *Server) item(r *http.Request, l store.Link) linkItem {
	_, deletes := s.expiry(l)
	return linkItem{l.ID, l.Slug, s.base(r) + "/" + l.Slug, l.URL, l.CreatedAt, l.Disabled, l.Clicks, l.Permanent, deletes, l.ExpiresAt}
}

func (s *Server) listLinks(w http.ResponseWriter, r *http.Request, _ store.User) {
	before, _ := strconv.ParseInt(r.FormValue("before"), 10, 64)
	search := strings.TrimSpace(r.FormValue("q"))
	if len(search) > links.MaxURL {
		search = search[:links.MaxURL]
	}
	// A pasted short link finds itself.
	own := s.base(r) + "/"
	_, site, _ := strings.Cut(own, "://")
	_, pasted, found := strings.Cut(search, "://")
	if !found {
		pasted = search
	}
	if len(pasted) > len(site) && strings.EqualFold(pasted[:len(site)], site) {
		search = pasted[len(site):]
	}
	list, err := s.store.Links(r.Context(), search, before, pageSize+1)
	if err != nil {
		s.broken(w, "list links", err)
		return
	}
	more := len(list) > pageSize
	if more {
		list = list[:pageSize]
	}
	out := make([]linkItem, len(list))
	for i, l := range list {
		out[i] = s.item(r, l)
	}
	reply(w, http.StatusOK, map[string]any{"links": out, "more": more})
}

func (s *Server) setDestination(w http.ResponseWriter, r *http.Request, u store.User) {
	var in struct {
		ID  int64
		URL string
	}
	if !read(w, r, &in) {
		return
	}
	dest, err := s.destination(r, in.URL)
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, "url", err.Error())
		return
	}
	err = s.store.SetURL(r.Context(), in.ID, dest)
	if errors.Is(err, store.ErrNotFound) {
		fail(w, http.StatusNotFound, "", "That link was deleted.")
		return
	}
	if err != nil {
		s.broken(w, "change destination", err)
		return
	}
	log.Printf("admin %s changed the destination of link %d", u.Username, in.ID)
	reply(w, http.StatusOK, map[string]string{"url": dest})
}

func (s *Server) changeLinks(w http.ResponseWriter, r *http.Request, u store.User) {
	action := r.PathValue("action")
	do := map[string]func([]int64) error{
		"disable":   func(ids []int64) error { return s.store.Disable(r.Context(), ids) },
		"enable":    func(ids []int64) error { return s.store.Enable(r.Context(), ids) },
		"delete":    func(ids []int64) error { return s.store.Delete(r.Context(), ids) },
		"revive":    func(ids []int64) error { return s.store.Revive(r.Context(), ids) },
		"permanent": func(ids []int64) error { return s.store.SetPermanent(r.Context(), ids, true) },
		"temporary": func(ids []int64) error { return s.store.SetPermanent(r.Context(), ids, false) },
		"dismiss":   func(ids []int64) error { return s.store.Dismiss(r.Context(), ids) },
	}[action]
	if do == nil {
		fail(w, http.StatusNotFound, "", "There is no such action.")
		return
	}
	var in struct{ IDs []int64 }
	if !read(w, r, &in) {
		return
	}
	if len(in.IDs) == 0 || len(in.IDs) > maxBulk {
		fail(w, http.StatusUnprocessableEntity, "", fmt.Sprintf("Select between 1 and %d links.", maxBulk))
		return
	}
	if err := do(in.IDs); err != nil {
		s.broken(w, action+" links", err)
		return
	}
	log.Printf("admin %s: %s links %v", u.Username, action, in.IDs)
	reply(w, http.StatusOK, struct{}{})
}
