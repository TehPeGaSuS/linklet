package server

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"linklet/internal/store"
)

type day struct {
	Day    string `json:"day"`
	Clicks int    `json:"clicks"`
	Bots   int    `json:"bots"`
}

// sendStats answers with the clicks of a link over the last 7, 30 or 90 days.
func (s *Server) sendStats(w http.ResponseWriter, r *http.Request, link int64, days int) {
	if days != 7 && days != 90 {
		days = 30
	}
	// Include the last few seconds.
	if err := s.clicks.Flush(r.Context()); err != nil {
		s.broken(w, "save clicks", err)
		return
	}
	now := time.Now()
	// Noon, so that a change to summer time never skips or repeats a day.
	today := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, now.Location())
	first := today.AddDate(0, 0, 1-days)
	st, err := s.store.Stats(r.Context(), link, first.Format(time.DateOnly))
	if err != nil {
		s.broken(w, "read stats", err)
		return
	}
	list := make([]day, days)
	for i := range list {
		d := first.AddDate(0, 0, i).Format(time.DateOnly)
		list[i] = day{d, st.Clicks[d], st.Bots[d]}
	}
	reply(w, http.StatusOK, map[string]any{"total": st.Total, "total_bots": st.TotalBots, "days": list,
		"referrers": st.Top[store.Referrers], "browsers": st.Top[store.Browsers], "systems": st.Top[store.Systems]})
}

func (s *Server) adminStats(w http.ResponseWriter, r *http.Request, _ store.User) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	days, _ := strconv.Atoi(r.FormValue("days"))
	s.sendStats(w, r, id, days)
}

func (s *Server) ownStats(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string
		Days  int
	}
	if !read(w, r, &in) {
		return
	}
	l, err := s.store.Managed(r.Context(), hashToken(in.Token))
	if errors.Is(err, store.ErrNotFound) {
		badManageLink(w)
		return
	}
	if err != nil {
		s.broken(w, "find own link", err)
		return
	}
	s.sendStats(w, r, l.ID, in.Days)
}
