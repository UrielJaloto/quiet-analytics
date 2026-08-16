package site

import (
	"errors"
	"strings"
	"testing"
)

func TestParseDomain_Valid(t *testing.T) {
	cases := map[string]Domain{
		"example.com":           "example.com",
		"  WWW.Example.COM ":    "example.com",
		"a.b.c.example.co.uk":   "a.b.c.example.co.uk",
		"xn--bcher-kva.example": "xn--bcher-kva.example",
		"1-2.io":                "1-2.io",
	}
	for input, want := range cases {
		t.Run(input, func(t *testing.T) {
			got, err := ParseDomain(input)

			if err != nil || got != want {
				t.Errorf("ParseDomain(%q) = %q, %v; want %q, nil", input, got, err, want)
			}
		})
	}
}

func TestParseDomain_Limits(t *testing.T) {
	label63 := strings.Repeat("a", 63)
	total253 := strings.Join([]string{label63, label63, label63, strings.Repeat("b", 61)}, ".")
	cases := []struct {
		name    string
		input   string
		wantErr error
	}{
		{name: "label of 63 bytes", input: label63 + ".com"},
		{name: "label of 64 bytes", input: label63 + "a.com", wantErr: ErrInvalidDomain},
		{name: "253 bytes", input: total253},
		{name: "254 bytes", input: total253 + "b", wantErr: ErrInvalidDomain},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := ParseDomain(testCase.input)

			if !errors.Is(err, testCase.wantErr) {
				t.Fatalf("ParseDomain(%d bytes) error = %v, want %v", len(testCase.input), err, testCase.wantErr)
			}
			if testCase.wantErr == nil && string(got) != testCase.input {
				t.Errorf("ParseDomain = %q, want %q", got, testCase.input)
			}
		})
	}
}

func TestParseDomain_Invalid(t *testing.T) {
	inputs := []string{
		"", "  ", "localhost", "-a.com", "a-.com", "a..com", ".a.com", "a.com.",
		"exa mple.com", "exämple.com", "example.com/path", "www.",
	}
	for _, input := range inputs {
		t.Run(input, func(t *testing.T) {
			got, err := ParseDomain(input)

			if !errors.Is(err, ErrInvalidDomain) || got != "" {
				t.Errorf("ParseDomain(%q) = %q, %v; want ErrInvalidDomain", input, got, err)
			}
		})
	}
}

func TestParseDomain_OnlyOneWWWRemoved(t *testing.T) {
	got, err := ParseDomain("www.www.example.com")

	if err != nil || got != "www.example.com" {
		t.Errorf("ParseDomain = %q, %v; want www.example.com, nil", got, err)
	}
}

func TestDomain_Covers(t *testing.T) {
	domain := Domain("example.com")
	cases := map[string]bool{
		"example.com":         true,
		"WWW.example.com":     true,
		"blog.example.com":    true,
		"a.b.example.com":     true,
		"badexample.com":      false,
		"example.com.evil.io": false,
		"":                    false,
	}
	for host, want := range cases {
		t.Run(host, func(t *testing.T) {
			if got := domain.Covers(host); got != want {
				t.Errorf("Covers(%q) = %v, want %v", host, got, want)
			}
		})
	}
}

func TestErrInvalidDomain_Message(t *testing.T) {
	if got := ErrInvalidDomain.Error(); got != "invalid domain" {
		t.Errorf("message = %q", got)
	}
}

func BenchmarkParseDomain(b *testing.B) {
	for b.Loop() {
		_, _ = ParseDomain("  WWW.Blog.Example.COM ")
	}
}

func BenchmarkDomain_Covers(b *testing.B) {
	domain := Domain("example.com")
	for b.Loop() {
		domain.Covers("www.blog.example.com")
	}
}
