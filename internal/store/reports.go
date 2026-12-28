package store

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
)

// WarnAfter is how many different reporters it takes until visitors of a link
// see a warning first.
const WarnAfter = 3

type Report struct {
	Reason    string
	Details   string
	Email     string
	CreatedAt int64
}

type ReportedLink struct {
	Link
	Listed  bool // goes to a blocked site
	Warning bool // visitors see the warning page
	Reports []Report
}

// AddReport saves a report. from is the reporter's address, which is stored
// only as a keyed hash, to tell reporters apart. A second report of the same
// link by the same reporter replaces the first.
func (s *Store) AddReport(ctx context.Context, slug, from string, r Report) error {
	key := make([]byte, 32)
	rand.Read(key)
	if _, err := s.db.ExecContext(ctx, "INSERT INTO secrets (name, value) VALUES ('reporters', ?) ON CONFLICT DO NOTHING", key); err != nil {
		return err
	}
	if err := s.db.QueryRowContext(ctx, "SELECT value FROM secrets WHERE name = 'reporters'").Scan(&key); err != nil {
		return err
	}
	m := hmac.New(sha256.New, key)
	m.Write([]byte(from))
	res, err := s.db.ExecContext(ctx, `INSERT INTO reports (link_id, reporter, reason, details, email, created_at)
		SELECT id, ?, ?, ?, ?, unixepoch() FROM links WHERE slug = ? AND deleted_at IS NULL AND disabled_at IS NULL
		ON CONFLICT (link_id, reporter) DO UPDATE SET reason = excluded.reason, details = excluded.details,
			email = excluded.email, created_at = excluded.created_at`,
		m.Sum(nil), r.Reason, r.Details, r.Email, slug)
	return oneRow(res, err)
}

const reportedLinks = `(SELECT id FROM links WHERE disabled_at IS NULL AND deleted_at IS NULL
	AND id IN (SELECT link_id FROM reports UNION SELECT id FROM links WHERE flag = 1))`

// CountReported returns how many links the admin should look at.
func (s *Store) CountReported(ctx context.Context) (n int, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT count(*) FROM "+reportedLinks).Scan(&n)
	return n, err
}

// Reported lists links with open reports or to blocked sites, the most
// reported first. A blocked site counts as much as a warning.
func (s *Store) Reported(ctx context.Context, limit int) ([]ReportedLink, error) {
	rows, err := s.db.QueryContext(ctx, `WITH top AS (
			SELECT l.id, count(r.id) AS n, count(r.id) + (l.flag = 1) * ?1 AS weight, coalesce(max(r.created_at), 0) AS latest
			FROM links l LEFT JOIN reports r ON r.link_id = l.id WHERE l.id IN `+reportedLinks+`
			GROUP BY l.id ORDER BY weight DESC, latest DESC, l.id DESC LIMIT ?2)
		SELECT l.id, l.slug, l.url, l.created_at, l.flag = 1, l.flag = 1 OR l.dismissed_at IS NULL AND top.n >= ?1,
			coalesce(r.reason, ''), coalesce(r.details, ''), coalesce(r.email, ''), coalesce(r.created_at, 0)
		FROM top JOIN links l ON l.id = top.id LEFT JOIN reports r ON r.link_id = l.id
		ORDER BY top.weight DESC, top.latest DESC, l.id DESC, r.created_at DESC, r.id DESC`, WarnAfter, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []ReportedLink
	for rows.Next() {
		var l ReportedLink
		var r Report
		if err := rows.Scan(&l.ID, &l.Slug, &l.URL, &l.CreatedAt, &l.Listed, &l.Warning, &r.Reason, &r.Details, &r.Email, &r.CreatedAt); err != nil {
			return nil, err
		}
		if n := len(list); n == 0 || list[n-1].ID != l.ID {
			list = append(list, l)
		}
		if r.Reason != "" {
			last := &list[len(list)-1]
			last.Reports = append(last.Reports, r)
		}
	}
	return list, rows.Err()
}

// Dismiss drops the reports. More reports won't bring the warning page back,
// and being on a blocklist won't either, unless the site leaves the lists and
// is listed again.
func (s *Store) Dismiss(ctx context.Context, ids []int64) error {
	return s.each(ctx, ids, "UPDATE links SET dismissed_at = unixepoch(), flag = CASE flag WHEN 1 THEN 2 ELSE flag END WHERE id = ? AND deleted_at IS NULL", dropReports)
}

const dropReports = "DELETE FROM reports WHERE link_id = ?"
