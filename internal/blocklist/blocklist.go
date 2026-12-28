package blocklist

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"linklet/internal/store"
)

const (
	maxAge     = 24 * time.Hour // how old a list gets before it is updated
	retryAfter = time.Hour
	maxSize    = 64 << 20
	fewest     = 100 // a list with fewer domains is broken
)

// Source is a list to download.
type Source struct {
	Name  string
	Title string
	About string
	URL   string
}

const (
	threats    = "threats"
	shorteners = "shorteners"
	hagezi     = "https://cdn.jsdelivr.net/gh/hagezi/dns-blocklists@latest/wildcard/"
)

var Sources = []Source{
	{threats, "Dangerous sites", "Phishing, malware and scams, from HaGeZi's Threat Intelligence Feeds", hagezi + "tif.medium-onlydomains.txt"},
	{shorteners, "Other shorteners", "They hide where a link really goes, from HaGeZi's URL Shortener list", hagezi + "urlshortener-onlydomains.txt"},
}

// Verdict says why a site is blocked.
type Verdict int

const (
	Fine Verdict = iota
	Blocked
	Dangerous
	Shortener
)

// Message explains a verdict to whoever tried to make a link.
func (v Verdict) Message() string {
	switch v {
	case Blocked:
		return "Links to that site can't be shortened here."
	case Dangerous:
		return "That site is on a list of dangerous sites, so it can't be shortened."
	case Shortener:
		return "That is another link shortener. Use the link it leads to instead."
	}
	return ""
}

type state struct {
	rules map[string]bool // true is blocked, false is allowed
	lists map[string]set
}

type Manager struct {
	store   *store.Store
	sources []Source
	client  *http.Client

	now     atomic.Pointer[state]
	change  sync.Mutex // held while replacing now
	jobs    sync.Mutex // one update or check of all links at a time
	busy    atomic.Bool
	update  chan struct{}
	recheck chan struct{}
}

// New loads the lists and rules in the database. It downloads nothing, see Run.
func New(ctx context.Context, st *store.Store, sources []Source) (*Manager, error) {
	m := &Manager{store: st, sources: sources, client: &http.Client{Timeout: 3 * time.Minute},
		update: make(chan struct{}, 1), recheck: make(chan struct{}, 1)}
	for _, s := range sources {
		if err := st.AddLists(ctx, s.Name); err != nil {
			return nil, err
		}
	}
	return m, m.reload(ctx)
}

// reload reads everything from the database again.
func (m *Manager) reload(ctx context.Context) error {
	m.change.Lock()
	defer m.change.Unlock()
	rules, err := m.store.Rules(ctx)
	if err != nil {
		return err
	}
	next := &state{rules, map[string]set{}}
	for _, s := range m.sources {
		l, err := m.store.List(ctx, s.Name)
		if err != nil {
			return err
		}
		if !l.Enabled || l.Domains == 0 {
			continue
		}
		body, err := m.store.ListBody(ctx, s.Name)
		if err != nil {
			return err
		}
		zr, err := gzip.NewReader(bytes.NewReader(body))
		if err != nil {
			return fmt.Errorf("blocklist %s: %w", s.Name, err)
		}
		if next.lists[s.Name], err = parse(zr); err != nil {
			return fmt.Errorf("blocklist %s: %w", s.Name, err)
		}
	}
	m.now.Store(next)
	return nil
}

// Check looks up the site of a clean destination.
func (m *Manager) Check(link string) Verdict {
	u, err := url.Parse(link)
	if err != nil {
		return Fine
	}
	host, st := u.Hostname(), m.now.Load()
	verdict := Fine
	// The admin's own rules come first, and the most specific one wins.
	look := func(d string) bool {
		blocked, found := st.rules[d]
		if found && blocked {
			verdict = Blocked
		}
		return found
	}
	if _, err := netip.ParseAddr(host); err == nil {
		look(host)
		return verdict
	}
	if parents(host, look) {
		return verdict
	}
	parents(host, func(d string) bool {
		if st.lists[threats].has(d) {
			verdict = Dangerous
		} else if verdict == Fine && st.lists[shorteners].has(d) {
			verdict = Shortener
		}
		return verdict == Dangerous
	})
	return verdict
}

// Run keeps the lists up to date until ctx ends.
func (m *Manager) Run(ctx context.Context) {
	tick := time.NewTicker(10 * time.Minute)
	defer tick.Stop()
	m.Recheck()
	m.updateAll(ctx, false)
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			m.updateAll(ctx, false)
		case <-m.update:
			m.updateAll(ctx, true)
		case <-m.recheck:
			m.checkLinks(ctx)
		}
	}
}

// Update asks Run to update all lists now.
func (m *Manager) Update() { m.busy.Store(true); poke(m.update) }

// Recheck asks Run to compare all links with the lists.
func (m *Manager) Recheck() { poke(m.recheck) }

// Updating reports whether an update is going on.
func (m *Manager) Updating() bool { return m.busy.Load() }

