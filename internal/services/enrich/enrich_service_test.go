package enrich

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/event"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/session"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/traffic"
)

func at(hour, minute, second int) time.Time {
	return time.Date(2026, 11, 3, hour, minute, second, 0, time.UTC)
}

var (
	homeVisit     = event.Event{SiteID: "S", Visitor: "v1", Name: event.Pageview, Pathname: "/", Referrer: "news.ycombinator.com", Timestamp: at(10, 0, 0)}
	pricingVisit  = event.Event{SiteID: "S", Visitor: "v1", Name: event.Pageview, Pathname: "/pricing", Timestamp: at(10, 10, 0)}
	docsVisit     = event.Event{SiteID: "S", Visitor: "v1", Name: event.Pageview, Pathname: "/docs", Timestamp: at(10, 40, 0)}
	blogVisit     = event.Event{SiteID: "S", Visitor: "v1", Name: event.Pageview, Pathname: "/blog", UTM: traffic.UTM{Source: "news"}, Timestamp: at(11, 10, 1)}
	secondVisitor = event.Event{SiteID: "S", Visitor: "v2", Name: event.Pageview, Pathname: "/", Timestamp: at(10, 5, 0)}
	lateVisit     = event.Event{SiteID: "S", Visitor: "v1", Name: event.Pageview, Pathname: "/late", Timestamp: at(9, 59, 0)}
)

type fixture struct {
	store   storeFake
	writer  *writerSpy
	service *EnrichService
}

func newFixture() fixture {
	setup := fixture{store: storeFake{}, writer: &writerSpy{}}
	setup.service = NewEnrichService(setup.store, setup.writer, &idSequence{})
	return setup
}

func sessionIDs(batch []event.EnrichedEvent) []string {
	ids := make([]string, 0, len(batch))
	for _, enriched := range batch {
		ids = append(ids, enriched.SessionID)
	}
	return ids
}

func enrichOnce(t *testing.T, setup fixture, batch ...event.Event) []event.EnrichedEvent {
	t.Helper()
	if err := setup.service.Enrich(context.Background(), batch); err != nil {
		t.Fatalf("Enrich error = %v", err)
	}
	if len(setup.writer.batches) == 0 {
		t.Fatal("writer was not called")
	}
	return setup.writer.batches[len(setup.writer.batches)-1]
}

func TestEnrich_FirstEvent_StartsSession(t *testing.T) {
	fixture := newFixture()

	got := enrichOnce(t, fixture, homeVisit)

	want := []event.EnrichedEvent{{Event: homeVisit, SessionID: "s-1", EntryPage: "/", Source: "Hacker News"}}
	if !slices.Equal(got, want) || len(fixture.writer.batches) != 1 {
		t.Errorf("batches = %+v, want one batch %+v", fixture.writer.batches, want)
	}
}

func TestEnrich_WithinTimeout_KeepsSession(t *testing.T) {
	got := enrichOnce(t, newFixture(), homeVisit, pricingVisit, docsVisit)

	if ids := sessionIDs(got); !slices.Equal(ids, []string{"s-1", "s-1", "s-1"}) {
		t.Errorf("session IDs = %v", ids)
	}
	for _, enriched := range got {
		if enriched.EntryPage != "/" || enriched.Source != "Hacker News" {
			t.Errorf("event %s: entry %q, source %q; want / and Hacker News", enriched.Event.Pathname, enriched.EntryPage, enriched.Source)
		}
	}
}

func TestEnrich_AfterTimeout_StartsNewSession(t *testing.T) {
	got := enrichOnce(t, newFixture(), homeVisit, pricingVisit, docsVisit, blogVisit)

	if ids := sessionIDs(got); !slices.Equal(ids, []string{"s-1", "s-1", "s-1", "s-2"}) {
		t.Errorf("session IDs = %v", ids)
	}
	if got[3].EntryPage != "/blog" || got[3].Source != "news" {
		t.Errorf("e4 entry %q, source %q; want /blog and news", got[3].EntryPage, got[3].Source)
	}
}

func TestEnrich_TwoVisitors_SeparateSessions(t *testing.T) {
	got := enrichOnce(t, newFixture(), homeVisit, secondVisitor, pricingVisit)

	if ids := sessionIDs(got); !slices.Equal(ids, []string{"s-1", "s-2", "s-1"}) {
		t.Errorf("session IDs = %v", ids)
	}
}

func TestEnrich_OutOfOrder_KeepsSessionAndLastSeen(t *testing.T) {
	fixture := newFixture()

	got := enrichOnce(t, fixture, homeVisit, lateVisit)

	if ids := sessionIDs(got); !slices.Equal(ids, []string{"s-1", "s-1"}) {
		t.Errorf("session IDs = %v", ids)
	}
	if lastSeen := fixture.store[homeVisit.Key()].LastSeen; !lastSeen.Equal(at(10, 0, 0)) {
		t.Errorf("LastSeen = %s, want 10:00:00", lastSeen)
	}
}

func TestEnrich_AcrossBatches_UsesStore(t *testing.T) {
	fixture := newFixture()
	enrichOnce(t, fixture, homeVisit)

	got := enrichOnce(t, fixture, pricingVisit)

	if len(fixture.writer.batches) != 2 || got[0].SessionID != "s-1" {
		t.Errorf("batches %d, e2 session %q; want 2, s-1", len(fixture.writer.batches), got[0].SessionID)
	}
}

func TestEnrich_EmptyBatch_DoesNotWrite(t *testing.T) {
	fixture := newFixture()

	err := fixture.service.Enrich(context.Background(), []event.Event{})

	if err != nil || len(fixture.writer.batches) != 0 {
		t.Errorf("Enrich = %v, batches %d; want nil, 0", err, len(fixture.writer.batches))
	}
}

func TestEnrich_WriterFails_WrapsError(t *testing.T) {
	fixture := newFixture()
	cause := errors.New("ch down")
	fixture.writer.err = cause

	err := fixture.service.Enrich(context.Background(), []event.Event{homeVisit})

	if !errors.Is(err, cause) || err.Error() != "write events: ch down" || len(fixture.writer.batches) != 1 {
		t.Errorf("Enrich = %v after %d writes; want write events: ch down after 1", err, len(fixture.writer.batches))
	}
}

func TestSweep_RemovesIdleSessions(t *testing.T) {
	fixture := newFixture()
	fixture.store["S:v1"] = session.Session{ID: "s-1", LastSeen: at(10, 0, 0)}
	fixture.store["S:v2"] = session.Session{ID: "s-2", LastSeen: at(10, 20, 0)}

	removed := fixture.service.Sweep(at(10, 40, 30))

	_, isV2Kept := fixture.store["S:v2"]
	if removed != 1 || !isV2Kept || fixture.service.ActiveSessions() != 1 {
		t.Errorf("Sweep = %d, v2 kept %v, active %d; want 1, true, 1", removed, isV2Kept, fixture.service.ActiveSessions())
	}
}

func TestSweep_ExactlyTimeout_Keeps(t *testing.T) {
	fixture := newFixture()
	fixture.store["S:v1"] = session.Session{ID: "s-1", LastSeen: at(10, 0, 0)}

	if removed := fixture.service.Sweep(at(10, 30, 0)); removed != 0 {
		t.Errorf("Sweep = %d, want 0", removed)
	}
}
