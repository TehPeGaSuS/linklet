package server

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"net/netip"
	"strings"
	"unicode/utf8"

	"linklet/internal/store"
)

const (
	apiPerDay  = 10
	apiTotal   = 200
	maxKeys    = 100
	maxKeyName = 60
)

// apiHelp is what GET /api shows.
func (s *Server) apiHelp(w http.ResponseWriter, r *http.Request) {
	set := s.settings.Load()
	keyless := fmt.Sprintf("You don't need a key for %d links a day.", set.APIPerDay)
	if set.APIPerDay == 0 {
		keyless = "This site only takes links from programs with a key."
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	fmt.Fprintf(w, `Shorten a link from a program or the command line:

    curl --data-urlencode "url=https://example.com/a/long/link" %[1]s/api

The answer is the short link. %[2]s

You can also send:

    slug      the ending you want, instead of a random one
    expires   when the link should stop working, like 12h, 7d or 2w

    curl --data-urlencode "url=https://example.com/" -d slug=my-link -d expires=7d %[1]s/api

The X-Manage-Link header of the answer has the secret link to change or delete
your short link. Add -i to see it.

With a key from the people who run this site:

    curl -H "Authorization: Bearer YOUR_KEY" --data-urlencode "url=https://example.com/" %[1]s/api

You can send JSON instead. To get JSON back, with everything in it, add:

    -H "Accept: application/json"

If something goes wrong, the status is 400 or higher and the answer says why.
`, s.base(r), keyless)
}

func (s *Server) api(w http.ResponseWriter, r *http.Request) {
	out, keyed, p := s.apiLink(w, r)
	asJSON := strings.Contains(r.Header.Get("Accept"), "application/json")
	if asJSON {
		if p != nil {
			p.send(w)
			return
		}
		reply(w, http.StatusCreated, out)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if p != nil {
		p.headers(w)
		w.WriteHeader(p.status)
		fmt.Fprintln(w, p.message)
		return
	}
	if !keyed {
		w.Header().Set("X-Manage-Link", out.ManageURL)
	}
	w.WriteHeader(http.StatusCreated)
	fmt.Fprintln(w, out.ShortURL)
}

func (s *Server) apiLink(w http.ResponseWriter, r *http.Request) (out made, keyed bool, p *problem) {
	var key store.Key
	if auth := r.Header.Get("Authorization"); auth != "" {
		scheme, token, _ := strings.Cut(auth, " ")
		err := store.ErrNotFound
		if strings.EqualFold(scheme, "bearer") {
			key, err = s.store.UseKey(r.Context(), hashToken(strings.TrimSpace(token)))
		}
		if errors.Is(err, store.ErrNotFound) {
			return out, false, &problem{status: http.StatusUnauthorized, message: "This key doesn't work. Check it, or ask for a new one."}
		}
		if err != nil {
			log.Printf("check key: %v", err)
			return out, false, &problem{status: http.StatusInternalServerError, message: "Something went wrong here. Try again in a moment."}
		}
		keyed = true
	}
	perDay := s.settings.Load().APIPerDay
	if !keyed && perDay == 0 {
		return out, false, &problem{status: http.StatusUnauthorized, message: "You need a key for this. Send it as: Authorization: Bearer YOUR_KEY"}
	}
	in, p := apiOrder(w, r)
	if p != nil {
		return out, keyed, p
	}
	in.owner, in.permanent = key.UserID, keyed
	out, p = s.shorten(r, in, func() (func(), *problem) {
		if keyed {
			return func() {}, nil
		}
		wait, undo := s.apiUses.take(s.visitor(r))
		if wait > 0 {
			return nil, tooMany("Your network made a lot of links.", wait)
		}
		wait, undoTotal := s.apiTotal.take(netip.Prefix{})
		if wait > 0 {
			undo()
			return nil, tooMany("This site has made all the links it makes in a day without a key.", wait)
		}
		return func() { undo(); undoTotal() }, nil
	})
	if p == nil && keyed {
		log.Printf("key %q made the link %s", key.Name, out.Slug)
	}
	return out, keyed, p
}

// apiOrder reads a form or JSON.
func apiOrder(w http.ResponseWriter, r *http.Request) (in order, p *problem) {
	unreadable := &problem{status: http.StatusBadRequest, message: "That request could not be read. Open /api in a browser to see how it works."}
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	fields := map[string]string{}
	var err error
	switch t, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); t {
	case "application/json":
		if err = json.NewDecoder(r.Body).Decode(&fields); err == nil {
			_, err = io.Copy(io.Discard, r.Body)
		}
	case "application/x-www-form-urlencoded", "multipart/form-data":
		if t == "multipart/form-data" {
			err = r.ParseMultipartForm(maxBody)
		} else {
			err = r.ParseForm()
		}
		for k, v := range r.PostForm {
			fields[k] = v[0]
		}
	default:
		return in, unreadable
	}
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return in, &problem{status: http.StatusRequestEntityTooLarge, field: "url", message: "That is too long. The limit for a link is 8192 characters."}
	}
	if err != nil {
		return in, unreadable
	}
	for k, v := range fields {
		switch k {
		case "url":
			in.URL = v
		case "slug":
			in.Slug = v
		case "expires":
			in.Expires = v
		default:
			// Most likely a link with an & that was not encoded. Without this,
			// half of it would be shortened and nobody would notice.
			return in, &problem{status: http.StatusBadRequest, message: fmt.Sprintf(
				"There is no field called %.40q. If it is a part of your link, encode the link, with curl: --data-urlencode \"url=...\"", k)}
		}
	}
	return in, nil
}

type keyItem struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	CreatedAt int64  `json:"created_at"`
	UsedAt    int64  `json:"used_at"`
}

func (s *Server) listKeys(w http.ResponseWriter, r *http.Request, _ store.User) {
	list, err := s.store.Keys(r.Context())
	if err != nil {
		s.broken(w, "list keys", err)
		return
	}
	out := make([]keyItem, len(list))
	for i, k := range list {
		out[i] = keyItem{k.ID, k.Name, k.CreatedAt, k.UsedAt}
	}
	reply(w, http.StatusOK, map[string]any{"keys": out, "api_url": s.base(r) + "/api"})
}

func (s *Server) addKey(w http.ResponseWriter, r *http.Request, u store.User) {
	var in struct{ Name string }
	if !read(w, r, &in) {
		return
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > maxKeyName {
		fail(w, http.StatusUnprocessableEntity, "name", fmt.Sprintf("Give the key a name of up to %d characters, so that you can tell later what uses it.", maxKeyName))
		return
	}
	list, err := s.store.Keys(r.Context())
	if err != nil {
		s.broken(w, "count keys", err)
		return
	}
	if len(list) >= maxKeys {
		fail(w, http.StatusUnprocessableEntity, "name", "There are too many keys. Delete one first.")
		return
	}
	token := "lk_" + rand.Text()
	if err := s.store.AddKey(r.Context(), u.ID, name, hashToken(token)); err != nil {
		s.broken(w, "add key", err)
		return
	}
	log.Printf("admin %s made the key %q", u.Username, name)
	reply(w, http.StatusCreated, map[string]string{"name": name, "key": token})
}

func (s *Server) deleteKey(w http.ResponseWriter, r *http.Request, u store.User) {
	var in struct{ ID int64 }
	if !read(w, r, &in) {
		return
	}
	if err := s.store.DeleteKey(r.Context(), in.ID); err != nil {
		s.broken(w, "delete key", err)
		return
	}
	log.Printf("admin %s deleted key %d", u.Username, in.ID)
	reply(w, http.StatusOK, struct{}{})
}
