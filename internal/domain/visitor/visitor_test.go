package visitor

import (
	"errors"
	"net/netip"
	"strings"
	"testing"
	"time"
)

const (
	siteOne         = "0190a5c8-0000-7000-8000-000000000001"
	siteTwo         = "0190a5c8-0000-7000-8000-000000000002"
	linuxAgent      = "Mozilla/5.0 (X11; Linux x86_64)"
	ipv4Vector      = Hash("149cea16a2a04507cb1e33078d92f926")
	ipv6Vector      = Hash("988908ac916ea2fecb42aa0c46da7415")
	otherSaltVector = Hash("5459a30800724017792792f9dd3502d7")
)

func filledSalt(value byte) Salt {
	var salt Salt
	for index := range salt {
		salt[index] = value
	}
	return salt
}

func identity(siteID, address string) Identity {
	return Identity{SiteID: siteID, IP: netip.MustParseAddr(address), UserAgent: linuxAgent}
}

func TestIdentity_Hash_KnownVectors(t *testing.T) {
	cases := []struct {
		name     string
		identity Identity
		salt     Salt
		want     Hash
	}{
		{name: "IPv4", identity: identity(siteOne, "203.0.113.7"), salt: filledSalt(0x01), want: ipv4Vector},
		{name: "IPv6", identity: identity(siteOne, "2001:db8::1"), salt: filledSalt(0x01), want: ipv6Vector},
		{name: "other salt", identity: identity(siteOne, "203.0.113.7"), salt: filledSalt(0x02), want: otherSaltVector},
		{name: "IPv4-mapped IPv6", identity: identity(siteOne, "::ffff:203.0.113.7"), salt: filledSalt(0x01), want: ipv4Vector},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := testCase.identity.Hash(testCase.salt); got != testCase.want {
				t.Errorf("Hash = %s, want %s", got, testCase.want)
			}
		})
	}
}

func TestIdentity_Hash_OtherSite_OtherHash(t *testing.T) {
	got := identity(siteTwo, "203.0.113.7").Hash(filledSalt(0x01))

	if got == ipv4Vector || len(got) != 32 {
		t.Errorf("Hash = %s, want a 32-char hash different from %s", got, ipv4Vector)
	}
}

func TestNewDay_UsesUTCDate(t *testing.T) {
	cases := map[string]string{
		"2026-11-03T23:30:00-03:00": "2026-11-04",
		"2026-11-03T00:00:00Z":      "2026-11-03",
		"2026-11-03T23:59:59.999Z":  "2026-11-03",
	}
	for input, want := range cases {
		t.Run(input, func(t *testing.T) {
			if got := NewDay(mustTime(t, input)).String(); got != want {
				t.Errorf("NewDay = %s, want %s", got, want)
			}
		})
	}
}

func TestDay_Previous(t *testing.T) {
	cases := map[string]string{
		"2026-03-01T12:00:00Z": "2026-02-28",
		"2026-01-01T00:00:00Z": "2025-12-31",
	}
	for input, want := range cases {
		t.Run(input, func(t *testing.T) {
			if got := NewDay(mustTime(t, input)).Previous().String(); got != want {
				t.Errorf("Previous = %s, want %s", got, want)
			}
		})
	}
}

func TestDay_Time_IsMidnightUTC(t *testing.T) {
	got := NewDay(mustTime(t, "2026-11-03T15:04:05Z")).Time()

	want := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) || got.Location() != time.UTC {
		t.Errorf("Time = %s, want %s", got, want)
	}
}

func TestParseHash_Cases(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		wantErr error
	}{
		{name: "known vector", input: string(ipv4Vector)},
		{name: "empty", input: "", wantErr: ErrInvalidHash},
		{name: "31 chars", input: strings.Repeat("a", 31), wantErr: ErrInvalidHash},
		{name: "33 chars", input: strings.Repeat("a", 33), wantErr: ErrInvalidHash},
		{name: "uppercase", input: strings.Repeat("a", 31) + "A", wantErr: ErrInvalidHash},
		{name: "not hex", input: strings.Repeat("a", 31) + "g", wantErr: ErrInvalidHash},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := ParseHash(testCase.input)

			if !errors.Is(err, testCase.wantErr) {
				t.Fatalf("ParseHash error = %v, want %v", err, testCase.wantErr)
			}
			if testCase.wantErr == nil && got != Hash(testCase.input) {
				t.Errorf("ParseHash = %s, want %s", got, testCase.input)
			}
		})
	}
}

func TestIdentity_Day_IsUTCDay(t *testing.T) {
	id := Identity{At: mustTime(t, "2026-11-03T22:30:00-03:00")}

	if got := id.Day().String(); got != "2026-11-04" {
		t.Errorf("Day = %s, want 2026-11-04", got)
	}
}

func TestErrInvalidHash_Message(t *testing.T) {
	if got := ErrInvalidHash.Error(); got != "invalid visitor hash" {
		t.Errorf("message = %q", got)
	}
}

func BenchmarkIdentity_Hash(b *testing.B) {
	id := identity(siteOne, "203.0.113.7")
	salt := filledSalt(0x01)
	for b.Loop() {
		id.Hash(salt)
	}
}

func mustTime(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		t.Fatalf("parsing %s: %v", value, err)
	}
	return parsed
}
