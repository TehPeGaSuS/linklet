package store

import (
	"context"
	"database/sql"
	"errors"
)

// Key lets a program make links in the name of a user.
type Key struct {
	ID        int64
	UserID    int64
	Name      string
	CreatedAt int64
	UsedAt    int64 // 0 if never
}

func (s *Store) AddKey(ctx context.Context, user int64, name string, tokenHash []byte) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO api_keys (user_id, name, token_hash, created_at) VALUES (?, ?, ?, unixepoch())", user, name, tokenHash)
	return err
}

func (s *Store) Keys(ctx context.Context) ([]Key, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, user_id, name, created_at, used_at FROM api_keys ORDER BY id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Key
	for rows.Next() {
		var k Key
		if err := rows.Scan(&k.ID, &k.UserID, &k.Name, &k.CreatedAt, &k.UsedAt); err != nil {
			return nil, err
		}
		list = append(list, k)
	}
	return list, rows.Err()
}

func (s *Store) DeleteKey(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM api_keys WHERE id = ?", id)
	return err
}

// UseKey finds the key of an admin and notes that it was used.
func (s *Store) UseKey(ctx context.Context, tokenHash []byte) (Key, error) {
	var k Key
	err := s.db.QueryRowContext(ctx, `UPDATE api_keys SET used_at = unixepoch()
		WHERE token_hash = ? AND user_id IN (SELECT id FROM users WHERE role = 'admin')
		RETURNING id, user_id, name, created_at, used_at`, tokenHash).Scan(&k.ID, &k.UserID, &k.Name, &k.CreatedAt, &k.UsedAt)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return k, err
}
