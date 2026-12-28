package server

import (
	"strings"
	"testing"
	"time"
)

func TestExpiry(t *testing.T) {
	c, st := adminSite(t, "")
	_, out := c.do("POST", "/api/links", map[string]string{"url": "https://example.com/", "slug": "abc"})
	_, token, _ := strings.Cut(out["manage_url"].(string), "#")
	own := map[string]any{"token": token}
	_, out = c.do("POST", "/api/manage", own)
	if d := time.Until(time.Unix(int64(out["expires_at"].(float64)), 0)).Hours() / 24; d < 364.9 || d > 365.1 {
		t.Errorf("expires in %v days", d)
	}
	time.Sleep(1100 * time.Millisecond) // the database keeps whole seconds
	if n, _, err := st.Expire(t.Context(), time.Now(), time.Nanosecond); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	for _, path := range []string{"/abc", "/abc+"} {
		code, page := c.do("GET", path, nil)
		if b := page["body"].(string); code != 410 || !strings.Contains(b, `data-page="expired" data-expire="365" data-until="`) || strings.Contains(b, "example.com") {
			t.Errorf("%s: %d %s", path, code, b)
		}
	}
	c.login(pw)
	_, out = c.do("GET", "/api/admin/links", nil)
	if l := out["links"].([]any)[0].(map[string]any); l["deletes_at"] == 0.0 {
		t.Error("the panel does not know:", l)
	}
	if code, _ := c.do("POST", "/api/manage/revive", map[string]any{"token": "x"}); code != 404 {
		t.Errorf("revived without the secret: %d", code)
	}
	if code, out := c.do("POST", "/api/manage/revive", own); code != 200 || out["deletes_at"] != 0.0 {
		t.Error(code, out)
	}
	if code, _ := c.do("GET", "/abc", nil); code != 302 {
		t.Errorf("not brought back: %d", code)
	}
	for _, days := range []int{-1, 1, 29, 3651} {
		if code, out := c.do("POST", "/api/admin/settings", map[string]any{"expire_days": days}); code != 422 || out["field"] != "expire_days" {
			t.Error(days, code, out)
		}
	}
	c.do("POST", "/api/admin/links/permanent", map[string]any{"ids": []int{1}})
	if _, out := c.do("POST", "/api/manage", own); out["expires_at"] != 0.0 {
		t.Error("permanent link expires:", out)
	}
	c.do("POST", "/api/admin/links/temporary", map[string]any{"ids": []int{1}})
	if code, _ := c.do("POST", "/api/admin/settings", map[string]any{"expire_days": 0}); code != 200 {
		t.Error(code)
	}
	if _, out := c.do("POST", "/api/manage", own); out["expires_at"] != 0.0 {
		t.Error("expires although that is turned off:", out)
	}
}
