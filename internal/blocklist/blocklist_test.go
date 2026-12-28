package blocklist

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"linklet/internal/store"
)

func list(domains ...string) string {
	var b strings.Builder
	b.WriteString("# Title: test\n\n")
	for i := range fewest {
		fmt.Fprintf(&b, "filler%d.example\n", i)
	}
	return b.String() + strings.Join(domains, "\n") + "\n"
}

func TestManager(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "t.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { st.Close() }()
	var status atomic.Int32
	var threatBody atomic.Value
	status.Store(200)
	threatBody.Store(list("evil.test", "*.Wild.test # note", "bad.host.test", "com", "both.test"))
	notModified := 0
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := threatBody.Load().(string)
		if r.URL.Path == "/s" {
			body = list("tiny.test", "both.test")
		}
		tag := fmt.Sprintf(`"%x"`, hash(body))
		w.Header().Set("ETag", tag)
		if r.Header.Get("If-None-Match") == tag && status.Load() == 200 {
			notModified++
			w.WriteHeader(304)
			return
		}
		w.WriteHeader(int(status.Load()))
		fmt.Fprint(w, body)
	}))
	defer web.Close()
	sources := []Source{{Name: threats, URL: web.URL + "/t"}, {Name: shorteners, URL: web.URL + "/s"}}
	m, err := New(ctx, st, sources)
	if err != nil {
		t.Fatal(err)
	}
	check := func(want map[string]Verdict) {
		t.Helper()
		for host, v := range want {
			if got := m.Check("https://" + host + "/x?y"); got != v {
				t.Errorf("%s: %d, want %d", host, got, v)
			}
		}
	}
	check(map[string]Verdict{"evil.test": Fine})
	for _, s := range []string{"evil.test", "www.evil.test", "fine.test", "tiny.test", "mine.test"} {
		if err := st.Create(ctx, store.NewLink{Slug: "s" + strings.ReplaceAll(s, ".", ""), URL: "https://" + s + "/"}); err != nil {
			t.Fatal(err)
		}
	}
	reported := func(want string) {
		t.Helper()
		m.checkLinks(ctx)
		l, err := st.Reported(ctx, 50, 3)
		n, err2 := st.CountReported(ctx)
		if err != nil || err2 != nil || n != len(l) {
			t.Fatal(err, err2, n)
		}
		got := ""
		for _, x := range l {
			if !x.Listed || !x.Warning || len(x.Reports) != 0 {
				t.Errorf("%+v", x)
			}
			got += x.Slug + " "
		}
		if strings.TrimSpace(got) != want {
			t.Fatalf("reported %q, want %q", got, want)
		}
	}

	m.updateAll(ctx, false)
	listed := map[string]Verdict{"evil.test": Dangerous, "a.b.evil.test": Dangerous, "notevil.test": Fine, "wild.test": Dangerous,
		"host.test": Fine, "bad.host.test": Dangerous, "example.com": Fine, "tiny.test": Shortener, "both.test": Dangerous, "192.0.2.1": Fine}
	check(listed)
	reported("swwweviltest seviltest")
	if to, _ := st.Destination(ctx, "seviltest", 3); !to.Warn {
		t.Error("no warning")
	}

	// Own rules win, the most specific one first.
	m.SetRule(ctx, "evil.test", false)
	m.SetRule(ctx, "www.evil.test", true)
	m.SetRule(ctx, "mine.test", true)
	m.SetRule(ctx, "192.0.2.1", true)
	check(map[string]Verdict{"evil.test": Fine, "x.evil.test": Fine, "a.www.evil.test": Blocked, "mine.test": Blocked, "192.0.2.1": Blocked, "192.0.2.2": Fine})
	reported("sminetest swwweviltest")
	m.DeleteRule(ctx, "evil.test")
	m.DeleteRule(ctx, "www.evil.test")
	m.DeleteRule(ctx, "mine.test")
	reported("swwweviltest seviltest")

	// Dismissed links stay quiet until the site is listed anew.
	st.Dismiss(ctx, []int64{1, 2})
	reported("")
	if to, _ := st.Destination(ctx, "seviltest", 3); to.Warn {
		t.Error("warning after dismissing")
	}

	// A bad download keeps the old copy, also over a restart.
	m.updateAll(ctx, true)
	if notModified != 2 {
		t.Errorf("%d lists not modified", notModified)
	}
	for _, broken := range []struct {
		code int
		body string
	}{{500, "oops"}, {200, "<html>Sign in to continue</html>"}, {200, ""}} {
		status.Store(int32(broken.code))
		threatBody.Store(broken.body)
		m.updateAll(ctx, true)
		if l, _ := st.List(ctx, threats); l.Error == "" || l.Domains != fewest+4 {
			t.Errorf("after %v: %+v", broken, l)
		}
		check(map[string]Verdict{"evil.test": Dangerous})
	}
	st.Close()
	if st, err = store.Open(path); err != nil {
		t.Fatal(err)
	}
	if m, err = New(ctx, st, sources); err != nil {
		t.Fatal(err)
	}
	listed["192.0.2.1"] = Blocked
	check(listed)

	status.Store(200)
	threatBody.Store(list("other.test"))
	m.updateAll(ctx, true)
	check(map[string]Verdict{"evil.test": Fine, "other.test": Dangerous})
	if l, _ := st.List(ctx, threats); l.Error != "" {
		t.Error(l.Error)
	}
	reported("")
	threatBody.Store(list("evil.test"))
	m.updateAll(ctx, true)
	reported("swwweviltest seviltest")

	st.Disable(ctx, []int64{1})
	reported("swwweviltest")
	st.Enable(ctx, []int64{1})
	reported("swwweviltest seviltest")
	m.Enable(ctx, threats, false)
	check(map[string]Verdict{"evil.test": Fine, "tiny.test": Shortener})
	reported("")
}

func TestStop(t *testing.T) {
	st, _ := store.Open(filepath.Join(t.TempDir(), "t.db"))
	defer st.Close()
	started := make(chan struct{})
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	defer web.Close()
	m, _ := New(t.Context(), st, []Source{{Name: threats, URL: web.URL}})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { m.Run(ctx); close(done) }()
	<-started
	cancel()
	<-done
	if l, _ := st.List(t.Context(), threats); l.TriedAt != 0 {
		t.Error("stopping counted as a failed try")
	}
}
