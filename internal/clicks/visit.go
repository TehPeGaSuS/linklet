// Package clicks counts visits, as daily totals that say nothing about
// single visitors.
package clicks

import (
	"net/http"
	"net/url"
	"strings"
)

// Visit is what is counted of a request.
type Visit struct {
	Bot      bool
	Referrer string // host name, empty if there was none
	Browser  string
	System   string
}

// Read looks at a request. ok is false if it should not be counted at all.
// ownHosts don't count as referrers.
func Read(r *http.Request, ownHosts ...string) (v Visit, ok bool) {
	// The browser loads the page in case somebody clicks.
	if strings.Contains(r.Header.Get("Sec-Purpose")+r.Header.Get("Purpose"), "prefetch") {
		return v, false
	}
	ua := r.UserAgent()
	if r.Method != http.MethodGet || isBot(ua) {
		return Visit{Bot: true}, true
	}
	v.Browser, v.System = pick(ua, browsers), pick(ua, systems)
	v.Referrer = referrer(r.Referer())
	for _, own := range ownHosts {
		if v.Referrer == cleanHost(own) {
			v.Referrer = ""
		}
	}
	return v, true
}

var botWords = []string{"bot", "crawl", "spider", "slurp", "preview", "http", "fetch", "curl", "wget", "python",
	"facebookexternalhit", "facebookcatalog", "whatsapp", "telegram", "slack-", "discord", "embed", "headless", "monitor", "uptime", "scan",
	"limnoria", "eggdrop", "irc", "lighthouse", "validator", "archive"}

func isBot(ua string) bool {
	low := strings.ToLower(ua)
	// Every real browser starts like this.
	if !strings.HasPrefix(low, "mozilla/") && !strings.HasPrefix(low, "opera/") {
		return true
	}
	low = strings.ReplaceAll(low, "cubot", "") // a brand of phones
	for _, w := range botWords {
		if strings.Contains(low, w) {
			return true
		}
	}
	return strings.Contains(low, "compatible;") && !strings.Contains(low, "msie")
}

// The first match counts. Most browsers also claim to be Chrome or Safari, so
// those come last. Brave can't be told apart from Chrome.
var browsers = [][2]string{
	{"Instagram", "Instagram app"}, {"FBAN/", "Facebook app"}, {"FBAV/", "Facebook app"},
	{"Edg/", "Edge"}, {"EdgA/", "Edge"}, {"EdgiOS/", "Edge"}, {"Edge/", "Edge"},
	{"OPR/", "Opera"}, {"OPT/", "Opera"}, {"Opera", "Opera"}, {"Vivaldi/", "Vivaldi"},
	{"SamsungBrowser/", "Samsung Internet"}, {"YaBrowser/", "Yandex"}, {"DuckDuckGo/", "DuckDuckGo"}, {"Ddg/", "DuckDuckGo"},
	{"FxiOS/", "Firefox"}, {"Firefox/", "Firefox"}, {"CriOS/", "Chrome"}, {"Chrome/", "Chrome"}, {"Chromium/", "Chrome"},
	{"MSIE ", "Internet Explorer"}, {"Trident/", "Internet Explorer"}, {"Safari/", "Safari"},
}

var systems = [][2]string{
	{"iPhone", "iPhone"}, {"iPad", "iPad"}, {"iPod", "iPhone"}, {"Android", "Android"}, {"Windows", "Windows"},
	{"CrOS", "ChromeOS"}, {"Mac OS X", "macOS"}, {"Macintosh", "macOS"}, {"Linux", "Linux"}, {"BSD", "BSD"},
}

func pick(ua string, from [][2]string) string {
	for _, x := range from {
		if strings.Contains(ua, x[0]) {
			return x[1]
		}
	}
	return "Other"
}

func referrer(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "android-app" {
		return ""
	}
	return cleanHost(u.Hostname())
}

func cleanHost(h string) string {
	h = strings.TrimPrefix(strings.TrimSuffix(strings.ToLower(h), "."), "www.")
	if len(h) > 100 {
		return ""
	}
	for _, r := range h {
		if r <= ' ' || r > '~' {
			return ""
		}
	}
	return h
}
