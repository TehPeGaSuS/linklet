package store

import "context"

type List struct {
	Name      string
	Enabled   bool
	Domains   int
	ETag      string
	UpdatedAt int64 // last time the copy here was known to be current
	TriedAt   int64
	Error     string // why the last try failed, empty if it worked
}

// AddLists makes sure these lists exist, switched on.
func (s *Store) AddLists(ctx context.Context, names ...string) error {
	for _, n := range names {
		if _, err := s.db.ExecContext(ctx, "INSERT INTO blocklists (name) VALUES (?) ON CONFLICT DO NOTHING", n); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) List(ctx context.Context, name string) (List, error) {
	l := List{Name: name}
	err := s.db.QueryRowContext(ctx, "SELECT enabled, domains, etag, updated_at, tried_at, error FROM blocklists WHERE name = ?", name).
		Scan(&l.Enabled, &l.Domains, &l.ETag, &l.UpdatedAt, &l.TriedAt, &l.Error)
	return l, err
}

// ListBody returns the compressed copy of a list, or nil if there is none.
func (s *Store) ListBody(ctx context.Context, name string) (body []byte, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT body FROM blocklists WHERE name = ?", name).Scan(&body)
	return body, err
}

func (s *Store) SaveList(ctx context.Context, name string, body []byte, domains int, etag string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE blocklists SET body = ?, domains = ?, etag = ?, error = '',
		updated_at = unixepoch(), tried_at = unixepoch() WHERE name = ?`, body, domains, etag, name)
	return err
}

// ListTried notes a try that brought nothing new. problem is empty if the
// copy here is still current.
func (s *Store) ListTried(ctx context.Context, name, problem string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE blocklists SET error = ?1, tried_at = unixepoch(),
		updated_at = CASE WHEN ?1 = '' THEN unixepoch() ELSE updated_at END WHERE name = ?2`, problem, name)
	return err
}

func (s *Store) EnableList(ctx context.Context, name string, on bool) error {
	res, err := s.db.ExecContext(ctx, "UPDATE blocklists SET enabled = ? WHERE name = ?", on, name)
	return oneRow(res, err)
}

// Rules returns the admin's own domains: true is blocked, false is allowed.
func (s *Store) Rules(ctx context.Context) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT domain, blocked FROM domain_rules")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rules := map[string]bool{}
	for rows.Next() {
		var d string
		var b bool
		if err := rows.Scan(&d, &b); err != nil {
			return nil, err
		}
		rules[d] = b
	}
	return rules, rows.Err()
}

func (s *Store) SetRule(ctx context.Context, domain string, blocked bool) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO domain_rules (domain, blocked) VALUES (?, ?) ON CONFLICT DO UPDATE SET blocked = excluded.blocked", domain, blocked)
	return err
}

func (s *Store) DeleteRule(ctx context.Context, domain string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM domain_rules WHERE domain = ?", domain)
	return err
}

// Reflag goes through all links and marks those for which bad returns true.
// A mark the admin dismissed stays dismissed for as long as bad says so.
func (s *Store) Reflag(ctx context.Context, bad func(url string) bool) (marked int, err error) {
	type change struct {
		id   int64
		flag int
	}
	for last := int64(0); ; {
		rows, err := s.db.QueryContext(ctx, "SELECT id, url, flag FROM links WHERE id > ? AND deleted_at IS NULL ORDER BY id LIMIT 1000", last)
		if err != nil {
			return marked, err
		}
		n := 0
		var changes []change
		for rows.Next() {
			var u string
			var flag int
			if err := rows.Scan(&last, &u, &flag); err != nil {
				rows.Close()
				return marked, err
			}
			n++
			switch is := bad(u); {
			case is && flag == flagNone:
				changes = append(changes, change{last, flagOpen})
				marked++
			case !is && flag != flagNone:
				changes = append(changes, change{last, flagNone})
			}
		}
		if err := rows.Err(); err != nil {
			return marked, err
		}
		if len(changes) > 0 {
			tx, err := s.db.BeginTx(ctx, nil)
			if err != nil {
				return marked, err
			}
			for _, c := range changes {
				if _, err := tx.ExecContext(ctx, "UPDATE links SET flag = ? WHERE id = ? AND deleted_at IS NULL", c.flag, c.id); err != nil {
					tx.Rollback()
					return marked, err
				}
			}
			if err := tx.Commit(); err != nil {
				return marked, err
			}
		}
		if n < 1000 {
			return marked, nil
		}
	}
}
