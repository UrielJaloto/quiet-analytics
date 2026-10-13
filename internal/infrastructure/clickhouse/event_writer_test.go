//go:build integration

package clickhouse

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/event"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/traffic"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/visitor"
	"github.com/UrielJaloto/quiet-analytics/internal/services/enrich"
)

var _ enrich.EventWriter = (*EventWriter)(nil)

const (
	siteOne = "0198f1a2-0000-7000-8000-0000000000a1"
	siteTwo = "0198f1a2-0000-7000-8000-0000000000a2"
)

var testTracer = noop.NewTracerProvider().Tracer("")

func testUUID(group byte, index int) string {
	return fmt.Sprintf("0198f1a2-0000-7000-80%02x-%012x", group, index)
}

func visitorHash(name string) visitor.Hash {
	return visitor.Hash(strings.Repeat(name[:1], 32))
}

type fixture struct {
	id       int
	site     string
	visitor  string
	session  int
	name     event.EventName
	pathname traffic.Pathname
	source   traffic.Source
	country  string
	browser  string
	at       time.Time
}

func (f fixture) enriched() event.EnrichedEvent {
	name := f.name
	if name == "" {
		name = event.Pageview
	}
	site := f.site
	if site == "" {
		site = siteOne
	}
	return event.EnrichedEvent{
		Event: event.Event{
			ID: testUUID(1, f.id), SiteID: site, Visitor: visitorHash(f.visitor), Name: name,
			Pathname: f.pathname, Referrer: "news.example.com", UTM: traffic.UTM{Source: "letter"},
			Device: traffic.Laptop, Client: traffic.Client{Country: defaultTo(f.country, "BR"), Browser: defaultTo(f.browser, "Firefox"), OS: "Linux"},
			Timestamp: f.at,
		},
		SessionID: testUUID(2, f.session), EntryPage: "/", Source: f.source, Medium: "email", Campaign: "launch",
	}
}

