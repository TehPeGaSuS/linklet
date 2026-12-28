package server

import (
	"errors"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"linklet/internal/links"
	"linklet/internal/store"
)

func (s *Server) listBlocklists(w http.ResponseWriter, r *http.Request, _ store.User) {
	lists, rules, err := s.lists.Status(r.Context())
	if err != nil {
		s.broken(w, "list blocklists", err)
		return
	}
	type list struct {
		Name      string `json:"name"`
		Title     string `json:"title"`
		About     string `json:"about"`
		Enabled   bool   `json:"enabled"`
		Domains   int    `json:"domains"`
		UpdatedAt int64  `json:"updated_at"`
		Error     string `json:"error"`
	}
	out := []list{}
	for _, l := range lists {
		out = append(out, list{l.Source.Name, l.Title, l.About, l.Enabled, l.Domains, l.UpdatedAt, l.Error})
	}
	blocked, allowed := []string{}, []string{}
	for d, b := range rules {
		if b {
			blocked = append(blocked, d)
		} else {
			allowed = append(allowed, d)
		}
	}
	slices.Sort(blocked)
	slices.Sort(allowed)
	reply(w, http.StatusOK, map[string]any{"lists": out, "blocked": blocked, "allowed": allowed, "updating": s.lists.Updating()})
}

func (s *Server) updateBlocklists(w http.ResponseWriter, r *http.Request, _ store.User) {
	var in struct{}
	if read(w, r, &in) {
		s.lists.Update()
		reply(w, http.StatusOK, struct{}{})
	}
}

func (s *Server) enableBlocklist(w http.ResponseWriter, r *http.Request, u store.User) {
	var in struct {
		Name    string
		Enabled bool
	}
	if !read(w, r, &in) {
		return
	}
	err := s.lists.Enable(r.Context(), in.Name, in.Enabled)
	if errors.Is(err, store.ErrNotFound) {
		fail(w, http.StatusNotFound, "", "There is no such list.")
		return
	}
	if err != nil {
		s.broken(w, "switch blocklist", err)
		return
	}
	log.Printf("admin %s: blocklist %s on: %v", u.Username, in.Name, in.Enabled)
	reply(w, http.StatusOK, struct{}{})
}

func (s *Server) setDomainRule(w http.ResponseWriter, r *http.Request, u store.User) {
	var in struct{ Domain, Action string }
	if !read(w, r, &in) {
		return
	}
	// Takes a domain, *.domain or a whole link.
	clean, err := links.CleanURL(strings.TrimPrefix(strings.TrimSpace(in.Domain), "*."))
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, "domain", "Enter a domain, such as example.com.")
		return
	}
	parsed, err := url.Parse(clean)
	if err != nil {
		s.broken(w, "read domain", err)
		return
	}
	domain := parsed.Hostname()
	switch in.Action {
	case "block", "allow":
		err = s.lists.SetRule(r.Context(), domain, in.Action == "block")
	case "remove":
		err = s.lists.DeleteRule(r.Context(), domain)
	default:
		fail(w, http.StatusUnprocessableEntity, "", "There is no such action.")
		return
	}
	if err != nil {
		s.broken(w, "change domain rule", err)
		return
	}
	log.Printf("admin %s: %s domain %s", u.Username, in.Action, domain)
	reply(w, http.StatusOK, map[string]string{"domain": domain})
}
