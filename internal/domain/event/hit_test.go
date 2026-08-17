package event

import (
	"errors"
	"testing"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/traffic"
)

func validRawHit() RawHit {
	return RawHit{
		Domain:   "www.Example.com",
		Name:     "",
		URL:      "https://blog.example.com/a/?utm_source=x#f",
		Referrer: "https://www.google.com/",
		Width:    1280,
	}
}

func TestNewHit_Valid_BuildsHit(t *testing.T) {
	got, err := NewHit(validRawHit())

	want := Hit{
		Domain:   "example.com",
		Name:     Pageview,
		Page:     traffic.PageURL{Host: "blog.example.com", Path: "/a", UTM: traffic.UTM{Source: "x"}},
		Referrer: "google.com",
		Device:   traffic.Laptop,
	}
	if err != nil || got != want {
		t.Errorf("NewHit = %+v, %v; want %+v, nil", got, err, want)
	}
}

func TestNewHit_InternalReferrer_Emptied(t *testing.T) {
	for _, referrer := range []string{"https://www.example.com/pricing", "https://docs.example.com/"} {
		t.Run(referrer, func(t *testing.T) {
			raw := RawHit{Domain: "example.com", URL: "https://example.com/", Referrer: referrer}

			got, err := NewHit(raw)

			if err != nil || got.Referrer != "" {
				t.Errorf("NewHit referrer = %q, %v; want empty, nil", got.Referrer, err)
			}
		})
	}
}

func TestNewHit_Errors(t *testing.T) {
	cases := []struct {
		name      string
		raw       RawHit
		wantCause error
	}{
		{name: "bad domain", raw: RawHit{Domain: "localhost", URL: "https://example.com/"}, wantCause: site.ErrInvalidDomain},
		{name: "bad name", raw: RawHit{Domain: "example.com", Name: "a/b", URL: "https://example.com/"}, wantCause: ErrInvalidEventName},
		{name: "bad url", raw: RawHit{Domain: "example.com", URL: "ftp://example.com/"}, wantCause: traffic.ErrInvalidURL},
		{name: "other host", raw: RawHit{Domain: "example.com", URL: "https://other.com/"}, wantCause: ErrHostMismatch},
		{name: "suffix host", raw: RawHit{Domain: "example.com", URL: "https://badexample.com/"}, wantCause: ErrHostMismatch},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := NewHit(testCase.raw)

			if !errors.Is(err, ErrInvalidHit) || !errors.Is(err, testCase.wantCause) || got != (Hit{}) {
				t.Errorf("NewHit = %+v, %v; want zero hit, ErrInvalidHit wrapping %v", got, err, testCase.wantCause)
			}
		})
	}
}

func TestNewHit_BadReferrerAndWidth_AreNeutral(t *testing.T) {
	raw := RawHit{Domain: "example.com", URL: "https://example.com/", Referrer: "notaurl", Width: -5}

	got, err := NewHit(raw)

	if err != nil || got.Referrer != "" || got.Device != traffic.DeviceUnknown {
		t.Errorf("NewHit = %+v, %v; want empty referrer, Unknown device, nil", got, err)
	}
}

func BenchmarkNewHit(b *testing.B) {
	raw := validRawHit()
	for b.Loop() {
		_, _ = NewHit(raw)
	}
}
