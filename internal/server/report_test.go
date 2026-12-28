package server

import (
	"fmt"
	"strings"
	"testing"
)

func TestReports(t *testing.T) {
	// Requests in tests come from 192.0.2.1. Let it pass on other addresses.
	c, _ := adminSite(t, "https://short.test", "192.0.2.1")
	c.login(pw)
	for _, s := range []string{"bad", "good", "ugly"} {
		c.do("POST", "/api/admin/links", map[string]string{"url": `https://example.com/` + s + `?a="><script>&b`, "slug": s})
	}
	visitor := &client{h: c.h, header: map[string]string{}}
	report := func(from string, body map[string]any) (int, string) {
		visitor.header["X-Forwarded-For"] = from
		code, out := visitor.do("POST", "/api/reports", body)
		f, _ := out["field"].(string)
		return code, f
	}
	for _, x := range []struct {
		body  map[string]any
		field string
	}{
		{map[string]any{"link": "", "reason": "spam"}, "link"},
		{map[string]any{"link": "nothere", "reason": "spam"}, "link"},
		{map[string]any{"link": "https://other.test/bad", "reason": "spam"}, "link"},
		{map[string]any{"link": "bad", "reason": "boring"}, "reason"},
		{map[string]any{"link": "bad", "reason": "other"}, "details"},
		{map[string]any{"link": "bad", "reason": "spam", "details": strings.Repeat("é", 2001)}, "details"},
		{map[string]any{"link": "bad", "reason": "spam", "email": "Me <me@example.com>"}, "email"},
	} {
		if code, field := report("203.0.113.1", x.body); code != 422 || field != x.field {
			t.Errorf("%.80v: %d %s", x.body, code, field)
		}
	}
	page := func(slug string) (int, string) {
		code, out := visitor.do("GET", "/"+slug, nil)
		return code, out["body"].(string)
	}
	list := func() (got []string) {
		_, out := c.do("GET", "/api/admin/reports", nil)
		for _, l := range out["links"].([]any) {
			m := l.(map[string]any)
			got = append(got, fmt.Sprintf("%s %d %v", m["slug"], len(m["reports"].([]any)), m["warning"]))
		}
		if int(out["total"].(float64)) != len(got) {
			t.Errorf("total %v", out["total"])
		}
		return got
	}
	expect := func(want ...string) {
		t.Helper()
		if got := list(); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	send := func(from, link string) {
		t.Helper()
		if code, field := report(from, map[string]any{"link": link, "reason": "phishing", "details": "Fake bank", "email": "me@example.com"}); code != 201 {
			t.Fatalf("report: %d %s", code, field)
		}
	}
	send("203.0.113.1", "good")
	// The same person, again and from other parts of the same /48.
	send("203.0.113.1", "https://short.test/BAD")
	send("203.0.113.1", "short.test/bad/")
	send("2001:db8:1:1::1", "bad")
	send("2001:db8:1:2::1", "bad")
	expect("bad 2 false", "good 1 false")
	if code, _ := page("bad"); code != 302 {
		t.Fatalf("warned too early: %d", code)
	}
	send("203.0.113.3", "bad")
	expect("bad 3 true", "good 1 false")
	code, body := page("bad")
	if code != 200 || !strings.Contains(body, `data-page="warning" data-to="https://example.com/bad?a=&#34;&gt;&lt;script&gt;&amp;b"`) {
		t.Fatalf("warning: %d %s", code, body)
	}

	c.do("POST", "/api/admin/links/dismiss", map[string]any{"ids": []int{1}})
	expect("good 1 false")
	for i := range 4 {
		send(fmt.Sprintf("203.0.113.%d", 10+i), "bad")
	}
	expect("bad 4 false", "good 1 false")
	if code, _ := page("bad"); code != 302 {
		t.Errorf("warning came back after dismissing: %d", code)
	}
	c.do("POST", "/api/admin/links/disable", map[string]any{"ids": []int{1}})
	c.do("POST", "/api/admin/links/delete", map[string]any{"ids": []int{2}})
	expect()
	for _, s := range []string{"bad", "good"} {
		if code, field := report("203.0.113.9", map[string]any{"link": s, "reason": "spam"}); code != 422 || field != "link" {
			t.Errorf("report of %s, which is off: %d", s, code)
		}
	}
	for range reportsPerHour {
		send("203.0.113.50", "ugly")
	}
	if code, _ := report("203.0.113.50", map[string]any{"link": "ugly", "reason": "spam"}); code != 429 {
		t.Errorf("no limit: %d", code)
	}
	if code, _ := visitor.do("GET", "/api/admin/reports", nil); code != 401 {
		t.Errorf("reports are public: %d", code)
	}
}

func TestBlockedSites(t *testing.T) {
	c, _ := adminSite(t, "")
	if code, _ := c.do("GET", "/api/admin/blocklists", nil); code != 401 {
		t.Errorf("blocklists are public: %d", code)
	}
	if code, _ := c.do("POST", "/api/admin/blocklists/rules", map[string]string{"domain": "x.test", "action": "block"}); code != 401 {
		t.Errorf("rules are public: %d", code)
	}
	c.login(pw)
	rule := func(domain, action string, want int) {
		t.Helper()
		if code, out := c.do("POST", "/api/admin/blocklists/rules", map[string]string{"domain": domain, "action": action}); code != want {
			t.Errorf("%s %s: %d %v", action, domain, code, out)
		}
	}
	rule("https://Bad.example/page", "block", 200)
	rule("*.other.example", "block", 200)
	rule("ok.other.example", "allow", 200)
	rule("com", "block", 422)
	rule("bad.example", "explode", 422)
	c.do("POST", "/api/admin/links", map[string]string{"url": "https://fine.example", "slug": "fine"})
	for u, want := range map[string]int{"http://www.bad.example/": 422, "bad.example:8080": 422, "https://x.other.example": 422, "https://ok.other.example": 201} {
		for _, path := range []string{"/api/links", "/api/admin/links"} {
			if code, out := c.do("POST", path, map[string]string{"url": u}); code != want {
				t.Errorf("%s %s: %d %v", path, u, code, out)
			}
		}
	}
	if code, _ := c.do("POST", "/api/admin/links/destination", map[string]any{"id": 1, "url": "https://bad.example"}); code != 422 {
		t.Errorf("edit to a blocked site: %d", code)
	}
	rule("bad.example", "remove", 200)
	if code, _ := c.do("POST", "/api/links", map[string]string{"url": "https://bad.example"}); code != 201 {
		t.Errorf("after removing the rule: %d", code)
	}
	_, out := c.do("GET", "/api/admin/blocklists", nil)
	if fmt.Sprint(out["blocked"], out["allowed"], len(out["lists"].([]any))) != "[other.example] [ok.other.example] 2" {
		t.Error(out)
	}
	if code, _ := c.do("POST", "/api/admin/blocklists/enable", map[string]any{"name": "nope", "enabled": true}); code != 404 {
		t.Errorf("unknown list: %d", code)
	}
}
