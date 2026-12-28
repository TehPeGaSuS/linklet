package server

import (
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"linklet/internal/blocklist"
	"linklet/internal/clicks"
)

func TestSettings(t *testing.T) {
	c, st := adminSite(t, "", "192.0.2.1")
	for _, method := range []string{"GET", "POST"} {
		if code, _ := c.do(method, "/api/admin/settings", map[string]any{"paused": true}); code != 401 {
			t.Errorf("%s without login: %d", method, code)
		}
	}
	c.login(pw)
	save := func(want int, field string, kv ...any) {
		t.Helper()
		in := map[string]any{}
		for i := 0; i < len(kv); i += 2 {
			in[kv[i].(string)] = kv[i+1]
		}
		code, out := c.do("POST", "/api/admin/settings", in)
		if f, _ := out["field"].(string); code != want || f != field {
			t.Errorf("%v: %d %v", kv, code, out)
		}
	}
	visitor := &client{h: c.h, header: map[string]string{"X-Forwarded-For": "203.0.113.1"}}
	link := func(who *client, slug string) int {
		path := "/api/links"
		if who == c {
			path = "/api/admin/links"
		}
		code, _ := who.do("POST", path, map[string]string{"url": "https://example.com", "slug": slug})
		return code
	}
	expect := func(what string, got, want any) {
		t.Helper()
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s: %v, want %v", what, got, want)
		}
	}

	save(422, "links_per_hour", "links_per_hour", 0)
	save(422, "links_per_day", "links_per_day", 1_000_000)
	save(422, "links_per_day", "links_per_hour", 50, "links_per_day", 49)
	save(422, "reports_per_day", "reports_per_hour", 50)
	save(422, "warn_after", "warn_after", 0)
	save(422, "pause_message", "pause_message", strings.Repeat("é", 501))
	save(422, "reserved", "reserved", []string{"fine", "not ok"})
	_, now := c.do("GET", "/api/admin/settings", nil)
	expect("refused settings were kept", now["links_per_hour"], 20)

	expect("a link before", link(visitor, "early"), 201)
	save(200, "", "reserved", []string{" Walter ", "walter", "", "admin", "early", "shop"})
	_, now = c.do("GET", "/api/admin/settings", nil)
	expect("reserved", now["reserved"], "[early shop walter]")
	expect("visitor takes a reserved ending", link(visitor, "WALTER"), 422)
	expect("admin takes it", link(c, "walter"), 201)
	expect("admin takes a built-in one", link(c, "login"), 422)
	if code, _ := visitor.do("GET", "/early", nil); code != 302 {
		t.Errorf("a link from before it was reserved: %d", code)
	}

	save(200, "", "paused", true)
	code, out := visitor.do("POST", "/api/links", map[string]string{"url": "https://example.com"})
	expect("while paused", code, 503)
	if !strings.Contains(out["error"].(string), "paused") {
		t.Error(out)
	}
	expect("admin while paused", link(c, "adminlink"), 201)
	save(200, "", "pause_message", `Back <soon> & "better"`)
	_, out = visitor.do("GET", "/", nil)
	if !strings.Contains(out["body"].(string), `data-paused="Back &lt;soon&gt; &amp; &#34;better&#34;"`) {
		t.Error(out)
	}
	if code, _ := visitor.do("GET", "/early", nil); code != 302 {
		t.Errorf("existing link while paused: %d", code)
	}
	save(200, "", "paused", false)
	if _, out = visitor.do("GET", "/", nil); strings.Contains(out["body"].(string), "data-paused") {
		t.Error("still paused")
	}

	save(200, "", "links_per_hour", 2)
	expect("second link", link(visitor, "second"), 201)
	expect("third link", link(visitor, "third"), 429)
	save(200, "", "links_per_hour", 3)
	expect("after raising the limit", link(visitor, "third"), 201)

	report := func(from string) int {
		v := &client{h: c.h, header: map[string]string{"X-Forwarded-For": from}}
		code, _ := v.do("POST", "/api/reports", map[string]string{"link": "early", "reason": "spam"})
		return code
	}
	save(200, "", "warn_after", 2, "reports_per_hour", 1)
	expect("report", report("203.0.113.5"), 201)
	expect("one too many", report("203.0.113.5"), 429)
	if code, _ := visitor.do("GET", "/early", nil); code != 302 {
		t.Errorf("after one report: %d", code)
	}
	report("203.0.113.6")
	if code, _ := visitor.do("GET", "/early", nil); code != 200 {
		t.Errorf("no warning after two reports: %d", code)
	}

	// Everything survives a restart.
	lists, _ := blocklist.New(t.Context(), st, blocklist.Sources)
	var dist fs.FS = fstest.MapFS{"index.html": {Data: []byte("<html lang=en>")}}
	h, err := New(st, lists, clicks.New(st), dist, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	c.h = h
	_, now = c.do("GET", "/api/admin/settings", nil)
	expect("after a restart", fmt.Sprint(now["warn_after"], now["links_per_hour"], now["links_per_day"], now["reserved"]), "2 3 60 [early shop walter]")
}

func TestPrivacyPage(t *testing.T) {
	c, _ := adminSite(t, "")
	mentions := func() bool {
		code, out := c.do("GET", "/privacy", nil)
		body := out["body"].(string)
		if code != 200 || !strings.Contains(body, `data-page="privacy"`) {
			t.Fatal(code, body)
		}
		return strings.Contains(body, `data-cloudflare="true"`)
	}
	if mentions() {
		t.Error("mentions Cloudflare without being told")
	}
	c.login(pw)
	c.do("POST", "/api/admin/settings", map[string]any{"cloudflare": true})
	if !mentions() {
		t.Error("does not mention Cloudflare")
	}
}
