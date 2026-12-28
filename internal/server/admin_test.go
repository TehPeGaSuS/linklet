package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"linklet/internal/password"
	"linklet/internal/store"
)

const pw = "a good password"

type client struct {
	h      http.Handler
	cookie *http.Cookie
	header map[string]string
}

func (c *client) do(method, path string, body any) (int, map[string]any) {
	b, _ := json.Marshal(body)
	r := httptest.NewRequest(method, path, strings.NewReader(solved(c.h, path, string(b))))
	r.Host = "short.test"
	r.Header.Set("Content-Type", "application/json")
	for k, v := range c.header {
		r.Header.Set(k, v)
	}
	if c.cookie != nil {
		r.AddCookie(c.cookie)
	}
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, r)
	if got := w.Result().Cookies(); len(got) > 0 {
		c.cookie = got[0]
	}
	out := map[string]any{}
	json.Unmarshal(w.Body.Bytes(), &out)
	out["body"] = w.Body.String()
	return w.Code, out
}

func (c *client) login(pw string) int {
	code, _ := c.do("POST", "/api/admin/login", map[string]string{"username": "Walter", "password": pw})
	return code
}

func adminSite(t *testing.T, base string, proxies ...string) (*client, *store.Store) {
	h, st := newSite(t, base, proxies...)
	if created, err := st.SetAdmin(context.Background(), "walter", password.Hash(pw)); err != nil || !created {
		t.Fatal(created, err)
	}
	return &client{h: h}, st
}

func TestAdminNeedsLogin(t *testing.T) {
	c, _ := adminSite(t, "")
	c.do("POST", "/api/links", map[string]string{"url": "https://example.com", "slug": "keep"})
	try := func(when string) {
		for _, p := range []string{"GET session", "GET links", "POST links", "POST links/destination", "POST links/disable", "POST links/delete", "POST logout"} {
			method, path, _ := strings.Cut(p, " ")
			if code, _ := c.do(method, "/api/admin/"+path, map[string]any{"ids": []int{1}, "id": 1, "url": "https://evil.example"}); code != 401 {
				t.Errorf("%s: %s: %d", when, p, code)
			}
		}
	}
	try("no cookie")
	c.cookie = &http.Cookie{Name: "linklet", Value: "made-up"}
	try("made-up cookie")
	if code, _ := c.do("GET", "/keep", nil); code != 302 {
		t.Errorf("link changed: %d", code)
	}
	if code, out := c.do("GET", "/admin", nil); code != 200 || !strings.Contains(out["body"].(string), `data-page="admin"`) {
		t.Errorf("login page: %d %v", code, out)
	}
}

func TestSessions(t *testing.T) {
	a, st := adminSite(t, "https://short.test")
	if a.login("wrong password") != 401 || a.cookie != nil {
		t.Fatal("wrong password accepted")
	}
	if a.login(pw) != 200 {
		t.Fatal("login failed")
	}
	if k := a.cookie; !k.HttpOnly || !k.Secure || k.SameSite != http.SameSiteStrictMode || k.Name != "__Host-linklet" {
		t.Errorf("cookie %v", k)
	}
	alive := func(c *client) bool { code, _ := c.do("GET", "/api/admin/session", nil); return code == 200 }
	b := &client{h: a.h}
	b.login(pw)
	old := *b
	b.do("POST", "/api/admin/logout", map[string]bool{})
	if alive(&old) || !alive(a) {
		t.Error("logout must end just that session")
	}
	b.login(pw)
	old = *a
	a.do("POST", "/api/admin/logout", map[string]bool{"everywhere": true})
	if alive(&old) || alive(b) {
		t.Error("a session survived logging out everywhere")
	}
	b.login(pw)
	if created, err := st.SetAdmin(context.Background(), "WALTER", password.Hash("another password")); created || err != nil {
		t.Fatal(created, err)
	}
	if alive(b) || b.login(pw) != 401 || b.login("another password") != 200 {
		t.Error("password reset")
	}
}

func TestCrossSite(t *testing.T) {
	c, _ := adminSite(t, "https://short.test")
	c.login(pw)
	for _, site := range []string{"cross-site", "same-site"} {
		c.header = map[string]string{"Sec-Fetch-Site": site, "Origin": "https://evil.test"}
		if code, _ := c.do("POST", "/api/admin/links/delete", map[string]any{"ids": []int{1}}); code != 403 {
			t.Errorf("%s: %d", site, code)
		}
	}
}

