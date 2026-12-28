package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func post(h http.Handler, from, slug string, captcha any) *httptest.ResponseRecorder {
	b, _ := json.Marshal(map[string]any{"url": "https://example.com", "slug": slug, "captcha": captcha})
	r := httptest.NewRequest("POST", "/api/links", strings.NewReader(string(b)))
	r.Host = "short.test"
	r.RemoteAddr = from
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestCaptchaNeeded(t *testing.T) {
	h, _ := newSite(t, "")
	const me = "192.0.2.1:1"
	good := solve(h, me)
	wrong := map[string]any{"salt": good["salt"], "number": good["number"].(int64) + 1, "signature": good["signature"]}
	longer := map[string]any{"salt": strings.Replace(good["salt"].(string), ".1", ".9", 1), "number": good["number"], "signature": good["signature"]}
	for name, c := range map[string]any{"none": nil, "empty": map[string]any{}, "wrong number": wrong, "later expiry": longer} {
		if w := post(h, me, "", c); w.Code != 403 || !strings.Contains(w.Body.String(), `"field":"captcha"`) {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	if w := post(h, me, "admin", good); w.Code != 422 {
		t.Errorf("bad slug: %d", w.Code)
	}
	if w := post(h, me, "", good); w.Code != 201 {
		t.Errorf("a refused slug must not use up the captcha: %d %s", w.Code, w.Body)
	}
	if w := post(h, me, "", good); w.Code != 403 {
		t.Errorf("used twice: %d", w.Code)
	}
	other, _ := newSite(t, "")
	if w := post(other, me, "", solve(h, me)); w.Code != 403 {
		t.Errorf("from another server: %d", w.Code)
	}
	// Many at once with one solution.
	one := solve(h, me)
	var ok atomic.Int32
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if post(h, me, "", one).Code == 201 {
				ok.Add(1)
			}
		})
	}
	wg.Wait()
	if ok.Load() != 1 {
		t.Errorf("one solution made %d links", ok.Load())
	}
}

func TestCaptchaExpires(t *testing.T) {
	now := time.Unix(1.8e9, 0)
	c := newCaptcha()
	c.now = func() time.Time { return now }
	solveIt := func() solution {
		ch := c.issue(50)
		n := int64(0)
		for captchaHash(ch.Salt, n) != ch.Hash {
			n++
		}
		if len(ch.Salt)+9 > 55 {
			t.Fatalf("%q does not leave room for the number in one block", ch.Salt)
		}
		return solution{ch.Salt, n, ch.Signature}
	}
	a, b := solveIt(), solveIt()
	now = now.Add(captchaLife - time.Second)
	if !c.accept(a) {
		t.Error("refused in time")
	}
	now = now.Add(time.Second)
	if c.accept(b) || c.accept(a) {
		t.Error("accepted after it expired")
	}
	if !c.accept(solveIt()) || len(c.used) != 1 {
		t.Errorf("%d used challenges remembered", len(c.used))
	}
}

func TestLinksPerHour(t *testing.T) {
	h, _ := newSite(t, "")
	const me = "198.51.100.1:1"
	if w := post(h, me, "mine", solve(h, me)); w.Code != 201 {
		t.Fatal(w.Code)
	}
	for range 3 { // a taken slug does not count
		if w := post(h, me, "mine", solve(h, me)); w.Code != 409 {
			t.Fatal(w.Code)
		}
	}
	for i := 1; i < linksPerHour; i++ {
		c := solve(h, me)
		if want := baseWork << min(i/5, 3); c["max"] != want {
			t.Errorf("work for link %d: %v, want %d", i+1, c["max"], want)
		}
		if w := post(h, me, "", c); w.Code != 201 {
			t.Fatalf("link %d: %d %s", i+1, w.Code, w.Body)
		}
	}
	w := post(h, me, "", solve(h, me))
	if w.Code != 429 || w.Header().Get("Retry-After") != "3600" && w.Header().Get("Retry-After") != "3599" || !strings.Contains(w.Body.String(), "60 minutes") {
		t.Errorf("over the limit: %d %v %s", w.Code, w.Header(), w.Body)
	}
	if w := post(h, "198.51.100.2:1", "", solve(h, me)); w.Code != 201 {
		t.Errorf("someone else: %d", w.Code)
	}
}

func TestLimiter(t *testing.T) {
	now := time.Unix(1.8e9, 0)
	l := newLimiter(2, 3)
	l.now = func() time.Time { return now }
	me := netip.MustParsePrefix("192.0.2.1/32")
	step := func(after, want time.Duration) {
		t.Helper()
		now = now.Add(after)
		if wait, _ := l.take(me); wait != want {
			t.Fatalf("wait %s, want %s", wait, want)
		}
	}
	step(0, 0)
	step(10*time.Minute, 0)
	step(10*time.Minute, 40*time.Minute)
	step(40*time.Minute, 0)         // the first is an hour old
	step(2*time.Hour, 21*time.Hour) // three today
	step(21*time.Hour, 0)
	now = now.Add(25 * time.Hour)
	l.take(netip.MustParsePrefix("192.0.2.2/32"))
	if len(l.seen) != 1 {
		t.Errorf("%d visitors remembered", len(l.seen))
	}

	// Hopping between the /64 networks of one /48.
	l = newLimiter(2, 3)
	made := 0
	for i := range 100 {
		if wait, _ := l.take(netip.MustParsePrefix(fmt.Sprintf("2001:db8:1:%x::/64", i))); wait == 0 {
			made++
		}
	}
	if made != 2*wideFactor {
		t.Errorf("one /48 made %d links", made)
	}
	_, undo := l.take(netip.MustParsePrefix("2001:db8:2:1::/64"))
	undo()
	if len(l.seen) != 11 {
		t.Errorf("undo left something: %d", len(l.seen))
	}
}