func poke(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

func (m *Manager) updateAll(ctx context.Context, now bool) {
	m.busy.Store(true)
	defer m.busy.Store(false)
	changed := false
	for _, s := range m.sources {
		l, err := m.store.List(ctx, s.Name)
		if err != nil {
			log.Printf("blocklist %s: %v", s.Name, err)
			continue
		}
		age := func(t int64) time.Duration { return time.Since(time.Unix(t, 0)) }
		if !l.Enabled || !now && (age(l.UpdatedAt) < maxAge || age(l.TriedAt) < retryAfter) {
			continue
		}
		fresh, err := m.download(ctx, s, l)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			log.Printf("blocklist %s: %v", s.Name, err)
			err = m.store.ListTried(ctx, s.Name, reason(err))
		} else if !fresh {
			err = m.store.ListTried(ctx, s.Name, "")
		}
		if err != nil {
			log.Printf("blocklist %s: %v", s.Name, err)
		}
		changed = changed || fresh
	}
	if !changed {
		return
	}
	if err := m.reload(ctx); err != nil {
		log.Printf("load blocklists: %v", err)
		return
	}
	m.checkLinks(ctx)
}

// problem is an error worded for the panel.
type problem string

func (p problem) Error() string { return string(p) }

func reason(err error) string {
	var p problem
	if errors.As(err, &p) {
		return string(p)
	}
	return "The download failed. The server's log says why."
}

// download fetches a list and saves it, unless it has not changed.
func (m *Manager) download(ctx context.Context, s Source, l store.List) (fresh bool, err error) {
	req, err := http.NewRequestWithContext(ctx, "GET", s.URL, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("User-Agent", "Linklet")
	if l.ETag != "" && l.Domains > 0 {
		req.Header.Set("If-None-Match", l.ETag)
	}
	res, err := m.client.Do(req)
	if err != nil {
		return false, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotModified {
		return false, nil
	}
	if res.StatusCode != http.StatusOK {
		return false, problem("The list's server answered " + res.Status + ".")
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxSize+1))
	if err != nil {
		return false, err
	}
	if len(body) > maxSize {
		return false, problem("The list is too big.")
	}
	domains, err := parse(bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	if len(domains) < fewest {
		return false, problem("The download did not contain a list of domains.")
	}
	var packed bytes.Buffer
	zw := gzip.NewWriter(&packed)
	zw.Write(body)
	if err := zw.Close(); err != nil {
		return false, err
	}
	if err := m.store.SaveList(ctx, s.Name, packed.Bytes(), len(domains), res.Header.Get("ETag")); err != nil {
		return false, err
	}
	log.Printf("blocklist %s updated, %d domains", s.Name, len(domains))
	return true, nil
}

// checkLinks marks existing links to blocked or dangerous sites. Links to
// other shorteners are left alone.
func (m *Manager) checkLinks(ctx context.Context) {
	m.jobs.Lock()
	defer m.jobs.Unlock()
	n, err := m.store.Reflag(ctx, func(u string) bool {
		v := m.Check(u)
		return v == Blocked || v == Dangerous
	})
	if err != nil && ctx.Err() == nil {
		log.Printf("check links: %v", err)
	}
	if n > 0 {
		log.Printf("%d existing links go to blocked sites", n)
	}
}

// Status is a list as the panel shows it.
type Status struct {
	Source
	store.List
}

func (m *Manager) Status(ctx context.Context) ([]Status, map[string]bool, error) {
	var out []Status
	for _, s := range m.sources {
		l, err := m.store.List(ctx, s.Name)
		if err != nil {
			return nil, nil, err
		}
		out = append(out, Status{s, l})
	}
	return out, m.now.Load().rules, nil
}

// Enable switches a list on or off.
func (m *Manager) Enable(ctx context.Context, name string, on bool) error {
	if err := m.store.EnableList(ctx, name, on); err != nil {
		return err
	}
	if err := m.reload(ctx); err != nil {
		return err
	}
	m.Recheck()
	if l, err := m.store.List(ctx, name); on && err == nil && time.Since(time.Unix(l.UpdatedAt, 0)) > maxAge {
		m.Update()
	}
	return nil
}

// SetRule blocks or always allows a domain and everything below it.
func (m *Manager) SetRule(ctx context.Context, domain string, blocked bool) error {
	return m.changeRules(ctx, m.store.SetRule(ctx, strings.ToLower(domain), blocked))
}

func (m *Manager) DeleteRule(ctx context.Context, domain string) error {
	return m.changeRules(ctx, m.store.DeleteRule(ctx, domain))
}

func (m *Manager) changeRules(ctx context.Context, err error) error {
	if err != nil {
		return err
	}
	m.change.Lock()
	defer m.change.Unlock()
	rules, err := m.store.Rules(ctx)
	if err != nil {
		return err
	}
	m.now.Store(&state{rules, m.now.Load().lists})
	m.Recheck()
	return nil
}
