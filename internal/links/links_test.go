package links

import (
	"strings"
	"testing"
)

func TestCleanURL(t *testing.T) {
	ok := map[string]string{
		"https://example.com/a?b=c&d=%20#e": "https://example.com/a?b=c&d=%20#e",
		"  http://example.com ":             "http://example.com",
		"example.com/page":                  "https://example.com/page",
		"example.com:8080/x":                "https://example.com:8080/x",
		"//example.com/x":                   "https://example.com/x",
		"HTTPS://EXAMPLE.com/Path":          "https://example.com/Path",
		"https://example.com/a b?q=c d":     "https://example.com/a%20b?q=c%20d",
		"https://example.com/a%2Fb":         "https://example.com/a%2Fb",
		"https://exämple.com/":              "https://xn--exmple-cua.com/",
		"http://192.0.2.1:81/":              "http://192.0.2.1:81/",
		"http://[2001:db8::1]:81/":          "http://[2001:db8::1]:81/",
		"example.com/?u=http://other.org":   "https://example.com/?u=http://other.org",
	}
	for in, want := range ok {
		if got, err := CleanURL(in, "short.test"); err != nil || got != want {
			t.Errorf("CleanURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	bad := []string{"", "   ", "hello", "javascript:alert(1)", "javascript://example.com/%0aalert(1)",
		"data:text/html,x", "ftp://example.com", "mailto:a@example.com", "file:///etc/passwd",
		"https://", "https://:80/", "https://localhost/", "https://bank.com@evil.com/",
		"https://evil.com\\@bank.com/", "https://example.com/\r\nSet-Cookie:x",
		"https://short.test/abc", "https://SHORT.test.:443/abc", "short.test/abc",
		"https://example.com/" + strings.Repeat("a", MaxURL)}
	for _, in := range bad {
		if got, err := CleanURL(in, "short.test"); err == nil {
			t.Errorf("CleanURL(%.60q) accepted as %.60q", in, got)
		}
	}
}

func TestCheckSlug(t *testing.T) {
	for _, s := range []string{"abc", "My-Link_2", "123", strings.Repeat("a", 64)} {
		if err := CheckSlug(s); err != nil {
			t.Errorf("%q refused: %v", s, err)
		}
	}
	for _, s := range []string{"", "ab", "admin", "ADMIN", "api", "-abc", "a b c", "a/b", "abc+", "a.txt", "olá", strings.Repeat("a", 65)} {
		if CheckSlug(s) == nil {
			t.Errorf("%q accepted", s)
		}
	}
}

func TestRandomSlug(t *testing.T) {
	for range 2000 {
		s := RandomSlug()
		if len(s) != randomSize || strings.ContainsAny(s, "0o1li") || s != strings.ToLower(s) {
			t.Fatalf("bad slug %q", s)
		}
	}
}
