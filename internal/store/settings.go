package store

import (
	"context"
	"database/sql"
	"errors"
)

// Settings returns the saved settings, or nil if there are none yet.
func (s *Store) Settings(ctx context.Context) (value []byte, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT value FROM settings WHERE id = 1").Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return value, err
}

func (s *Store) SaveSettings(ctx context.Context, value []byte) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO settings (id, value) VALUES (1, ?) ON CONFLICT DO UPDATE SET value = excluded.value", string(value))
	return err
}
