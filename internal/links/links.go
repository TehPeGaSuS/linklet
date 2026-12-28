// Package links holds the rules for destinations and slugs.
package links

import (
	"crypto/rand"
	"math/big"
	"net/netip"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/idna"
)

const (
	MaxURL     = 8192
	MinSlug    = 3
	MaxSlug    = 64
	randomSize = 6
	// No 0/o, 1/l/i, and no capitals, so a link can be read aloud or typed.
	alphabet = "23456789abcdefghjkmnpqrstuvwxyz"
)

// Error is a problem the visitor can fix. Field is "url" or "slug".
type Error struct{ Field, Message string }

func (e *Error) Error() string { return e.Message }

func badURL(m string) error  { return &Error{"url", m} }
func badSlug(m string) error { return &Error{"slug", m} }

var (
	slugRE   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)
	schemeRE = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)
	// host:port without a scheme, such as example.com:8080/page
	hostPortRE = regexp.MustCompile(`^[^/?#:]+:[0-9]+([/?#]|$)`)
)

var reserved = map[string]bool{}

func init() {
	for _, s := range strings.Fields(`about account admin api app assets auth blog
		contact docs expired health help home index invite legal links login logout
		manage metrics new privacy qr register report reset search settings signin
		signup static stats status terms user users www`) {
		reserved[s] = true
	}
}

// CleanURL checks a destination and returns it in the form to be stored.
// ownHosts are the names this site answers to, which cannot be shortened.
func CleanURL(raw string, ownHosts ...string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", badURL("Paste a link first.")
	}
	if len(raw) > MaxURL {
		return "", badURL("That link is too long. The limit is 8192 characters.")
	}
	for _, r := range raw {
		// Browsers read a backslash as a slash, Go does not.
		if r < 0x20 || r == 0x7f || r == '\\' {
			return "", badURL("That link contains characters that are not allowed. Copy it again from the address bar.")
		}
	}
	raw = strings.ReplaceAll(raw, " ", "%20")
	if !schemeRE.MatchString(raw) || hostPortRE.MatchString(raw) {
		raw = "https://" + strings.TrimPrefix(raw, "//")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", badURL("That doesn't look like a web address. Check it and try again.")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", badURL("Only http and https links can be shortened.")
	}
	if u.User != nil {
		return "", badURL("Links with a username or password in them can't be shortened.")
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if addr, err := netip.ParseAddr(host); err != nil {
		if host, err = idna.Lookup.ToASCII(host); err != nil || !strings.Contains(host, ".") {
			return "", badURL("That doesn't look like a web address. Check it and try again.")
		}
	} else if addr.Is6() {
		if addr.Zone() != "" {
			return "", badURL("That doesn't look like a web address. Check it and try again.")
		}
		host = "[" + host + "]"
	}
	for _, own := range ownHosts {
		if own != "" && strings.EqualFold(strings.Trim(host, "[]"), strings.Trim(own, "[]")) {
			return "", badURL("That link is already on this site.")
		}
	}
	if port := u.Port(); port != "" {
		host += ":" + port
	}
	u.Host = host
	return u.String(), nil
}

// CheckSlug checks a slug chosen by a visitor.
func CheckSlug(s string) error {
	switch {
	case len(s) < MinSlug || len(s) > MaxSlug:
		return badSlug("Use between 3 and 64 characters.")
	case !slugRE.MatchString(s):
		return badSlug("Use letters, numbers, - and _, starting with a letter or number.")
	case reserved[strings.ToLower(s)]:
		return ErrReserved
	}
	return nil
}

// ErrTaken is returned when a chosen slug already exists.
var ErrTaken = badSlug("That ending is taken. Pick another one.")

// ErrReserved is returned for a slug visitors cannot have.
var ErrReserved = badSlug("That ending is reserved. Pick another one.")

// RandomSlug returns a new random slug.
func RandomSlug() string {
	b := make([]byte, randomSize)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			panic(err)
		}
		b[i] = alphabet[n.Int64()]
	}
	return string(b)
}
