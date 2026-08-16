package traffic

import (
	"errors"
	"strings"
	"testing"
)

func TestParsePageURL_Valid(t *testing.T) {
	got, err := ParsePageURL("https://example.com/blog/?id=7#top")

	want := PageURL{Host: "example.com", Path: "/blog"}
	if err != nil || got != want {
		t.Errorf("ParsePageURL = %+v, %v; want %+v, nil", got, err, want)
	}
}

func TestParsePageURL_StripsWWWPortUserInfo(t *testing.T) {
	got, err := ParsePageURL("HTTP://user:pw@WWW.Example.com:8443/Docs/")

	want := PageURL{Host: "example.com", Path: "/Docs"}
	if err != nil || got != want {
		t.Errorf("ParsePageURL = %+v, %v; want %+v, nil", got, err, want)
	}
}

func TestParsePageURL_ReadsUTM(t *testing.T) {
	got, err := ParsePageURL("https://example.com/?utm_source=News&utm_medium=email&utm_campaign=nov&x=1")

	want := PageURL{Host: "example.com", Path: "/", UTM: UTM{Source: "News", Medium: "email", Campaign: "nov"}}
	if err != nil || got != want {
		t.Errorf("ParsePageURL = %+v, %v; want %+v, nil", got, err, want)
	}
}

func TestParsePageURL_Limits(t *testing.T) {
	base := "https://example.com/"
	cases := []struct {
		name    string
		length  int
		wantErr error
	}{
		{name: "2048 bytes", length: 2048},
		{name: "2049 bytes", length: 2049, wantErr: ErrInvalidURL},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			input := base + strings.Repeat("a", testCase.length-len(base))

			_, err := ParsePageURL(input)

			if !errors.Is(err, testCase.wantErr) {
				t.Errorf("ParsePageURL(%d bytes) error = %v, want %v", len(input), err, testCase.wantErr)
			}
		})
	}
}

func TestParsePageURL_Invalid(t *testing.T) {
	inputs := []string{
		"",
		"example.com/x",
		"/x",
		"ftp://example.com/",
		"javascript:alert(1)",
		"https://",
		"https:///x",
		"https://exa mple.com/",
		"http://example.com/%zz",
	}
	for _, input := range inputs {
		t.Run(input, func(t *testing.T) {
			got, err := ParsePageURL(input)

			if !errors.Is(err, ErrInvalidURL) || got != (PageURL{}) {
				t.Errorf("ParsePageURL(%q) = %+v, %v; want ErrInvalidURL", input, got, err)
			}
		})
	}
}

func TestErrInvalidURL_Message(t *testing.T) {
	if got := ErrInvalidURL.Error(); got != "invalid url" {
		t.Errorf("message = %q", got)
	}
}

func BenchmarkParsePageURL(b *testing.B) {
	for b.Loop() {
		_, _ = ParsePageURL("https://www.example.com/blog/post/?utm_source=news&utm_medium=email#top")
	}
}
