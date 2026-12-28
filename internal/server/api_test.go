package server

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAPI(t *testing.T) {
	c, _ := adminSite(t, "")
	from := "192.0.2.1"
	send := func(typ, body string, header ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api", strings.NewReader(body))
		r.Host, r.RemoteAddr = "short.test", from+":1000"
		r.Header.Set("Content-Type", typ)
		for i := 0; i < len(header); i += 2 {
			r.Header.Set(header[i], header[i+1])
		}
		w := httptest.NewRecorder()
		c.h.ServeHTTP(w, r)
		return w
	}
	const form = "application/x-www-form-urlencoded"
	want := func(what string, w *httptest.ResponseRecorder, code int, text string) {
		t.Helper()
		if w.Code != code || !strings.Contains(w.Body.String(), text) {
			t.Errorf("%s: %d %s", what, w.Code, w.Body)
		}
	}
	w := send(form, "url=https%3A%2F%2Fexample.com%2F%3Fa%3D1%26b%3D2&slug=one&expires=7d")
	if m := w.Header().Get("X-Manage-Link"); w.Code != 201 || w.Body.String() != "http://short.test/one\n" || !strings.HasPrefix(m, "http://short.test/manage#") {
		t.Fatal(w.Code, w.Body, m)
	} else {
		_, out := c.do("POST", "/api/manage", map[string]string{"token": strings.Split(m, "#")[1]})
		if d := time.Until(time.Unix(int64(out["ends_at"].(float64)), 0)).Hours() / 24; out["url"] != "https://example.com/?a=1&b=2" || d < 6.9 || d > 7.1 {
			t.Error(out, d)
		}
	}
	want("json", send("application/json", `{"url":"https://example.com","slug":"two"}`, "Accept", "application/json"), 201, `"short_url":"http://short.test/two"`)
	want("multipart", send("multipart/form-data; boundary=x", "--x\r\nContent-Disposition: form-data; name=\"url\"\r\n\r\nhttps://example.com\r\n--x--\r\n"), 201, "http://short.test/")
	// None of these may use up the limit.
	want("half a link", send(form, "url=https://example.com/?a=1&b=2"), 400, "--data-urlencode")
	want("no type", send("", "https://example.com"), 400, "/api")
	want("bad json", send("application/json", `{"url":`), 400, "read")
	want("too long", send(form, "url="+strings.Repeat("a", maxBody)), 413, "too long")
	want("no url", send(form, "slug=abc"), 422, "")
	want("taken", send(form, "url=https://example.com&slug=one"), 409, "taken")
	want("json error", send(form, "url=nonsense", "Accept", "application/json"), 422, `"error"`)
	for _, bad := range []string{"7", "d", "0d", "-1d", "366d", "53w", "9999999999999999999h", "1y", "1.5d"} {
		want("expires "+bad, send(form, "url=https://example.com&expires="+bad), 422, "like 12h")
	}
	want("from another site", send(form, "url=https://example.com", "Sec-Fetch-Site", "cross-site"), 403, "")
	for range apiPerDay - 3 {
		want("within the limit", send(form, "url=https://example.com"), 201, "")
	}
	if w := send(form, "url=https://example.com"); w.Code != 429 || w.Header().Get("Retry-After") == "" || !strings.Contains(w.Body.String(), "Wait 24 hours") {
		t.Error("limit:", w.Code, w.Body)
	}
	from = "192.0.2.2"
	want("somebody else", send(form, "url=https://example.com"), 201, "")

	if code, _ := c.do("POST", "/api/admin/keys", map[string]string{"name": "x"}); code != 401 {
		t.Errorf("made a key without login: %d", code)
	}
	c.login(pw)
	c.do("POST", "/api/admin/settings", map[string]any{"api_per_day": 5, "api_total_per_day": 12, "reserved": []string{"mine"}})
	want("one more for everyone", send(form, "url=https://example.com"), 201, "")
	from = "192.0.2.3"
	want("limit for everyone", send(form, "url=https://example.com"), 429, "This site has made all")
	if code, out := c.do("POST", "/api/admin/keys", map[string]string{"name": " "}); code != 422 || out["field"] != "name" {
		t.Error(code, out)
	}
	_, out := c.do("POST", "/api/admin/keys", map[string]string{"name": "bot"})
	key := "Bearer " + out["key"].(string)
	c.do("POST", "/api/admin/settings", map[string]any{"api_per_day": 0, "paused": true})
	want("keyless off", send(form, "url=https://example.com"), 401, "need a key")
	want("wrong key", send(form, "url=https://example.com", "Authorization", key+"x"), 401, "doesn't work")
	w = send(form, "url=https://example.com&slug=mine", "Authorization", key)
	want("key", w, 201, "http://short.test/mine\n")
	if w.Header().Get("X-Manage-Link") != "" {
		t.Error("links made with a key have no manage link")
	}
	want("blocked with a key", send(form, "url=http://short.test/one", "Authorization", key), 422, "")
	want("key and end", send(form, "url=https://example.com&slug=ends&expires=1h", "Authorization", key), 201, "")
	_, out = c.do("GET", "/api/admin/links?q=example", nil)
	l := out["links"].([]any)
	if got := fmt.Sprint(l[1].(map[string]any)["permanent"], l[0].(map[string]any)["permanent"], l[0].(map[string]any)["ends_at"] != 0.0); got != "true false true" {
		t.Error(got)
	}
	_, out = c.do("GET", "/api/admin/keys", nil)
	k := out["keys"].([]any)[0].(map[string]any)
	if k["name"] != "bot" || k["used_at"] == 0.0 || strings.Contains(out["body"].(string), key[7:]) {
		t.Error(out)
	}
	c.do("POST", "/api/admin/keys/delete", map[string]any{"id": k["id"]})
	want("deleted key", send(form, "url=https://example.com", "Authorization", key), 401, "")
	if code, out := c.do("GET", "/api", nil); code != 200 || !strings.Contains(out["body"].(string), "http://short.test/api") {
		t.Error(code, out)
	}
	for field, n := range map[string]int{"api_per_day": -1, "api_total_per_day": 0} {
		if code, out := c.do("POST", "/api/admin/settings", map[string]any{field: n}); code != 422 || out["field"] != field {
			t.Error(field, code, out)
		}
	}
}
