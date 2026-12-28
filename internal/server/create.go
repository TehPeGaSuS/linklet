package server

import (
	"crypto/rand"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"linklet/internal/links"
	"linklet/internal/store"
)

// maxLife is the longest time after which a link can be told to stop.
const maxLife = 365 * day24

// problem is why a request failed, for the person who sent it.
type problem struct {
	status  int
	field   string
	message string
	wait    time.Duration // if trying again later helps
}

func (p *problem) send(w http.ResponseWriter) {
	p.headers(w)
	fail(w, p.status, p.field, p.message)
}

func (p *problem) headers(w http.ResponseWriter) {
	if p.wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(seconds(p.wait)))
	}
}

// order is what somebody asked for.
type order struct {
	URL, Slug string
	Expires   string // like 12h, 7d or 2w, empty for no fixed end
	owner     int64  // 0 for visitors
	permanent bool   // never expires, unless Expires is set
}

type made struct {
	Slug      string `json:"slug"`
	ShortURL  string `json:"short_url"`
	URL       string `json:"url"`
	ManageURL string `json:"manage_url,omitempty"`
	EndsAt    int64  `json:"ends_at"` // 0 if it has no fixed end
}

// shorten makes a link. Only a valid order gets to admit, which checks whether
// whoever sent it may make a link now. undo is called if nothing came of it.
func (s *Server) shorten(r *http.Request, in order, admit func() (undo func(), p *problem)) (made, *problem) {
	set := s.settings.Load()
	if text := set.pausedText(); in.owner == 0 && text != "" {
		return made{}, &problem{status: http.StatusServiceUnavailable, message: text}
	}
	dest, err := s.destination(r, in.URL)
	slug := strings.TrimSpace(in.Slug)
	if err == nil && slug != "" {
		err = links.CheckSlug(slug)
		// Admins can use the endings they reserved.
		if err == nil && in.owner == 0 && set.isReserved(slug) {
			err = links.ErrReserved
		}
	}
	var life time.Duration
	if err == nil {
		life, err = parseLife(in.Expires)
	}
	if le := (*links.Error)(nil); errors.As(err, &le) {
		return made{}, &problem{status: http.StatusUnprocessableEntity, field: le.Field, message: le.Message}
	}
	undo, p := admit()
	if p != nil {
		return made{}, p
	}
	l := store.NewLink{Slug: slug, URL: dest, Owner: in.owner, Permanent: in.permanent && life == 0}
	out := made{URL: dest}
	if life > 0 {
		l.ExpiresAt = time.Now().Add(life).Unix()
		out.EndsAt = l.ExpiresAt
	}
	if in.owner == 0 {
		token := rand.Text()
		l.Manage = hashToken(token)
		out.ManageURL = s.manageURL(r, token)
	}
	out.Slug, err = s.save(r, l)
	if err != nil {
		undo()
		if err == links.ErrTaken {
			return made{}, &problem{status: http.StatusConflict, field: "slug", message: err.Error()}
		}
		log.Printf("create link: %v", err)
		return made{}, &problem{status: http.StatusInternalServerError, message: "The link could not be saved. Try again in a moment."}
	}
	out.ShortURL = s.base(r) + "/" + out.Slug
	return out, nil
}

func parseLife(text string) (time.Duration, error) {
	text = strings.ToLower(strings.TrimSpace(text))
	if text == "" {
		return 0, nil
	}
	unit := map[byte]time.Duration{'h': time.Hour, 'd': day24, 'w': 7 * day24}[text[len(text)-1]]
	n, err := strconv.Atoi(text[:len(text)-1])
	if err != nil || unit == 0 || n < 1 || n > int(maxLife/unit) {
		return 0, &links.Error{Field: "expires", Message: "Say how long the link should work in hours, days or weeks, like 12h, 7d or 2w. The longest is 365d."}
	}
	return time.Duration(n) * unit, nil
}

func (s *Server) create(w http.ResponseWriter, r *http.Request) { s.createFor(w, r, 0) }

// createFor makes a link from the front page (owner 0) or the panel.
func (s *Server) createFor(w http.ResponseWriter, r *http.Request, owner int64) {
	var in struct {
		URL, Slug, Expires string
		Captcha            solution
	}
	if !read(w, r, &in) {
		return
	}
	out, p := s.shorten(r, order{URL: in.URL, Slug: in.Slug, Expires: in.Expires, owner: owner}, func() (func(), *problem) {
		if owner != 0 {
			return func() {}, nil
		}
		if !s.captcha.accept(in.Captcha) {
			return nil, &problem{status: http.StatusForbidden, field: "captcha", message: captchaMessage}
		}
		wait, undo := s.creations.take(s.visitor(r))
		if wait > 0 {
			return nil, tooMany("Your network made a lot of links.", wait)
		}
		return undo, nil
	})
	if p != nil {
		p.send(w)
		return
	}
	reply(w, http.StatusCreated, out)
}