func TestManageLinks(t *testing.T) {
	c, _ := adminSite(t, "")
	c.login(pw)
	list := func(q string) (slugs string, last float64, more bool) {
		_, out := c.do("GET", "/api/admin/links?"+q, nil)
		for _, l := range out["links"].([]any) {
			slugs += l.(map[string]any)["slug"].(string) + " "
			last = l.(map[string]any)["id"].(float64)
		}
		return slugs, last, out["more"].(bool)
	}
	for i := 1; i <= 60; i++ {
		c.do("POST", "/api/admin/links", map[string]string{"url": fmt.Sprintf("https://example.com/%d%%25", i), "slug": fmt.Sprintf("s_%02d", i)})
	}
	first, last, more := list("")
	if !strings.HasPrefix(first, "s_60 s_59 ") || !more {
		t.Fatal(first, more)
	}
	if rest, _, more := list(fmt.Sprintf("before=%.0f", last)); !strings.HasPrefix(rest, "s_10 ") || !strings.HasSuffix(rest, " s_01 ") || more {
		t.Fatal(rest, more)
	}
	for q, want := range map[string]string{"S_07": "s_07 ", "com/7%25": "s_07 ", "https://short.test/s_08": "s_08 ", "short.test/s_08": "s_08 ", "s-07": "", "%25%25": ""} {
		if got, _, _ := list("q=" + q); got != want {
			t.Errorf("search %q: %q", q, got)
		}
	}
	visit := func(slug string) string {
		code, out := c.do("GET", "/"+slug, nil)
		body := out["body"].(string)
		for _, p := range []string{"disabled", "deleted", "missing"} {
			if strings.Contains(body, `data-page="`+p) {
				return fmt.Sprint(code, p)
			}
		}
		return fmt.Sprint(code)
	}
	change := func(action string, ids ...int) {
		if code, out := c.do("POST", "/api/admin/links/"+action, map[string]any{"ids": ids}); code != 200 {
			t.Errorf("%s: %d %v", action, code, out)
		}
	}
	expect := func(slug, want string) {
		t.Helper()
		if got := visit(slug); got != want {
			t.Errorf("%s: %s, want %s", slug, got, want)
		}
	}
	change("disable", 1, 2)
	expect("s_01", "410disabled")
	expect("s_02", "410disabled")
	change("enable", 2)
	expect("s_02", "302")
	change("delete", 1, 2)
	change("enable", 1, 2)
	expect("s_01", "410deleted")
	expect("s_02", "410deleted")
	if code, _ := c.do("POST", "/api/links", map[string]string{"url": "https://example.com", "slug": "S_01"}); code != 409 {
		t.Errorf("deleted slug reused: %d", code)
	}
	for body, want := range map[[2]any]int{{3, "https://new.example/"}: 200, {3, "javascript:1x"}: 422, {1, "https://new.example/"}: 404} {
		if code, out := c.do("POST", "/api/admin/links/destination", map[string]any{"id": body[0], "url": body[1]}); code != want {
			t.Errorf("%v: %d %v", body, code, out)
		}
	}
	if found, _, _ := list("q=new.example"); found != "s_03 " {
		t.Errorf("after edit: %q", found)
	}
	if code, _ := c.do("POST", "/api/admin/links/explode", map[string]any{"ids": []int{3}}); code != 404 {
		t.Error("unknown action")
	}
	if code, _ := c.do("POST", "/api/admin/links/delete", map[string]any{"ids": []int{}}); code != 422 {
		t.Error("nothing selected")
	}
}

func TestLoginThrottle(t *testing.T) {
	c, _ := adminSite(t, "")
	c.header = map[string]string{"X-Forwarded-For": "198.51.100.7"}
	for i := range freeTries {
		if code := c.login("wrong password"); code != 401 {
			t.Fatalf("try %d: %d", i, code)
		}
	}
	// httptest connects from 192.0.2.1, which is not a trusted proxy, so a
	// made-up header must not get around the limit.
	c.header["X-Forwarded-For"] = "198.51.100.8"
	if code := c.login(pw); code != 429 {
		t.Fatalf("after too many tries: %d", code)
	}

	now := time.Unix(1e9, 0)
	th := newThrottle()
	th.now = func() time.Time { return now }
	from := netip.MustParsePrefix("192.0.2.1/32")
	for range freeTries {
		th.try(from)
	}
	for _, want := range []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 15 * time.Minute, 15 * time.Minute} {
		if got := th.try(from); got != want {
			t.Fatalf("wait %s, want %s", got, want)
		}
		now = now.Add(want)
		th.try(from)
	}
	if th.try(netip.MustParsePrefix("192.0.2.2/32")) != 0 {
		t.Error("others have to wait too")
	}
	now = now.Add(2 * time.Hour)
	th.try(netip.MustParsePrefix("192.0.2.3/32"))
	if len(th.seen) != 1 {
		t.Errorf("%d old entries kept", len(th.seen)-1)
	}
}

func TestVisitor(t *testing.T) {
	s := &Server{}
	for _, p := range []string{"127.0.0.1", "::1", "10.0.0.0/8"} {
		x, _ := parsePrefix(p)
		s.proxies = append(s.proxies, x)
	}
	for _, c := range [][3]string{
		{"192.0.2.9:1", "1.1.1.1", "192.0.2.9/32"},
		{"127.0.0.1:1", "", "127.0.0.1/32"},
		{"127.0.0.1:1", "6.6.6.6, 192.0.2.9", "192.0.2.9/32"},
		{"127.0.0.1:1", "6.6.6.6, 192.0.2.9, 10.1.1.1", "192.0.2.9/32"},
		{"127.0.0.1:1", "192.0.2.9, junk", "127.0.0.1/32"},
		{"[::1]:1", "2001:db8:1:2:3:4:5:6", "2001:db8:1:2::/64"},
		{"[::ffff:192.0.2.9]:1", "", "192.0.2.9/32"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c[0]
		if c[1] != "" {
			r.Header.Set("X-Forwarded-For", c[1])
		}
		if got := s.visitor(r).String(); got != c[2] {
			t.Errorf("%v: got %s", c, got)
		}
	}
}
