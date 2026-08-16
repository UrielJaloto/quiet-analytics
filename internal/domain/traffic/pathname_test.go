package traffic

import (
	"strings"
	"testing"
)

func TestNormalizePath_Cases(t *testing.T) {
	cases := map[string]Pathname{
		"":           "/",
		"/":          "/",
		"//":         "/",
		"/blog/":     "/blog",
		"/blog":      "/blog",
		"/caf%C3%A9": "/café",
		"/%FF":       "/%FF",
		"/a%2Fb":     "/a/b",
		"/a%20b/":    "/a b",
		"/%zz":       "/%zz",
	}
	for input, want := range cases {
		t.Run(input, func(t *testing.T) {
			if got := NormalizePath(input); got != want {
				t.Errorf("NormalizePath(%q) = %q, want %q", input, got, want)
			}
		})
	}
}

func TestNormalizePath_Truncation(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  Pathname
	}{
		{name: "512 bytes", input: "/" + strings.Repeat("a", 511), want: Pathname("/" + strings.Repeat("a", 511))},
		{name: "513 bytes", input: "/" + strings.Repeat("a", 512), want: Pathname("/" + strings.Repeat("a", 511))},
		{name: "rune across the limit", input: "/" + strings.Repeat("a", 510) + "é", want: Pathname("/" + strings.Repeat("a", 510))},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := NormalizePath(testCase.input); got != testCase.want {
				t.Errorf("NormalizePath = %d bytes, want %d bytes", len(got), len(testCase.want))
			}
		})
	}
}
