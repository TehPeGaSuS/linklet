package server

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"database/sql"

	"linklet/internal/blocklist"
	"linklet/internal/clicks"
	"linklet/internal/store"
	"testing/fstest"
)

func TestManage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	lists, _ := blocklist.New(t.Context(), st, blocklist.Sources)
	h, err := New(st, lists, clicks.New(st), fstest.MapFS{"index.html": {Data: []byte("<html lang=en>")}}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	db, _ := sql.Open("sqlite", path)
	defer db.Close()
	c := &client{h: h}
	create := func(slug string) string {
		t.Helper()
		code, out := c.do("POST", "/api/links", map[string]string{"url": "https://example.com/old", "slug": slug})
		m, _ := out["manage_url"].(string)
		base, token, _ := strings.Cut(m, "#")
		if code != 201 || base != "http://short.test/manage" || len(token) < 26 {
			t.Fatal(code, out)
		}
		return token
	}
	call := func(what, token, url string, want int) map[string]any {
		t.Helper()
		code, out := c.do("POST", "/api/manage"+what, map[string]string{"token": token, "url": url})
		if code != want {
			t.Errorf("%s: %d %v, want %d", what, code, out, want)
		}
		return out
	}
	location := func(slug string) string {
		r := do(h, "GET", "/"+slug, "")
		return r.Header().Get("Location")
	}
	one, two := create("one"), create("two")
	for _, bad := range []string{"", "x", strings.ToLower(one), one[1:]} {
		call("", bad, "", 404)
		call("/destination", bad, "https://example.com/bad", 404)
		call("/delete", bad, "", 404)
	}
	out := call("", one, "", 200)
	if out["slug"] != "one" || out["url"] != "https://example.com/old" || out["editable_until"].(float64)-out["created_at"].(float64) != 900 {
		t.Error(out)
	}

	db.Exec("UPDATE links SET dismissed_at = 1, flag = 2")
	call("/destination", one, "javascript:alert(1)", 422)
	lists.SetRule(t.Context(), "blocked.example", true)
	call("/destination", one, "https://blocked.example", 422)
	call("/destination", one, "example.com/new", 200)
	if location("one") != "https://example.com/new" || location("two") != "https://example.com/old" {
		t.Error("wrong link changed")
	}
	var dismissed, flag int
	db.QueryRow("SELECT dismissed_at IS NOT NULL, flag FROM links WHERE slug = 'one'").Scan(&dismissed, &flag)
	if dismissed != 0 || flag != 0 {
		t.Error("a dismissal covers the new destination")
	}

	db.Exec("UPDATE links SET created_at = created_at - 901")
	call("/destination", one, "https://example.com/late", 403)
	db.Exec("UPDATE links SET created_at = unixepoch(), disabled_at = 1 WHERE slug = 'two'")
	call("/destination", two, "https://example.com/off", 403)
	if out := call("", two, "", 200); out["disabled"] != true {
		t.Error(out)
	}

	call("/delete", one, "", 200)
	call("/delete", one, "", 404)
	call("", one, "", 404)
	if code, _ := c.do("GET", "/one", nil); code != 410 {
		t.Errorf("deleted link: %d", code)
	}
	if code, _ := c.do("POST", "/api/links", map[string]string{"url": "https://example.com", "slug": "one"}); code != 409 {
		t.Errorf("slug free again: %d", code)
	}
	for _, f := range []string{path, path + "-wal"} {
		if b, _ := os.ReadFile(f); bytes.Contains(b, []byte(two)) {
			t.Error("the secret itself is in the database")
		}
	}
}
