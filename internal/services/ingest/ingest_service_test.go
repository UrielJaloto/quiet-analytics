package ingest

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/event"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/traffic"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/visitor"
)

const (
	siteID     = "0190a5c8-0000-7000-8000-000000000001"
	visitorID  = visitor.Hash("149cea16a2a04507cb1e33078d92f926")
	linuxAgent = "Mozilla/5.0 (X11; Linux x86_64)"
)

var (
	clientIP    = netip.MustParseAddr("203.0.113.7")
	firefoxUser = traffic.Client{Country: "BR", Browser: "Firefox", OS: "Linux"}
	collectedAt = time.Date(2026, 11, 3, 10, 0, 0, 123456000, time.UTC)
)

type fixture struct {
	directory  *directoryStub
	describer  *describerStub
	identifier *identifierStub
	publisher  *publisherSpy
	service    *IngestService
}

func newFixture() fixture {
	setup := fixture{
		directory:  &directoryStub{site: site.Site{ID: siteID, Domain: "example.com"}},
		describer:  &describerStub{client: firefoxUser},
		identifier: &identifierStub{hash: visitorID},
		publisher:  &publisherSpy{},
	}
	setup.service = NewIngestService(setup.directory, setup.describer, setup.identifier, setup.publisher, clockStub{now: collectedAt})
	return setup
}

func validInput() HitInput {
	return HitInput{
		Hit: event.RawHit{
			Domain:   "example.com",
			URL:      "https://www.example.com/pricing/?utm_source=news&utm_medium=email",
			Referrer: "https://news.ycombinator.com/item?id=1",
			Width:    1280,
		},
		Client: traffic.ClientHints{IP: clientIP, UserAgent: linuxAgent},
	}
}

func TestCollect_ValidHit_PublishesEvent(t *testing.T) {
	fixture := newFixture()

	err := fixture.service.Collect(context.Background(), validInput())

	want := event.Event{
		SiteID:    siteID,
		Visitor:   visitorID,
		Name:      event.Pageview,
		Pathname:  "/pricing",
		Referrer:  "news.ycombinator.com",
		UTM:       traffic.UTM{Source: "news", Medium: "email"},
		Device:    traffic.Laptop,
		Client:    firefoxUser,
		Timestamp: time.Date(2026, 11, 3, 10, 0, 0, 123000000, time.UTC),
	}
	if err != nil || len(fixture.publisher.events) != 1 || fixture.publisher.events[0] != want {
		t.Fatalf("Collect = %v, events %+v; want nil and %+v", err, fixture.publisher.events, want)
	}
	wantIdentity := visitor.Identity{SiteID: siteID, IP: clientIP, UserAgent: linuxAgent, At: collectedAt}
	if fixture.identifier.got != wantIdentity || fixture.directory.got != "example.com" || fixture.describer.got != validInput().Client {
		t.Errorf("identifier got %+v, directory got %q, describer got %+v", fixture.identifier.got, fixture.directory.got, fixture.describer.got)
	}
}

func TestCollect_InvalidHit_ReturnsInvalid(t *testing.T) {
	cases := map[string]event.RawHit{
		"empty domain": {Domain: "", URL: "https://example.com/"},
		"bad name":     {Domain: "example.com", Name: "<b>", URL: "https://example.com/"},
		"bad scheme":   {Domain: "example.com", URL: "ftp://example.com/"},
		"other host":   {Domain: "example.com", URL: "https://other.com/"},
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			fixture := newFixture()

			err := fixture.service.Collect(context.Background(), HitInput{Hit: raw, Client: validInput().Client})

			if !errors.Is(err, event.ErrInvalidHit) || errors.Is(err, ErrPublish) {
				t.Errorf("Collect = %v, want ErrInvalidHit", err)
			}
			if fixture.directory.calls != 0 || len(fixture.publisher.events) != 0 {
				t.Errorf("directory calls %d, events %d; want 0, 0", fixture.directory.calls, len(fixture.publisher.events))
			}
		})
	}
}

func TestCollect_UnknownSite_ReturnsSiteNotFound(t *testing.T) {
	fixture := newFixture()
	fixture.directory.err = site.ErrSiteNotFound

	err := fixture.service.Collect(context.Background(), validInput())

	if !errors.Is(err, site.ErrSiteNotFound) || errors.Is(err, ErrPublish) {
		t.Errorf("Collect = %v, want ErrSiteNotFound without ErrPublish", err)
	}
	if fixture.describer.calls != 0 {
		t.Errorf("describer calls = %d, want 0", fixture.describer.calls)
	}
}

func TestCollect_Bot_ReturnsErrBot(t *testing.T) {
	fixture := newFixture()
	fixture.describer.err = traffic.ErrBot

	err := fixture.service.Collect(context.Background(), validInput())

	if !errors.Is(err, traffic.ErrBot) || errors.Is(err, ErrPublish) {
		t.Errorf("Collect = %v, want ErrBot", err)
	}
	if fixture.identifier.calls != 0 || len(fixture.publisher.events) != 0 {
		t.Errorf("identifier calls %d, events %d; want 0, 0", fixture.identifier.calls, len(fixture.publisher.events))
	}
}

func TestCollect_DependencyFails_ReturnsErrPublish(t *testing.T) {
	cases := []struct {
		name        string
		breakStep   func(f fixture, cause error)
		wantMessage string
		wantEvents  int
	}{
		{name: "directory", breakStep: func(setup fixture, cause error) { setup.directory.err = cause }, wantMessage: "event not accepted: find site: down"},
		{name: "identifier", breakStep: func(setup fixture, cause error) { setup.identifier.err = cause }, wantMessage: "event not accepted: identify visitor: down"},
		{name: "publisher", breakStep: func(setup fixture, cause error) { setup.publisher.err = cause }, wantMessage: "event not accepted: publish: down", wantEvents: 1},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newFixture()
			cause := errors.New("down")
			testCase.breakStep(fixture, cause)

			err := fixture.service.Collect(context.Background(), validInput())

			if !errors.Is(err, ErrPublish) || !errors.Is(err, cause) || err.Error() != testCase.wantMessage {
				t.Errorf("Collect = %v, want %q wrapping ErrPublish and the cause", err, testCase.wantMessage)
			}
			if len(fixture.publisher.events) != testCase.wantEvents {
				t.Errorf("events = %d, want %d", len(fixture.publisher.events), testCase.wantEvents)
			}
		})
	}
}

func TestCollect_CustomEvent_KeepsName(t *testing.T) {
	fixture := newFixture()
	input := validInput()
	input.Hit.Name = "Signup"
	input.Hit.URL = "https://example.com/"

	err := fixture.service.Collect(context.Background(), input)

	if err != nil || fixture.publisher.events[0].Name != "Signup" || fixture.publisher.events[0].Pathname != "/" {
		t.Errorf("Collect = %v, event %+v; want name Signup and pathname /", err, fixture.publisher.events)
	}
}

func TestCollect_InternalReferrer_IsEmpty(t *testing.T) {
	fixture := newFixture()
	input := validInput()
	input.Hit.Referrer = "https://blog.example.com/post"

	err := fixture.service.Collect(context.Background(), input)

	if err != nil || fixture.publisher.events[0].Referrer != "" {
		t.Errorf("Collect = %v, events %+v; want an empty referrer", err, fixture.publisher.events)
	}
}

func TestErrPublish_Message(t *testing.T) {
	if got := ErrPublish.Error(); got != "event not accepted" {
		t.Errorf("message = %q", got)
	}
}
