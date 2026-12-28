package clicks

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"linklet/internal/store"
)

func TestRead(t *testing.T) {
	const (
		win = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36"
		and = "Mozilla/5.0 (Linux; Android 15; Pixel 9) AppleWebKit/537.36 (KHTML, like Gecko) "
		ios = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) "
	)
	for ua, want := range map[string]string{
		win:                "Chrome Windows",
		win + " Edg/140.0": "Edge Windows",
		win + " OPR/120.0": "Opera Windows",
		"Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0":                                                "Firefox Linux",
		and + "SamsungBrowser/28.0 Chrome/130.0.0.0 Mobile Safari/537.36":                                                       "Samsung Internet Android",
		"Mozilla/5.0 (Linux; Android 12; CUBOT KINGKONG) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36":     "Chrome Android",
		ios + "Version/18.0 Mobile/15E148 Safari/604.1":                                                                         "Safari iPhone",
		ios + "FxiOS/140.0 Mobile/15E148 Safari/605.1.15":                                                                       "Firefox iPhone",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15": "Safari macOS",
		"": "bot", "curl/8.9": "bot", "Go-http-client/1.1": "bot", "Python-urllib/3.12": "bot",
		"Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)":                      "bot",
		"Mozilla/5.0 (Compatible; Supybot/Limnoria 2026.1.1)":                                           "bot",
		"Mozilla/5.0 (compatible; The Lounge IRC Client; +https://thelounge.chat)":                      "bot",
		"TelegramBot (like TwitterBot)":                                                                 "bot",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10.10; rv:38.0) Gecko/20100101 Firefox/38.0 Discordbot": "bot",
	} {
		r := httptest.NewRequest("GET", "/x", nil)
		r.Header.Set("User-Agent", ua)
		v, ok := Read(r)
		got := v.Browser + " " + v.System
		if v.Bot {
			got = "bot"
		}
		if got != want || !ok {
			t.Errorf("%q: %s, want %s", ua, got, want)
		}
	}
	for ref, want := range map[string]string{
		"https://www.Reddit.com/r/secret?token=1": "reddit.com", "android-app://com.slack/": "com.slack", "": "", "nonsense": "",
		"https://short.test/abc+": "", "javascript:alert(1)": "", "https://a%20b/": "",
	} {
		r := httptest.NewRequest("GET", "/x", nil)
		r.Header.Set("User-Agent", win)
		r.Header.Set("Referer", ref)
		if v, _ := Read(r, "short.test"); v.Referrer != want {
			t.Errorf("%q: %q", ref, v.Referrer)
		}
	}
	r := httptest.NewRequest("GET", "/x", nil)
	r.Header.Set("Sec-Purpose", "prefetch;prerender")
	if _, ok := Read(r); ok {
		t.Error("prefetching counted")
	}
	if v, _ := Read(httptest.NewRequest(http.MethodHead, "/x", nil)); !v.Bot {
		t.Error("HEAD is not a click")
	}
}

func TestCounter(t *testing.T) {
	ctx := t.Context()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	st.Create(ctx, store.NewLink{Slug: "one", URL: "https://example.com"})
	st.Create(ctx, store.NewLink{Slug: "two", URL: "https://example.com"})
	c := New(st)
	now := time.Date(2026, 12, 27, 23, 59, 0, 0, time.Local)
	c.now = func() time.Time { return now }
	c.Add(1, Visit{Browser: "Firefox", System: "Linux"})
	now = now.Add(2 * time.Minute)
	var wg sync.WaitGroup
	for i := range 200 {
		wg.Go(func() {
			c.Add(1, Visit{Browser: "Chrome", System: "Android", Referrer: fmt.Sprintf("site%d.example", i)})
			if i%20 == 0 {
				c.Flush(ctx)
			}
		})
	}
	wg.Wait()
	c.Add(1, Visit{Bot: true})
	c.Add(99, Visit{Browser: "Chrome"}) // no such link
	if err := c.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	s, err := st.Stats(ctx, 1, "2026-12-28")
	if err != nil || s.Total != 201 || s.TotalBots != 1 || fmt.Sprint(s.Clicks, s.Bots, s.Top[store.Browsers]) != "map[2026-12-28:200] map[2026-12-28:1] [{Chrome 200}]" {
		t.Fatalf("%+v %v", s, err)
	}
	if top := s.Top[store.Referrers]; len(top) != 8 || top[0] != (store.Count{Name: store.OtherReferrers, Count: 150}) {
		t.Errorf("made-up referrers fill the database: %v", top)
	}
	if s, _ := st.Stats(ctx, 2, "2026-12-01"); s.Total != 0 {
		t.Errorf("wrong link: %+v", s)
	}
	st.Delete(ctx, []int64{1})
	c.Add(1, Visit{Browser: "Chrome"})
	c.Flush(ctx)
	if s, _ := st.Stats(ctx, 1, ""); s.Total != 0 {
		t.Errorf("clicks of a deleted link: %+v", s)
	}
}
