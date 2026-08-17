package event

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func FuzzNewHit(f *testing.F) {
	f.Add("example.com", "", "https://example.com/", "", 1024.0)
	f.Add("example.com", "signup", "https://example.com/a?b=c", "https://t.co/", 0.0)
	f.Add("x", "y", "z", "w", -1.0)
	f.Fuzz(func(t *testing.T, domain, name, url, referrer string, width float64) {
		hit, err := NewHit(RawHit{Domain: domain, Name: name, URL: url, Referrer: referrer, Width: width})
		if err != nil {
			return
		}
		path := string(hit.Page.Path)
		if !strings.HasPrefix(path, "/") || len(path) > 512 {
			t.Errorf("path %q must start with / and have at most 512 bytes", path)
		}
		if runes := utf8.RuneCountInString(string(hit.Name)); runes < 1 || runes > 64 {
			t.Errorf("name %q must have 1 to 64 runes", hit.Name)
		}
		if !hit.Domain.Covers(hit.Page.Host) {
			t.Errorf("domain %q does not cover host %q", hit.Domain, hit.Page.Host)
		}
		if hit.Domain.Covers(string(hit.Referrer)) {
			t.Errorf("referrer %q is internal to %q", hit.Referrer, hit.Domain)
		}
	})
}
