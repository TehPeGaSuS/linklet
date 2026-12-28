// Package store keeps links in SQLite.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

var (
	ErrNotFound = errors.New("link not found")
	ErrExists   = errors.New("slug already exists")
)

// Each entry moves the database one version up. Only ever add to the end.
var migrations = []string{
	// links.owner_id stays empty for links made without an account.
	// NOCASE: a link typed in capitals still works.
	`CREATE TABLE users (
		id         INTEGER PRIMARY KEY,
		username   TEXT NOT NULL UNIQUE COLLATE NOCASE,
		role       TEXT NOT NULL DEFAULT 'user',
		created_at INTEGER NOT NULL
	);
	CREATE TABLE links (
		id         INTEGER PRIMARY KEY,
		slug       TEXT NOT NULL UNIQUE COLLATE NOCASE,
		url        TEXT NOT NULL,
		owner_id   INTEGER REFERENCES users(id) ON DELETE SET NULL,
		created_at INTEGER NOT NULL
	);
	CREATE INDEX links_owner ON links(owner_id);`,
}

type Store struct{ db *sql.DB }

func Open(path string) (*Store, error) {
	dsn := "file:" + (&url.URL{Path: path}).EscapedPath() +
		"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)&_txlock=immediate"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("open database %s: %w", path, err)
	}
	return &Store{db}, nil
}

func migrate(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version > len(migrations) {
		return errors.New("made by a newer version of Linklet")
	}
	for ; version < len(migrations); version++ {
		if _, err := tx.Exec(migrations[version]); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", version)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) Close() error { return s.db.Close() }

// Create saves a link made without an account.
func (s *Store) Create(ctx context.Context, slug, url string) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO links (slug, url, created_at) VALUES (?, ?, ?)",
		slug, url, time.Now().Unix())
	var se *sqlite.Error
	if errors.As(err, &se) && se.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE {
		return ErrExists
	}
	return err
}

// Destination returns where a slug points to.
func (s *Store) Destination(ctx context.Context, slug string) (string, error) {
	var u string
	err := s.db.QueryRowContext(ctx, "SELECT url FROM links WHERE slug = ?", slug).Scan(&u)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return u, err
}