func defaultTo(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func writeFixtures(t *testing.T, connection driver.Conn, fixtures ...fixture) {
	t.Helper()
	batch := make([]event.EnrichedEvent, 0, len(fixtures))
	for _, current := range fixtures {
		batch = append(batch, current.enriched())
	}
	if err := NewEventWriter(connection, testTracer).Write(context.Background(), batch); err != nil {
		t.Fatalf("Write = %v", err)
	}
}

type storedEvent struct {
	EventID     string    `ch:"event_id"`
	SiteID      string    `ch:"site_id"`
	VisitorHash string    `ch:"visitor_hash"`
	SessionID   string    `ch:"session_id"`
	Name        string    `ch:"name"`
	Pathname    string    `ch:"pathname"`
	EntryPage   string    `ch:"entry_page"`
	Referrer    string    `ch:"referrer"`
	Source      string    `ch:"source"`
	UTMMedium   string    `ch:"utm_medium"`
	UTMCampaign string    `ch:"utm_campaign"`
	Country     string    `ch:"country"`
	Browser     string    `ch:"browser"`
	OS          string    `ch:"os"`
	Device      string    `ch:"device"`
	Timestamp   time.Time `ch:"timestamp"`
}

func storedFrom(enriched event.EnrichedEvent) storedEvent {
	return storedEvent{
		EventID: enriched.Event.ID, SiteID: enriched.Event.SiteID, VisitorHash: string(enriched.Event.Visitor), SessionID: enriched.SessionID,
		Name: string(enriched.Event.Name), Pathname: string(enriched.Event.Pathname), EntryPage: string(enriched.EntryPage), Referrer: string(enriched.Event.Referrer),
		Source: string(enriched.Source), UTMMedium: enriched.Medium, UTMCampaign: enriched.Campaign,
		Country: enriched.Event.Client.Country, Browser: enriched.Event.Client.Browser, OS: enriched.Event.Client.OS, Device: string(enriched.Event.Device),
		Timestamp: enriched.Event.Timestamp,
	}
}

func countEvents(t *testing.T, connection driver.Conn, siteID string) uint64 {
	t.Helper()
	var count uint64
	if err := connection.QueryRow(context.Background(), `SELECT count() FROM events FINAL WHERE site_id = ?`, siteID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestWrite_InsertsAllColumns(t *testing.T) {
	connection := newTestConn(t)
	at := time.Date(2026, 11, 3, 13, 0, 0, 123000000, time.UTC)
	fixtures := []fixture{
		{id: 1, visitor: "a", session: 1, pathname: "/a", source: "Google", at: at},
		{id: 2, visitor: "b", session: 2, name: "signup", pathname: "/b", source: "Direct", country: "PT", browser: "Chrome", at: at.Add(time.Minute)},
	}
	writeFixtures(t, connection, fixtures...)

	var stored []storedEvent
	if err := connection.Select(context.Background(), &stored, `SELECT * FROM events ORDER BY event_id`); err != nil {
		t.Fatal(err)
	}

	if len(stored) != len(fixtures) {
		t.Fatalf("rows = %d, want %d", len(stored), len(fixtures))
	}
	for index, current := range fixtures {
		want := storedFrom(current.enriched())
		stored[index].Timestamp = stored[index].Timestamp.UTC()
		if stored[index] != want {
			t.Errorf("row %d = %+v, want %+v", index, stored[index], want)
		}
	}
}

func TestWrite_Empty_NoQuery(t *testing.T) {
	if err := NewEventWriter(closedConn(t), testTracer).Write(context.Background(), nil); err != nil {
		t.Errorf("Write(nil) = %v, want nil", err)
	}
}

func TestWrite_RetriesUntilSuccess(t *testing.T) {
	dsn := newTestDatabase(t)
	connection := connectTest(t, dsn)
	name := dsn[strings.LastIndex(dsn, "/")+1:]
	writer := NewEventWriter(connection, testTracer)
	var waits []time.Duration
	writer.sleep = func(ctx context.Context, delay time.Duration) error {
		waits = append(waits, delay)
		adminExec(t, "DROP DATABASE "+name+" SYNC")
		adminExec(t, "CREATE DATABASE "+name)
		_, err := Migrate(ctx, connection)
		return err
	}
	if err := connection.Exec(context.Background(), `CREATE TABLE events (id UInt8) ENGINE = Memory`); err != nil {
		t.Fatal(err)
	}

	err := writer.Write(context.Background(), []event.EnrichedEvent{fixture{id: 1, visitor: "a", at: time.Now()}.enriched()})

	if err != nil || len(waits) != 1 || waits[0] != time.Second || countEvents(t, connection, siteOne) != 1 {
		t.Errorf("Write = %v after waits %v; want success after one 1s wait", err, waits)
	}
}

func TestBackoff_Schedule(t *testing.T) {
	want := []time.Duration{1, 2, 4, 8, 16, 30, 30, 30}
	for index, seconds := range want {
		if got := backoff(index + 1); got != seconds*time.Second {
			t.Errorf("backoff(%d) = %v, want %v", index+1, got, seconds*time.Second)
		}
	}
	if got := backoff(1000); got != maximumRetryDelay {
		t.Errorf("backoff(1000) = %v, want the cap", got)
	}
}

func TestWrite_ContextEnds_ReturnsErr(t *testing.T) {
	writer := NewEventWriter(closedConn(t), testTracer)
	writer.sleep = func(context.Context, time.Duration) error { return context.Canceled }

	err := writer.Write(context.Background(), []event.EnrichedEvent{fixture{id: 1, visitor: "a", at: time.Now()}.enriched()})

	if !errors.Is(err, context.Canceled) || !strings.HasPrefix(err.Error(), "write events:") {
		t.Errorf("Write = %v, want a canceled write events error", err)
	}
}

func TestWrite_InvalidRow_AbortsBatch(t *testing.T) {
	connection := newTestConn(t)
	writer := NewEventWriter(connection, testTracer)
	writer.sleep = func(context.Context, time.Duration) error { return context.Canceled }

	err := writer.Write(context.Background(), []event.EnrichedEvent{fixture{id: 1, site: "not-a-uuid", visitor: "a", at: time.Now()}.enriched()})

	if err == nil || !strings.HasPrefix(err.Error(), "write events:") || countEvents(t, connection, siteOne) != 0 {
		t.Errorf("Write = %v, want a write events error and no rows", err)
	}
}

func TestSleepContext(t *testing.T) {
	if err := sleepContext(context.Background(), time.Millisecond); err != nil {
		t.Errorf("sleepContext = %v, want nil", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := sleepContext(ctx, time.Hour); !errors.Is(err, context.Canceled) {
		t.Errorf("sleepContext(canceled) = %v, want context.Canceled", err)
	}
}
