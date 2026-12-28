package server

import (
	"fmt"
	"net/http"
	"net/netip"
	"sync"
	"time"
)

// limiter caps how often each visitor may do something. It lives in memory,
// so no addresses are written to disk and a restart clears it.
type limiter struct {
	perHour, perDay int
	mu              sync.Mutex
	seen            map[netip.Prefix][]time.Time // oldest first
	swept           time.Time
	now             func() time.Time
}

// Free IPv6 tunnels come with a /48, which is 65536 networks of the size we
// count as one visitor, so a /48 as a whole gets this many times the limit.
const wideFactor = 5

func newLimiter(perHour, perDay int) *limiter {
	return &limiter{perHour: perHour, perDay: perDay, seen: map[netip.Prefix][]time.Time{}, now: time.Now}
}

func (l *limiter) set(perHour, perDay int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.perHour, l.perDay = perHour, perDay
}

// take counts one use, or returns how long to wait. A use that came to
// nothing can be given back by calling undo.
func (l *limiter) take(from netip.Prefix) (wait time.Duration, undo func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.swept) > 10*time.Minute {
		l.swept = now
		for k, uses := range l.seen {
			if now.Sub(uses[len(uses)-1]) >= 24*time.Hour {
				delete(l.seen, k)
			}
		}
	}
	keys := map[netip.Prefix]int{from: 1}
	if from.Addr().Is6() {
		wide, _ := from.Addr().Prefix(48)
		keys[wide] = wideFactor
	}
	for k, factor := range keys {
		uses := l.seen[k]
		for len(uses) > 0 && now.Sub(uses[0]) >= 24*time.Hour {
			uses = uses[1:]
		}
		for _, w := range []struct {
			max int
			per time.Duration
		}{{l.perHour * factor, time.Hour}, {l.perDay * factor, 24 * time.Hour}} {
			if len(uses) >= w.max {
				wait = max(wait, uses[len(uses)-w.max].Add(w.per).Sub(now))
			}
		}
	}
	if wait > 0 {
		return wait, nil
	}
	for k := range keys {
		uses := l.seen[k]
		for len(uses) > 0 && now.Sub(uses[0]) >= 24*time.Hour {
			uses = uses[1:]
		}
		l.seen[k] = append(uses, now)
	}
	return 0, func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		for k := range keys {
			uses := l.seen[k]
			for i := range uses {
				if uses[i].Equal(now) {
					l.seen[k] = append(uses[:i:i], uses[i+1:]...)
					break
				}
			}
			if len(l.seen[k]) == 0 {
				delete(l.seen, k)
			}
		}
	}
}

func (l *limiter) lastHour(from netip.Prefix) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for _, t := range l.seen[from] {
		if l.now().Sub(t) < time.Hour {
			n++
		}
	}
	return n
}

func seconds(wait time.Duration) int { return int((wait + time.Second - 1) / time.Second) }

// tooMany says that somebody has to wait. why is a full sentence.
func tooMany(why string, wait time.Duration) *problem {
	n := seconds(wait)
	text := fmt.Sprintf("%d seconds", n)
	if n > 90*60 {
		text = fmt.Sprintf("%d hours", (n+3599)/3600)
	} else if n > 90 {
		text = fmt.Sprintf("%d minutes", (n+59)/60)
	}
	return &problem{status: http.StatusTooManyRequests, message: why + " Wait " + text + " and try again.", wait: wait}
}

func slowDown(w http.ResponseWriter, why string, wait time.Duration) { tooMany(why, wait).send(w) }
