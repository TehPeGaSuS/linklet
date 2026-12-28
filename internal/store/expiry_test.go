package store

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestExpire(t *testing.T) {
	ctx := t.Context()
	s, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	const day, year = 24 * time.Hour, 365 * 24 * time.Hour
	start := time.Now()
	for _, slug := range []string{"idle", "clicked", "bots", "forever", "revived"} { // IDs 1 to 5
		if err := s.Create(ctx, NewLink{Slug: slug, URL: "https://example.com", Manage: []byte(slug)}); err != nil {
			t.Fatal(err)
		}
	}
	s.AddReport(ctx, "idle", "1.2.3.4", Report{Reason: "spam"})
	s.SetPermanent(ctx, []int64{4}, true)
	run := func(at time.Time, idle time.Duration, expired, deleted int64) {
		t.Helper()
		if e, d, err := s.Expire(ctx, at, idle); e != expired || d != deleted || err != nil {
			t.Errorf("expired %d, deleted %d, %v; want %d, %d", e, d, err, expired, deleted)
		}
	}
	state := func(slug string, want error) {
		t.Helper()
		if _, err := s.Destination(ctx, slug, 3); !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", slug, err, want)
		}
	}
	run(start.Add(364*day), year, 0, 0)
	// A clock that is years ahead expires links, but deletes none, and it is
	// undone as soon as the clock is right.
	run(start.Add(10*year), year, 4, 0)
	state("idle", ErrExpired)
	run(start, year, 0, 0)
	state("idle", nil)

	// Pretend the links are a bit more than a year old.
	s.db.Exec("UPDATE links SET active_at = ?", start.Add(-366*day).Unix())
	s.AddClicks(ctx, map[Click]int{{Link: 2, Kind: Clicks, Day: "2026-12-28"}: 1, {Link: 3, Kind: Bots, Day: "2026-12-28"}: 9})
	run(start, year, 3, 0)
	for slug, want := range map[string]error{"idle": ErrExpired, "clicked": nil, "bots": ErrExpired, "forever": nil, "revived": ErrExpired} {
		state(slug, want)
	}
	run(start, year, 0, 0)
	run(start, 0, 0, 0) // turned off in the settings
	state("idle", nil)
	run(start, year, 3, 0)
	if l, err := s.Managed(ctx, []byte("revived")); err != nil || l.ExpiredAt != start.Unix() {
		t.Error(l, err)
	}
	s.Revive(ctx, []int64{5})
	state("revived", nil)
	run(start.Add(89*day), year, 0, 0)
	run(start.Add(90*day), year, 0, 2)
	state("idle", ErrDeleted)
	state("bots", ErrDeleted)
	state("revived", nil)
	state("forever", nil)
	var left int
	s.db.QueryRow("SELECT (SELECT count(*) FROM clicks WHERE link_id = 3) + (SELECT count(*) FROM reports) + (SELECT count(*) FROM links WHERE id IN (1, 3) AND (url != '' OR manage_hash IS NOT NULL))").Scan(&left)
	if left != 0 {
		t.Errorf("%d leftovers of deleted links", left)
	}
	if err := s.Create(ctx, NewLink{Slug: "idle", URL: "https://example.com"}); !errors.Is(err, ErrExists) {
		t.Errorf("the slug can be used again: %v", err)
	}
	s.Revive(ctx, []int64{1})
	state("idle", ErrDeleted)
	// Links with a fixed end stop on time, clicks or not.
	soon := time.Now().Add(time.Hour)
	s.Create(ctx, NewLink{Slug: "week", URL: "https://example.com", ExpiresAt: soon.Unix()})
	s.Create(ctx, NewLink{Slug: "past", URL: "https://example.com", ExpiresAt: start.Unix() - 1})
	if to, err := s.Destination(ctx, "past", 3); !errors.Is(err, ErrExpired) || !to.Chosen || to.ExpiredAt != start.Unix()-1 {
		t.Error("not stopped on time:", to, err)
	}
	state("week", nil)
	run(time.Now(), 0, 1, 0) // also if links don't need clicks
	run(time.Now(), 0, 0, 0)
	s.AddClicks(ctx, map[Click]int{{Link: 7, Kind: Clicks, Day: "2026-12-28"}: 1}) // was on its way
	state("past", ErrExpired)
	run(time.Now(), 0, 1, 0)
	s.Revive(ctx, []int64{7})
	state("past", nil)
	run(soon.Add(time.Minute), 0, 1, 0)
	run(soon.Add(89*day), 0, 0, 0)
	run(soon.Add(90*day), 0, 0, 1)
	state("week", ErrDeleted)
	s.SetPermanent(ctx, []int64{4}, false)
	run(time.Now(), year, 0, 0) // starts from zero, not at once
	state("forever", nil)
}
