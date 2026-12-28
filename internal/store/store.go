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
	ErrDisabled = errors.New("link is disabled")
	ErrDeleted  = errors.New("link was deleted")
	ErrExpired  = errors.New("link has expired")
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
	// A deleted link keeps its row, without the destination, so that nobody
	// can take over a slug that is still posted somewhere.
	`ALTER TABLE users ADD COLUMN password_hash TEXT NOT NULL DEFAULT '';
	ALTER TABLE links ADD COLUMN disabled_at INTEGER;
	ALTER TABLE links ADD COLUMN deleted_at INTEGER;
	CREATE TABLE sessions (
		token_hash BLOB PRIMARY KEY,
		user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		expires_at INTEGER NOT NULL
	);
	CREATE INDEX sessions_user ON sessions(user_id);`,
	// Reports are open until the admin decides, then their rows go away.
	`CREATE TABLE secrets (
		name  TEXT PRIMARY KEY,
		value BLOB NOT NULL
	);
	CREATE TABLE reports (
		id         INTEGER PRIMARY KEY,
		link_id    INTEGER NOT NULL REFERENCES links(id) ON DELETE CASCADE,
		reporter   BLOB NOT NULL,
		reason     TEXT NOT NULL,
		details    TEXT NOT NULL,
		email      TEXT NOT NULL,
		created_at INTEGER NOT NULL,
		UNIQUE (link_id, reporter)
	);
	ALTER TABLE links ADD COLUMN dismissed_at INTEGER;`,
	// flag is set for links to blocked sites, see the constants below.
	`ALTER TABLE links ADD COLUMN flag INTEGER NOT NULL DEFAULT 0;
	CREATE INDEX links_flagged ON links(id) WHERE flag = 1;
	CREATE TABLE blocklists (
		name       TEXT PRIMARY KEY,
		enabled    INTEGER NOT NULL DEFAULT 1,
		body       BLOB, -- the list, gzipped
		domains    INTEGER NOT NULL DEFAULT 0,
		etag       TEXT NOT NULL DEFAULT '',
		updated_at INTEGER NOT NULL DEFAULT 0,
		tried_at   INTEGER NOT NULL DEFAULT 0,
		error      TEXT NOT NULL DEFAULT ''
	);
	CREATE TABLE domain_rules (
		domain  TEXT PRIMARY KEY,
		blocked INTEGER NOT NULL -- 0 is always allowed
	);`,
	`CREATE TABLE settings (
		id    INTEGER PRIMARY KEY CHECK (id = 1),
		value TEXT NOT NULL
	);`,
	// Only the hash of the secret in the manage link is kept.
	`ALTER TABLE links ADD COLUMN manage_hash BLOB;
	CREATE UNIQUE INDEX links_manage ON links(manage_hash) WHERE manage_hash IS NOT NULL;`,
	// Daily totals, nothing about single visitors.
	`CREATE TABLE clicks (
		link_id INTEGER NOT NULL REFERENCES links(id) ON DELETE CASCADE,
		kind    TEXT NOT NULL,
		day     TEXT NOT NULL,
		name    TEXT NOT NULL,
		count   INTEGER NOT NULL,
		PRIMARY KEY (link_id, kind, day, name)
	) WITHOUT ROWID;`,
	// active_at is the last click by a person. Nobody knows it for links that
	// exist already, so their time starts now.
	`ALTER TABLE links ADD COLUMN active_at INTEGER NOT NULL DEFAULT 0;
	ALTER TABLE links ADD COLUMN expired_at INTEGER;
	ALTER TABLE links ADD COLUMN permanent INTEGER NOT NULL DEFAULT 0;
	UPDATE links SET active_at = unixepoch();
	CREATE INDEX links_expired ON links(expired_at) WHERE expired_at IS NOT NULL;`,
	// expires_at is when the maker wants a link to stop working.
	`ALTER TABLE links ADD COLUMN expires_at INTEGER;
	CREATE TABLE api_keys (
		id         INTEGER PRIMARY KEY,
		user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		name       TEXT NOT NULL,
		token_hash BLOB NOT NULL UNIQUE,
		created_at INTEGER NOT NULL,
		used_at    INTEGER NOT NULL DEFAULT 0
	);`,
}

const (
	flagNone      = 0
	flagOpen      = 1 // goes to a blocked site
	flagDismissed = 2 // same, but the admin says it is fine
)

type Store struct{ db *sql.DB }

func Open(path string) (*Store, error) {
	dsn := "file:" + (&url.URL{Path: path}).EscapedPath() +
		"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)&_pragma=secure_delete(1)&_txlock=immediate"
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

type NewLink struct {
	Slug, URL string
	Owner     int64  // 0 for links made without an account
	Manage    []byte // hash of the secret in the manage link, if there is one
	ExpiresAt int64  // 0 for no fixed end
	Permanent bool
}

func (s *Store) Create(ctx context.Context, l NewLink) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO links (slug, url, owner_id, manage_hash, expires_at, permanent, created_at, active_at)
		VALUES (?1, ?2, NULLIF(?3, 0), ?4, NULLIF(?5, 0), ?6, ?7, ?7)`,
		l.Slug, l.URL, l.Owner, l.Manage, l.ExpiresAt, l.Permanent, time.Now().Unix())
	var se *sqlite.Error
	if errors.As(err, &se) && se.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE {
		return ErrExists
	}
	return err
}

// Target is where a slug leads.
type Target struct {
	ID        int64
	URL       string
	CreatedAt int64
	ExpiredAt int64 // 0 if it has not expired
	Chosen    bool  // it expired because its maker wanted it to
	Warn      bool  // it was reported often or goes to a blocked site
}

// Destination finds a slug. With ErrExpired, only ExpiredAt and Chosen are set. warnAfter is how many reports it takes to warn.
func (s *Store) Destination(ctx context.Context, slug string, warnAfter int) (Target, error) {
	var t Target
	var disabled, deleted bool
	err := s.db.QueryRowContext(ctx, `SELECT id, url, created_at, disabled_at IS NOT NULL, deleted_at IS NOT NULL, `+expiredAt+`,
			coalesce(expires_at <= unixepoch(), 0),
			flag = 1 OR dismissed_at IS NULL AND (SELECT count(*) FROM reports WHERE link_id = links.id) >= ?
		FROM links WHERE slug = ?`, warnAfter, slug).Scan(&t.ID, &t.URL, &t.CreatedAt, &disabled, &deleted, &t.ExpiredAt, &t.Chosen, &t.Warn)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return Target{}, ErrNotFound
	case err != nil:
		return Target{}, err
	case deleted:
		return Target{}, ErrDeleted
	case disabled:
		return Target{}, ErrDisabled
	case t.ExpiredAt > 0:
		return Target{ExpiredAt: t.ExpiredAt, Chosen: t.Chosen}, ErrExpired
	}
	return t, nil
}
