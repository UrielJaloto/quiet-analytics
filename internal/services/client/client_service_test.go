package client

import (
	"errors"
	"net/netip"
	"testing"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/traffic"
)

const firefoxAgent = "Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0"

var brazilianIP = netip.MustParseAddr("200.160.2.3")

func TestDescribe_Browser_ReturnsClient(t *testing.T) {
	geo := &geoStub{country: "BR"}
	parser := &parserStub{userAgent: UserAgent{Browser: "Firefox", OS: "Linux"}}

	got, err := NewClientService(geo, parser).Describe(traffic.ClientHints{IP: brazilianIP, UserAgent: firefoxAgent})

	want := traffic.Client{Country: "BR", Browser: "Firefox", OS: "Linux"}
	if err != nil || got != want {
		t.Errorf("Describe = %+v, %v; want %+v, nil", got, err, want)
	}
	if parser.got != firefoxAgent || geo.got != brazilianIP {
		t.Errorf("parser got %q, geo got %s", parser.got, geo.got)
	}
}

func TestDescribe_UnknownCountry_ReturnsZZ(t *testing.T) {
	geo := &geoStub{country: "ZZ"}
	parser := &parserStub{userAgent: UserAgent{Browser: "Chrome", OS: "Windows"}}

	got, err := NewClientService(geo, parser).Describe(traffic.ClientHints{IP: brazilianIP, UserAgent: "Mozilla/5.0"})

	want := traffic.Client{Country: "ZZ", Browser: "Chrome", OS: "Windows"}
	if err != nil || got != want {
		t.Errorf("Describe = %+v, %v; want %+v, nil", got, err, want)
	}
}

func TestDescribe_BotSignals_ReturnErrBotWithoutParsing(t *testing.T) {
	cases := map[string]traffic.ClientHints{
		"prefetch":         {IP: brazilianIP, UserAgent: firefoxAgent, IsPrefetch: true},
		"empty agent":      {IP: brazilianIP, UserAgent: ""},
		"whitespace agent": {IP: brazilianIP, UserAgent: "   "},
	}
	for name, hints := range cases {
		t.Run(name, func(t *testing.T) {
			geo := &geoStub{country: "BR"}
			parser := &parserStub{}

			got, err := NewClientService(geo, parser).Describe(hints)

			if !errors.Is(err, traffic.ErrBot) || got != (traffic.Client{}) {
				t.Errorf("Describe = %+v, %v; want zero client, ErrBot", got, err)
			}
			if parser.calls != 0 || geo.calls != 0 {
				t.Errorf("calls: parser %d, geo %d; want 0, 0", parser.calls, geo.calls)
			}
		})
	}
}

func TestDescribe_BotAgent_ReturnsErrBot(t *testing.T) {
	geo := &geoStub{country: "US"}
	parser := &parserStub{userAgent: UserAgent{Browser: "Unknown", OS: "Unknown", IsBot: true}}

	got, err := NewClientService(geo, parser).Describe(traffic.ClientHints{IP: brazilianIP, UserAgent: "Googlebot/2.1"})

	if !errors.Is(err, traffic.ErrBot) || got != (traffic.Client{}) {
		t.Errorf("Describe = %+v, %v; want zero client, ErrBot", got, err)
	}
	if geo.calls != 0 {
		t.Errorf("geo calls = %d, want 0", geo.calls)
	}
}
