// Package blocklist decides which sites may not be linked to.
package blocklist

import (
	"bufio"
	"io"
	"slices"
	"strings"
)

// set is a large set of domains, kept as sorted hashes: 8 bytes for each,
// instead of about 100 in a map of strings.
type set []uint64

// hash is FNV-1a.
func hash(s string) uint64 {
	h := uint64(14695981039346656037)
	for i := 0; i < len(s); i++ {
		h = (h ^ uint64(s[i])) * 1099511628211
	}
	return h
}

func (s set) has(domain string) bool {
	_, found := slices.BinarySearch(s, hash(domain))
	return found
}

// parse reads a list with one domain per line.
func parse(r io.Reader) (set, error) {
	var s set
	lines := bufio.NewScanner(r)
	for lines.Scan() {
		d, _, _ := strings.Cut(lines.Text(), "#")
		d = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(d), "*."))
		if !strings.Contains(d, ".") || strings.ContainsAny(d, " \t<>/:") {
			continue
		}
		s = append(s, hash(d))
	}
	if err := lines.Err(); err != nil {
		return nil, err
	}
	slices.Sort(s)
	return slices.Clip(slices.Compact(s)), nil
}

// parents calls f for the domain and each domain above it, from the most
// specific up, but not for the top level, until f returns true.
func parents(domain string, f func(string) bool) bool {
	for strings.Contains(domain, ".") {
		if f(domain) {
			return true
		}
		_, domain, _ = strings.Cut(domain, ".")
	}
	return false
}
