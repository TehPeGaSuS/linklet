package server

import (
	"errors"
	"log"
	"net/http"
	"net/mail"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"linklet/internal/links"
	"linklet/internal/store"
)

const (
	reportsPerHour = 10
	reportsPerDay  = 30
	maxDetails     = 2000
	reportedShown  = 50
)

var reasons = []string{"phishing", "malware", "spam", "illegal", "other"}

func (s *Server) report(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Link, Reason, Details, Email string
		Captcha                      solution
	}
	if !read(w, r, &in) {
		return
	}
	details, email := strings.TrimSpace(in.Details), strings.TrimSpace(in.Email)
	bad := func(field, message string) { fail(w, http.StatusUnprocessableEntity, field, message) }
	slug, ok := s.slugFrom(r, in.Link)
	switch {
	case strings.TrimSpace(in.Link) == "":
		bad("link", "Paste the short link first.")
		return
	case !ok:
		bad("link", "That is not a short link from this site.")
		return
	case !slices.Contains(reasons, in.Reason):
		bad("reason", "Pick a reason.")
		return
	case in.Reason == "other" && details == "":
		bad("details", "Say what is wrong with the link.")
		return
	case utf8.RuneCountInString(details) > maxDetails:
		bad("details", "That is too long. The limit is 2000 characters.")
		return
	case email != "" && !validEmail(email):
		bad("email", "That doesn't look like an email address.")
		return
	}
	gone := func(err error) bool {
		switch {
		case errors.Is(err, store.ErrNotFound):
			bad("link", "There is no such link. Check it for typos.")
		case errors.Is(err, store.ErrDisabled), errors.Is(err, store.ErrDeleted):
			bad("link", "That link is already turned off.")
		case errors.Is(err, store.ErrExpired):
			bad("link", "That link has expired and doesn't lead anywhere.")
		case err != nil:
			s.broken(w, "report link", err)
		default:
			return false
		}
		return true
	}
	if _, err := s.store.Destination(r.Context(), slug, s.settings.Load().WarnAfter); gone(err) {
		return
	}
	if !s.captcha.accept(in.Captcha) {
		badCaptcha(w)
		return
	}
	from := s.visitor(r)
	wait, undo := s.reports.take(from)
	if wait > 0 {
		slowDown(w, "Your network sent a lot of reports.", wait)
		return
	}
	if from.Addr().Is6() {
		// One person can have a whole /48, which must count as one reporter.
		from = netip.PrefixFrom(from.Addr(), 48).Masked()
	}
	err := s.store.AddReport(r.Context(), slug, from.String(), store.Report{Reason: in.Reason, Details: details, Email: email})
	if gone(err) {
		undo()
		return
	}
	log.Printf("link %s was reported: %s", slug, in.Reason)
	reply(w, http.StatusCreated, struct{}{})
}

// slugFrom reads the slug out of a pasted short link, or takes a bare slug.
func (s *Server) slugFrom(r *http.Request, link string) (string, bool) {
	link = strings.TrimSpace(link)
	if strings.Contains(link, "/") {
		if !strings.Contains(link, "://") {
			link = "http://" + strings.TrimPrefix(link, "//")
		}
		u, err := url.Parse(link)
		if err != nil {
			return "", false
		}
		if h := u.Hostname(); !strings.EqualFold(h, hostname(r.Host)) && (s.host == "" || !strings.EqualFold(h, s.host)) {
			return "", false
		}
		link = strings.Trim(u.Path, "/")
	}
	return link, links.CheckSlug(link) == nil
}

func validEmail(e string) bool {
	a, err := mail.ParseAddress(e)
	return err == nil && a.Address == e && len(e) <= 254 && !strings.ContainsAny(e, " \"<>")
}

func (s *Server) listReports(w http.ResponseWriter, r *http.Request, _ store.User) {
	list, err := s.store.Reported(r.Context(), reportedShown, s.settings.Load().WarnAfter)
	if err != nil {
		s.broken(w, "list reports", err)
		return
	}
	total, err := s.store.CountReported(r.Context())
	if err != nil {
		s.broken(w, "count reports", err)
		return
	}
	type report struct {
		Reason    string `json:"reason"`
		Details   string `json:"details"`
		Email     string `json:"email"`
		CreatedAt int64  `json:"created_at"`
	}
	type item struct {
		linkItem
		Listed  bool     `json:"listed"`
		Warning bool     `json:"warning"`
		Reports []report `json:"reports"`
	}
	out := make([]item, len(list))
	for i, l := range list {
		out[i] = item{linkItem: s.item(r, l.Link), Listed: l.Listed, Warning: l.Warning, Reports: []report{}}
		for _, x := range l.Reports {
			out[i].Reports = append(out[i].Reports, report(x))
		}
	}
	reply(w, http.StatusOK, map[string]any{"links": out, "total": total})
}
