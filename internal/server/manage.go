package server

import (
	"errors"
	"net/http"
	"time"

	"linklet/internal/links"
	"linklet/internal/store"
)

// editTime is how long the destination of a new link can be changed. Longer
// would let people share a harmless link and swap it for a bad one.
const editTime = 15 * time.Minute

// The secret comes after the #, which browsers don't send, so that it does
// not end up in logs or in the Referer header.
func (s *Server) manageURL(r *http.Request, token string) string {
	return s.base(r) + "/manage#" + token
}

type managed struct {
	Slug          string `json:"slug"`
	ShortURL      string `json:"short_url"`
	URL           string `json:"url"`
	CreatedAt     int64  `json:"created_at"`
	EditableUntil int64  `json:"editable_until"`
	Disabled      bool   `json:"disabled"`
	ExpiresAt     int64  `json:"expires_at"` // 0 if it won't
	DeletesAt     int64  `json:"deletes_at"` // set once it has expired
	EndsAt        int64  `json:"ends_at"`    // chosen by the maker, or 0
	ExpireDays    int    `json:"expire_days"`
}

// own reads a request with a manage token and finds its link.
func (s *Server) own(next func(http.ResponseWriter, *http.Request, []byte, store.Link, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Token, URL string }
		if !read(w, r, &in) {
			return
		}
		hash := hashToken(in.Token)
		l, err := s.store.Managed(r.Context(), hash)
		if errors.Is(err, store.ErrNotFound) {
			badManageLink(w)
			return
		}
		if err != nil {
			s.broken(w, "find own link", err)
			return
		}
		next(w, r, hash, l, in.URL)
	}
}

func badManageLink(w http.ResponseWriter) {
	fail(w, http.StatusNotFound, "", "This manage link doesn't work. The short link was deleted, or a part of the address is missing.")
}

func (s *Server) showOwn(w http.ResponseWriter, r *http.Request, _ []byte, l store.Link, _ string) {
	expires, deletes := s.expiry(l)
	reply(w, http.StatusOK, managed{l.Slug, s.base(r) + "/" + l.Slug, l.URL, l.CreatedAt,
		l.CreatedAt + int64(editTime.Seconds()), l.Disabled, expires, deletes, l.ExpiresAt, s.settings.Load().ExpireDays})
}

func (s *Server) changeOwn(w http.ResponseWriter, r *http.Request, hash []byte, _ store.Link, raw string) {
	dest, err := s.destination(r, raw)
	var le *links.Error
	if errors.As(err, &le) {
		fail(w, http.StatusUnprocessableEntity, le.Field, le.Message)
		return
	}
	if err == nil {
		err = s.store.ChangeOwn(r.Context(), hash, dest, time.Now().Add(-editTime).Unix())
	}
	if errors.Is(err, store.ErrNotFound) {
		fail(w, http.StatusForbidden, "url", "The destination can't be changed any more. Delete this link and make a new one.")
		return
	}
	if err != nil {
		s.broken(w, "change own link", err)
		return
	}
	reply(w, http.StatusOK, map[string]string{"url": dest})
}

func (s *Server) deleteOwn(w http.ResponseWriter, r *http.Request, _ []byte, l store.Link, _ string) {
	if err := s.store.Delete(r.Context(), []int64{l.ID}); err != nil {
		s.broken(w, "delete own link", err)
		return
	}
	reply(w, http.StatusOK, struct{}{})
}
