package store

import (
	"context"
	"database/sql"
	"errors"
)

// Managed finds the link that belongs to a manage link.
func (s *Store) Managed(ctx context.Context, manage []byte) (Link, error) {
	var l Link
	err := s.db.QueryRowContext(ctx, "SELECT id, slug, url, created_at, disabled_at IS NOT NULL FROM links WHERE manage_hash = ? AND deleted_at IS NULL", manage).
		Scan(&l.ID, &l.Slug, &l.URL, &l.CreatedAt, &l.Disabled)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return l, err
}

// ChangeOwn changes the destination of a link made by a visitor, if it was
// made after since and is not disabled. The admin has not seen the new
// destination, so an earlier dismissal no longer counts.
func (s *Store) ChangeOwn(ctx context.Context, manage []byte, url string, since int64) error {
	res, err := s.db.ExecContext(ctx, `UPDATE links SET url = ?, flag = 0, dismissed_at = NULL
		WHERE manage_hash = ? AND created_at > ? AND disabled_at IS NULL AND deleted_at IS NULL`, url, manage, since)
	return oneRow(res, err)
}
