package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"linklet/internal/blocklist"
	"linklet/internal/clicks"
	"linklet/internal/store"
)

func newSite(t *testing.T, base string, proxies ...string) (http.Handler, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	lists, err := blocklist.New(t.Context(), st, blocklist.Sources) // without Run: no downloads
	if err != nil {
		t.Fatal(err)
	}
	h, err := New(st, lists, clicks.New(st), fstest.MapFS{
		"index.html":    {Data: []byte("<html lang=en>")},
		"assets/app.js": {Data: []byte("1")},
		"favicon.svg":   {Data: []byte("<svg/>")},
	}, base, append(proxies, "127.0.0.1"))
	if err != nil {
		t.Fatal(err)
	}
	return h, st
}

func init() { baseWork = 500 }

// solved adds a solved captcha to the body of a new link.
func solved(h http.Handler, path, body string) string {
	var in map[string]any
	if path != "/api/links" && path != "/api/reports" || json.Unmarshal([]byte(body), &in) != nil || in == nil {
		return body
	}
	in["captcha"] = solve(h, "192.0.2.1:1")
	b, _ := json.Marshal(in)
	return string(b)
}

func solve(h http.Handler, from string) map[string]any {
	r := httptest.NewRequest("GET", "/api/captcha", nil)
	r.RemoteAddr = from
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	var c challenge
	json.Unmarshal(w.Body.Bytes(), &c)
	n := int64(0)
	for ; n < c.Max && captchaHash(c.Salt, n) != c.Hash; n++ {
	}
	return map[string]any{"salt": c.Salt, "number": n, "signature": c.Signature, "max": c.Max}
}

func do(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	body = solved(h, path, body)
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Host = "short.test:8090"
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestCreateAndFollow(t *testing.T) {
	h, _ := newSite(t, "")
	w := do(h, "POST", "/api/links", `{"url":"example.com/a?b=c"}`)
	var out map[string]string
	json.Unmarshal(w.Body.Bytes(), &out)
	if w.Code != 201 || len(out["slug"]) != 6 || out["short_url"] != "http://short.test:8090/"+out["slug"] {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	for _, path := range []string{out["slug"], strings.ToUpper(out["slug"])} {
		w = do(h, "GET", "/"+path, "")
		if w.Code != 302 || w.Header().Get("Location") != "https://example.com/a?b=c" || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: %d %v", path, w.Code, w.Header())
		}
	}
	if w = do(h, "HEAD", "/"+out["slug"], ""); w.Code != 302 {
		t.Fatalf("HEAD: %d", w.Code)
	}
}

func TestBaseURL(t *testing.T) {
	h, _ := newSite(t, "https://lnk.example/")
	if w := do(h, "POST", "/api/links", `{"url":"https://example.com","slug":"abc"}`); !strings.Contains(w.Body.String(), `"https://lnk.example/abc"`) {
		t.Fatal(w.Body)
	}
	for _, own := range []string{"https://lnk.example/abc", "http://short.test/abc"} {
		if w := do(h, "POST", "/api/links", `{"url":"`+own+`"}`); w.Code != 422 {
			t.Errorf("%s: %d", own, w.Code)
		}
	}
	st, _ := store.Open(filepath.Join(t.TempDir(), "t.db"))
	defer st.Close()
	for _, bad := range []string{"lnk.example", "ftp://lnk.example", "https://lnk.example/sub"} {
		if _, err := New(st, nil, clicks.New(st), fstest.MapFS{"index.html": {}}, bad, nil); err == nil {
			t.Errorf("base_url %q accepted", bad)
		}
	}
}

func TestRefused(t *testing.T) {
	h, _ := newSite(t, "")
	do(h, "POST", "/api/links", `{"url":"https://example.com","slug":"Taken"}`)
	for body, want := range map[string]struct {
		code  int
		field string
	}{
		`{"url":""}`:                                   {422, "url"},
		`{"url":"javascript:alert(1)"}`:                {422, "url"},
		`{"url":"https://example.com","slug":"admin"}`: {422, "slug"},
		`{"url":"https://example.com","slug":"a b c"}`: {422, "slug"},
		`{"url":"https://example.com","slug":"taken"}`: {409, "slug"},
		`not json`: {400, ""},
		`{"url":"` + strings.Repeat("a", maxBody) + `"}`: {413, "url"},
	} {
		w := do(h, "POST", "/api/links", body)
		var out map[string]string
		json.Unmarshal(w.Body.Bytes(), &out)
		if w.Code != want.code || out["field"] != want.field || out["error"] == "" {
			t.Errorf("%.50s: %d %s", body, w.Code, w.Body)
		}
	}
	r := httptest.NewRequest("POST", "/api/links", strings.NewReader(`{"url":"https://example.com"}`))
	r.Header.Set("Content-Type", "text/plain")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 415 {
		t.Errorf("text/plain: %d", w.Code)
	}
}

func TestPages(t *testing.T) {
	h, _ := newSite(t, "")
	for path, code := range map[string]int{"/": 200, "/nothing": 404, "/a/b/c": 404, "/assets/app.js": 200,
		"/assets/": 404, "/assets/nope.js": 404, "/favicon.svg": 200, "/index.html": 404} {
		w := do(h, "GET", path, "")
		if w.Code != code || w.Header().Get("Content-Security-Policy") == "" {
			t.Errorf("%s: %d, want %d", path, w.Code, code)
		}
	}
}

func TestVersion(t *testing.T) {
	h, _ := newSite(t, "")
	if b := do(h, "GET", "/", "").Body.String(); !strings.Contains(b, `data-version="dev"`) {
		t.Error("no version on the front page:", b)
	}
}
