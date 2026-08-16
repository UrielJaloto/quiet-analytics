package traffic

import (
	"strings"
	"testing"
)

func TestParseReferrer_Cases(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  Referrer
	}{
		{name: "empty", input: "", want: ""},
		{name: "search engine", input: "https://www.Google.com/search?q=x", want: "google.com"},
		{name: "with port", input: "http://news.ycombinator.com:80/item", want: "news.ycombinator.com"},
		{name: "app scheme", input: "android-app://com.slack/", want: ""},
		{name: "not a url", input: "not a url", want: ""},
		{name: "no host", input: "https://", want: ""},
		{name: "unparsable", input: "http://example.com/%zz", want: ""},
		{name: "too long", input: "https://t.co/" + strings.Repeat("a", 2048), want: ""},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := ParseReferrer(testCase.input); got != testCase.want {
				t.Errorf("ParseReferrer = %q, want %q", got, testCase.want)
			}
		})
	}
}

func TestReferrer_Empty(t *testing.T) {
	if !Referrer("").Empty() || Referrer("google.com").Empty() {
		t.Errorf("Empty: \"\" %v, google.com %v; want true, false", Referrer("").Empty(), Referrer("google.com").Empty())
	}
}
