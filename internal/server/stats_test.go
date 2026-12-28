package server

import (
	"fmt"
	"strings"
	"testing"
)

func TestStats(t *testing.T) {
	c, _ := adminSite(t, "")
	browser := &client{h: c.h, header: map[string]string{"User-Agent": "Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0", "Referer": "https://news.example/item?id=1"}}
	_, out := browser.do("POST", "/api/links", map[string]string{"url": "https://example.com/x?a=1&b=2", "slug": "abc"})
	_, token, _ := strings.Cut(out["manage_url"].(string), "#")
	for range 3 {
		browser.do("GET", "/abc", nil)
	}
	c.do("GET", "/abc", nil) // no user agent
	code, page := browser.do("GET", "/abc+", nil)
	body := page["body"].(string)
	if code != 200 || !strings.Contains(body, `data-page="preview" data-to="https://example.com/x?a=1&amp;b=2" data-short="http://short.test/abc"`) || !strings.Contains(body, `data-warn="false"`) {
		t.Errorf("preview: %d %s", code, body)
	}
	if code, _ := browser.do("GET", "/nope+", nil); code != 404 {
		t.Errorf("preview of nothing: %d", code)
	}
	check := func(who string, code int, out map[string]any, days int) {
		t.Helper()
		d := out["days"].([]any)
		got := fmt.Sprint(code, out["total"], out["total_bots"], len(d), d[len(d)-1].(map[string]any)["clicks"], out["referrers"], out["browsers"], out["systems"])
		want := fmt.Sprintf("200 3 1 %d 3 [map[count:3 name:news.example]] [map[count:3 name:Firefox]] [map[count:3 name:Linux]]", days)
		if got != want {
			t.Errorf("%s: %s\nwant %s", who, got, want)
		}
	}
	code, out = browser.do("POST", "/api/manage/stats", map[string]any{"token": token, "days": 7})
	check("owner", code, out, 7)
	if code, _ := browser.do("POST", "/api/manage/stats", map[string]any{"token": "abc"}); code != 404 {
		t.Errorf("stats without the secret: %d", code)
	}
	if code, _ := browser.do("GET", "/api/admin/links/1/stats", nil); code != 401 {
		t.Errorf("stats without login: %d", code)
	}
	c.login(pw)
	code, out = c.do("GET", "/api/admin/links/1/stats?days=5000", nil)
	check("admin", code, out, 30)
	_, out = c.do("GET", "/api/admin/links", nil)
	if n := out["links"].([]any)[0].(map[string]any)["clicks"]; n != 3.0 {
		t.Errorf("clicks in the list: %v", n)
	}
}
