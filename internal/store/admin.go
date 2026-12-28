package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

type User struct {
	ID           int64
	Username     string
	PasswordHash string
}

type Link struct {
	ID        int64
	Slug      string
	URL       string
	CreatedAt int64
	Disabled  bool
	Clicks    int   // only filled in by Links
	ActiveAt  int64 // the last click by a person, or when its time started
	ExpiredAt int64 // 0 if it has not expired
	Permanent bool  // never expires
	ExpiresAt int64 // when its maker wants it to stop working, or 0
}

// SetAdmin creates an admin, or gives an existing user the admin role and a
// new password and ends their sessions.
func (s *Store) SetAdmin(ctx context.Context, username, hash string) (created bool, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, "UPDATE users SET password_hash = ?, role = 'admin' WHERE username = ?", hash, username)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		created = true
		_, err = tx.ExecContext(ctx, "INSERT INTO users (username, role, password_hash, created_at) VALUES (?, 'admin', ?, ?)",
			username, hash, time.Now().Unix())
	} else {
		_, err = tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = (SELECT id FROM users WHERE username = ?)", username)
	}
	if err != nil {
		return false, err
	}
	return created, tx.Commit()
}

// Admin finds an admin by name.
func (s *Store) Admin(ctx context.Context, username string) (User, error) {
	return scanUser(s.db.QueryRowContext(ctx,
		"SELECT id, username, password_hash FROM users WHERE username = ? AND role = 'admin'", username))
}

// SessionAdmin finds the admin a session belongs to.
func (s *Store) SessionAdmin(ctx context.Context, tokenHash []byte) (User, error) {
	return scanUser(s.db.QueryRowContext(ctx, `SELECT u.id, u.username, u.password_hash FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires_at > ? AND u.role = 'admin'`, tokenHash, time.Now().Unix()))
}

func scanUser(row *sql.Row) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Username, &u.PasswordHash)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return u, err
}

// AddSession starts a session and clears out expired ones. It fails with
// ErrNotFound if the password changed since u was read.
func (s *Store) AddSession(ctx context.Context, tokenHash []byte, u User, expires time.Time) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at <= ?", time.Now().Unix()); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at)
		SELECT ?, id, ? FROM users WHERE id = ? AND password_hash = ?`, tokenHash, expires.Unix(), u.ID, u.PasswordHash)
	return oneRow(res, err)
}

func (s *Store) EndSession(ctx context.Context, tokenHash []byte) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE token_hash = ?", tokenHash)
	return err
}

func (s *Store) EndAllSessions(ctx context.Context, userID int64) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = ?", userID)
	return err
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// Links lists links, newest first. search looks in the slug and destination,
// before continues after the link with that ID, 0 starts at the top.
func (s *Store) Links(ctx context.Context, search string, before int64, limit int) ([]Link, error) {
	q := `SELECT id, slug, url, created_at, disabled_at IS NOT NULL,
		(SELECT coalesce(sum(count), 0) FROM clicks WHERE link_id = links.id AND kind = 'clicks'),
		active_at, ` + expiredAt + `, permanent, coalesce(expires_at, 0) FROM links WHERE deleted_at IS NULL`
	var args []any
	if before > 0 {
		q += " AND id < ?"
		args = append(args, before)
	}
	if search != "" {
		like := "%" + likeEscaper.Replace(search) + "%"
		q += ` AND (slug LIKE ? ESCAPE '\' OR url LIKE ? ESCAPE '\')`
		args = append(args, like, like)
	}
	rows, err := s.db.QueryContext(ctx, q+" ORDER BY id DESC LIMIT ?", append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Link{}
	for rows.Next() {
		var l Link
		if err := rows.Scan(&l.ID, &l.Slug, &l.URL, &l.CreatedAt, &l.Disabled, &l.Clicks, &l.ActiveAt, &l.ExpiredAt, &l.Permanent, &l.ExpiresAt); err != nil {
			return nil, err
		}
		list = append(list, l)
	}
	return list, rows.Err()
}

// SetURL changes the destination of a link, to one that is not blocked.
func (s *Store) SetURL(ctx context.Context, id int64, url string) error {
	res, err := s.db.ExecContext(ctx, "UPDATE links SET url = ?, flag = 0 WHERE id = ? AND deleted_at IS NULL", url, id)
	return oneRow(res, err)
}

// Disable turns links off and closes their reports.
func (s *Store) Disable(ctx context.Context, ids []int64) error {
	return s.each(ctx, ids, "UPDATE links SET disabled_at = COALESCE(disabled_at, unixepoch()) WHERE id = ? AND deleted_at IS NULL", dropReports)
}

func (s *Store) Enable(ctx context.Context, ids []int64) error {
	return s.each(ctx, ids, "UPDATE links SET disabled_at = NULL WHERE id = ? AND deleted_at IS NULL")
}

// Delete forgets everything about the links except that the slugs are taken.
func (s *Store) Delete(ctx context.Context, ids []int64) error {
	queries := make([]string, len(deleteLink))
	for i, q := range deleteLink {
		queries[i] = q + " = ?"
	}
	return s.each(ctx, ids, queries...)
}

// deleteLink deletes the links whose IDs are compared at the end of each
// query. The links come last, because expired links are found by expired_at.
var deleteLink = []string{
	"DELETE FROM reports WHERE link_id",
	"DELETE FROM clicks WHERE link_id",
	`UPDATE links SET url = '', flag = 0, manage_hash = NULL, owner_id = NULL, disabled_at = NULL, expired_at = NULL, expires_at = NULL,
		deleted_at = coalesce(deleted_at, unixepoch()) WHERE id`,
}

// each runs the queries for every ID, or for none if one fails.
func (s *Store) each(ctx context.Context, ids []int64, queries ...string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, id := range ids {
		for _, q := range queries {
			if _, err := tx.ExecContext(ctx, q, id); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func oneRow(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		err = ErrNotFound
	}
	return err
}
