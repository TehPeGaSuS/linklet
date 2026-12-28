package store

import (
	"context"
	"fmt"
)

// Kinds of counts. Bots are not part of any of the others.
const (
	Clicks    = "clicks"
	Bots      = "bots"
	Referrers = "referrers"
	Browsers  = "browsers"
	Systems   = "systems"
)

// Referrers are whatever a visitor claims, so only this many different ones
// are kept for each link and day. The rest are counted under OtherReferrers.
const (
	maxReferrers   = 50
	OtherReferrers = "*"
)

// Click says what a count is about. Day looks like 2026-12-28.
type Click struct {
	Link            int64
	Kind, Day, Name string
}

func (s *Store) AddClicks(ctx context.Context, counts map[Click]int) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for c, n := range counts {
		if c.Kind == Referrers && c.Name != "" {
			var full bool
			err := tx.QueryRowContext(ctx, `SELECT NOT EXISTS (SELECT 1 FROM clicks WHERE link_id = ?1 AND kind = ?2 AND day = ?3 AND name = ?4)
				AND (SELECT count(*) FROM clicks WHERE link_id = ?1 AND kind = ?2 AND day = ?3) >= ?5`,
				c.Link, c.Kind, c.Day, c.Name, maxReferrers).Scan(&full)
			if err != nil {
				return err
			}
			if full {
				c.Name = OtherReferrers
			}
		}
		// Not for a link that was deleted in the meantime.
		if _, err := tx.ExecContext(ctx, `INSERT INTO clicks (link_id, kind, day, name, count)
			SELECT id, ?, ?, ?, ? FROM links WHERE id = ? AND deleted_at IS NULL
			ON CONFLICT DO UPDATE SET count = count + excluded.count`, c.Kind, c.Day, c.Name, n, c.Link); err != nil {
			return err
		}
		if c.Kind == Clicks {
			if _, err := tx.ExecContext(ctx, "UPDATE links SET active_at = unixepoch(), expired_at = NULL WHERE id = ? AND deleted_at IS NULL", c.Link); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

type Count struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type Stats struct {
	Total, TotalBots int            // since the link was made
	Clicks, Bots     map[string]int // by day, from since on
	Top              map[string][]Count
}

// Stats adds up the clicks of a link. since is the first day of the details.
func (s *Store) Stats(ctx context.Context, link int64, since string) (Stats, error) {
	st := Stats{Clicks: map[string]int{}, Bots: map[string]int{}, Top: map[string][]Count{}}
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(sum(count) FILTER (WHERE kind = 'clicks'), 0),
		coalesce(sum(count) FILTER (WHERE kind = 'bots'), 0) FROM clicks WHERE link_id = ? AND kind IN ('clicks', 'bots')`, link).
		Scan(&st.Total, &st.TotalBots)
	if err != nil {
		return st, err
	}
	for kind, days := range map[string]map[string]int{Clicks: st.Clicks, Bots: st.Bots} {
		list, err := s.counts(ctx, "SELECT day, count FROM clicks WHERE link_id = ? AND kind = ? AND day >= ?", link, kind, since)
		if err != nil {
			return st, err
		}
		for _, c := range list {
			days[c.Name] = c.Count
		}
	}
	for _, kind := range []string{Referrers, Browsers, Systems} {
		if st.Top[kind], err = s.counts(ctx, `SELECT name, sum(count) AS n FROM clicks WHERE link_id = ? AND kind = ? AND day >= ?
			GROUP BY name ORDER BY n DESC, name LIMIT 8`, link, kind, since); err != nil {
			return st, err
		}
	}
	return st, nil
}

func (s *Store) counts(ctx context.Context, query string, args ...any) ([]Count, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("read clicks: %w", err)
	}
	defer rows.Close()
	list := []Count{}
	for rows.Next() {
		var c Count
		if err := rows.Scan(&c.Name, &c.Count); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, rows.Err()
}
