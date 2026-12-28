package store

import (
	"context"
	"time"
)

// Grace is how long an expired link can be brought back before it is deleted.
const Grace = 90 * 24 * time.Hour

// expiredAt is when a link expired, or 0. Links with a fixed end stop on time,
// also before Expire gets to them.
const expiredAt = "coalesce(expired_at, CASE WHEN expires_at <= unixepoch() THEN expires_at END, 0)"

// Expire turns off links that reached their end or that nobody clicked for
// idle, and deletes those that have been off for longer than Grace. An idle of
// 0 means links don't need clicks.
//
// The time a link expired is saved instead of worked out, so every link gets
// its full grace period: also if this program did not run for months, idle was
// made shorter, or the clock was wrong for a while.
func (s *Store) Expire(ctx context.Context, now time.Time, idle time.Duration) (expired, deleted int64, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()
	oldest := now.Add(-idle).Unix()
	limit := now.Add(-Grace).Unix()
	if _, err := tx.ExecContext(ctx, `UPDATE links SET expired_at = NULL WHERE expired_at IS NOT NULL AND (expired_at > ?3
		OR coalesce(expires_at > ?3, 1) AND (?1 OR permanent OR active_at >= ?2))`, idle == 0, oldest, now.Unix()); err != nil {
		return 0, 0, err
	}
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM links WHERE expired_at <= ?", limit).Scan(&deleted); err != nil {
		return 0, 0, err
	}
	for _, q := range deleteLink {
		if _, err := tx.ExecContext(ctx, q+" IN (SELECT id FROM links WHERE expired_at <= ?)", limit); err != nil {
			return 0, 0, err
		}
	}
	// A link that ended within the last day expired at that moment. If it is
	// longer ago, this program did not run, and the grace period starts now.
	res, err := tx.ExecContext(ctx, `UPDATE links SET expired_at = CASE WHEN expires_at BETWEEN ?3 - 86400 AND ?3 THEN expires_at ELSE ?3 END
		WHERE expired_at IS NULL AND deleted_at IS NULL AND (expires_at <= ?3 OR NOT ?1 AND NOT permanent AND active_at < ?2)`,
		idle == 0, oldest, now.Unix())
	if err != nil {
		return 0, 0, err
	}
	if expired, err = res.RowsAffected(); err != nil {
		return 0, 0, err
	}
	return expired, deleted, tx.Commit()
}

// Revive brings expired links back, without a fixed end, and starts their time again.
func (s *Store) Revive(ctx context.Context, ids []int64) error {
	return s.each(ctx, ids, "UPDATE links SET active_at = unixepoch(), expired_at = NULL, expires_at = NULL WHERE id = ? AND deleted_at IS NULL")
}

// SetPermanent says whether links are kept without clicks. Their time starts
// again either way.
func (s *Store) SetPermanent(ctx context.Context, ids []int64, on bool) error {
	q := "UPDATE links SET permanent = 0, active_at = unixepoch(), expired_at = NULL, expires_at = NULL WHERE id = ? AND deleted_at IS NULL"
	if on {
		q = "UPDATE links SET permanent = 1, active_at = unixepoch(), expired_at = NULL, expires_at = NULL WHERE id = ? AND deleted_at IS NULL"
	}
	return s.each(ctx, ids, q)
}
