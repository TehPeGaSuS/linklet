package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"linklet/internal/links"
	"linklet/internal/store"
)

// settings are what the admin can change in the panel. They are kept as JSON,
// so a setting missing there, for example a new one, has its default.
type settings struct {
	Paused         bool     `json:"paused"`
	PauseMessage   string   `json:"pause_message"`
	LinksPerHour   int      `json:"links_per_hour"`
	LinksPerDay    int      `json:"links_per_day"`
	ReportsPerHour int      `json:"reports_per_hour"`
	ReportsPerDay  int      `json:"reports_per_day"`
	WarnAfter      int      `json:"warn_after"`
	ExpireDays     int      `json:"expire_days"` // days without a click, 0 for never
	APIPerDay      int      `json:"api_per_day"` // links without a key, 0 for none
	APITotal       int      `json:"api_total_per_day"`
	Cloudflare     bool     `json:"cloudflare"` // the privacy page mentions it
	Reserved       []string `json:"reserved"`   // lower case, sorted
}

const (
	maxLimit        = 10_000
	maxWarnAfter    = 100
	minExpireDays   = 30
	maxExpireDays   = 3650
	maxPauseMessage = 500
	maxReserved     = 500
)

func defaultSettings() settings {
	return settings{LinksPerHour: linksPerHour, LinksPerDay: linksPerDay,
		ReportsPerHour: reportsPerHour, ReportsPerDay: reportsPerDay, WarnAfter: 3, ExpireDays: 365, APIPerDay: apiPerDay, APITotal: apiTotal, Reserved: []string{}}
}

func (s *Server) loadSettings(ctx context.Context) error {
	set := defaultSettings()
	saved, err := s.store.Settings(ctx)
	if err != nil {
		return err
	}
	if saved != nil {
		if err := json.Unmarshal(saved, &set); err != nil {
			return fmt.Errorf("read settings: %w", err)
		}
	}
	s.apply(set)
	return nil
}

func (s *Server) apply(set settings) {
	s.settings.Store(&set)
	s.creations.set(set.LinksPerHour, set.LinksPerDay)
	s.reports.set(set.ReportsPerHour, set.ReportsPerDay)
	s.apiUses.set(set.APIPerDay, set.APIPerDay)
	s.apiTotal.set(set.APITotal, set.APITotal)
}

// clean tidies the settings up and checks them.
func (set *settings) clean() error {
	bad := func(field, message string) error { return &links.Error{Field: field, Message: message} }
	set.PauseMessage = strings.TrimSpace(set.PauseMessage)
	if utf8.RuneCountInString(set.PauseMessage) > maxPauseMessage {
		return bad("pause_message", fmt.Sprintf("That is too long. The limit is %d characters.", maxPauseMessage))
	}
	for _, l := range []struct {
		name      string
		hour, day int
	}{{"links", set.LinksPerHour, set.LinksPerDay}, {"reports", set.ReportsPerHour, set.ReportsPerDay}} {
		for _, f := range []struct {
			per string
			n   int
		}{{"hour", l.hour}, {"day", l.day}} {
			if f.n < 1 || f.n > maxLimit {
				return bad(l.name+"_per_"+f.per, fmt.Sprintf("Use a number from 1 to %d.", maxLimit))
			}
		}
		if l.hour > l.day {
			return bad(l.name+"_per_day", "The limit per day can't be lower than the one per hour.")
		}
	}
	if set.WarnAfter < 1 || set.WarnAfter > maxWarnAfter {
		return bad("warn_after", fmt.Sprintf("Use a number from 1 to %d.", maxWarnAfter))
	}
	if set.APIPerDay < 0 || set.APIPerDay > maxLimit {
		return bad("api_per_day", fmt.Sprintf("Use a number from 1 to %d, or 0 to only take links with a key.", maxLimit))
	}
	if set.APITotal < 1 || set.APITotal > maxLimit {
		return bad("api_total_per_day", fmt.Sprintf("Use a number from 1 to %d.", maxLimit))
	}
	if set.APITotal < set.APIPerDay {
		return bad("api_total_per_day", "The limit for everyone can't be lower than the one for each visitor.")
	}
	if d := set.ExpireDays; d != 0 && (d < minExpireDays || d > maxExpireDays) {
		return bad("expire_days", fmt.Sprintf("Use a number from %d to %d, or 0 to keep all links.", minExpireDays, maxExpireDays))
	}
	reserved := []string{}
	for _, r := range set.Reserved {
		if r = strings.ToLower(strings.TrimSpace(r)); r == "" {
			continue
		}
		switch err := links.CheckSlug(r); err {
		case nil:
			reserved = append(reserved, r)
		case links.ErrReserved: // already built in
		default:
			return bad("reserved", fmt.Sprintf("%.70q can't be an ending. %s", r, err))
		}
	}
	slices.Sort(reserved)
	if set.Reserved = slices.Compact(reserved); len(set.Reserved) > maxReserved {
		return bad("reserved", fmt.Sprintf("That is too many. The limit is %d.", maxReserved))
	}
	return nil
}

func (set *settings) isReserved(slug string) bool {
	_, found := slices.BinarySearch(set.Reserved, strings.ToLower(slug))
	return found
}

// pausedText is what visitors read while link creation is paused, or "".
func (set *settings) pausedText() string {
	switch {
	case !set.Paused:
		return ""
	case set.PauseMessage != "":
		return set.PauseMessage
	}
	return "New links are paused for now. Links that already exist still work."
}

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request, _ store.User) {
	reply(w, http.StatusOK, s.settings.Load())
}

func (s *Server) saveSettings(w http.ResponseWriter, r *http.Request, u store.User) {
	s.saving.Lock()
	defer s.saving.Unlock()
	set := *s.settings.Load()
	set.Reserved = slices.Clone(set.Reserved) // decoding would overwrite the one in use
	if !read(w, r, &set) {
		return
	}
	if err := set.clean(); err != nil {
		le := err.(*links.Error)
		fail(w, http.StatusUnprocessableEntity, le.Field, le.Message)
		return
	}
	b, err := json.Marshal(set)
	if err == nil {
		err = s.store.SaveSettings(r.Context(), b)
	}
	if err != nil {
		s.broken(w, "save settings", err)
		return
	}
	s.apply(set)
	s.expire(r.Context())
	log.Printf("admin %s changed the settings", u.Username)
	reply(w, http.StatusOK, set)
}
