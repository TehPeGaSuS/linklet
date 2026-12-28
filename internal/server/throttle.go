package server

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

const (
	freeTries  = 5
	firstWait  = 30 * time.Second
	longWait   = 15 * time.Minute
	forgetting = time.Hour
)

// throttle slows down repeated wrong logins from the same place.
type throttle struct {
	mu    sync.Mutex
	seen  map[netip.Prefix]*tries
	swept time.Time
	now   func() time.Time
}

type tries struct {
	count int
	last  time.Time
	until time.Time
}

func newThrottle() *throttle {
	return &throttle{seen: map[netip.Prefix]*tries{}, now: time.Now}
}

// try counts an attempt, or returns how long to wait before the next one.
// Attempts count before the password is checked, so that sending many at
// once does not help.
func (t *throttle) try(from netip.Prefix) time.Duration {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	if now.Sub(t.swept) > time.Minute {
		t.swept = now
		for k, v := range t.seen {
			if now.Sub(v.last) > forgetting {
				delete(t.seen, k)
			}
		}
	}
	e := t.seen[from]
	if e == nil || now.Sub(e.last) > forgetting {
		e = &tries{}
		t.seen[from] = e
	}
	if wait := e.until.Sub(now); wait > 0 {
		return wait
	}
	e.count++
	e.last = now
	if over := e.count - freeTries; over >= 0 {
		e.until = now.Add(min(firstWait<<min(over, 10), longWait))
	}
	return 0
}

// succeeded forgets earlier wrong tries.
func (t *throttle) succeeded(from netip.Prefix) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.seen, from)
}

func parsePrefix(s string) (netip.Prefix, error) {
	if a, err := netip.ParseAddr(s); err == nil {
		a = a.Unmap()
		return netip.PrefixFrom(a, a.BitLen()), nil
	}
	return netip.ParsePrefix(s)
}

// visitor returns where a request comes from: an IPv4 address or an IPv6 /64,
// since one IPv6 user usually has a whole /64.
func (s *Server) visitor(r *http.Request) netip.Prefix {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	addr, _ := netip.ParseAddr(host)
	addr = addr.Unmap().WithZone("")
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	// Read from the right: each trusted proxy vouches for the one before it.
	for i := len(hops) - 1; i >= 0 && s.trusted(addr); i-- {
		next, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		addr = next.Unmap().WithZone("")
	}
	bits := 32
	if addr.Is6() {
		bits = 64
	}
	p, _ := addr.Prefix(bits)
	return p
}

func (s *Server) trusted(a netip.Addr) bool {
	for _, p := range s.proxies {
		if p.Contains(a) {
			return true
		}
	}
	return false
}
