package clickhouse

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/event"
)

const (
	insertEventsSQL       = `INSERT INTO events`
	firstRetryDelay       = time.Second
	maximumRetryDelay     = 30 * time.Second
	maximumRetryDoublings = 5
)

type EventWriter struct {
	connection driver.Conn
	tracer     trace.Tracer
	sleep      func(context.Context, time.Duration) error
}

func NewEventWriter(connection driver.Conn, tracer trace.Tracer) *EventWriter {
	return &EventWriter{connection: connection, tracer: tracer, sleep: sleepContext}
}

func (w *EventWriter) Write(ctx context.Context, batch []event.EnrichedEvent) error {
	if len(batch) == 0 {
		return nil
	}
	ctx, span := w.tracer.Start(ctx, "clickhouse.insert_events", trace.WithAttributes(attribute.Int("batch.size", len(batch))))
	defer span.End()
	for attempt := 1; ; attempt++ {
		err := w.insert(ctx, batch)
		if err == nil {
			return nil
		}
		if waitErr := w.sleep(ctx, backoff(attempt)); waitErr != nil {
			return fmt.Errorf("write events: %w", errors.Join(waitErr, err))
		}
	}
}

func (w *EventWriter) insert(ctx context.Context, batch []event.EnrichedEvent) error {
	prepared, err := w.connection.PrepareBatch(ctx, insertEventsSQL)
	if err != nil {
		return err
	}
	for _, enriched := range batch {
		if err := prepared.Append(eventColumnValues(enriched)...); err != nil {
			return errors.Join(err, prepared.Abort())
		}
	}
	return prepared.Send()
}

func eventColumnValues(enriched event.EnrichedEvent) []any {
	return []any{
		enriched.Event.ID, enriched.Event.SiteID, string(enriched.Event.Visitor), enriched.SessionID,
		string(enriched.Event.Name), string(enriched.Event.Pathname), string(enriched.EntryPage), string(enriched.Event.Referrer),
		string(enriched.Source), enriched.Medium, enriched.Campaign,
		enriched.Event.Client.Country, enriched.Event.Client.Browser, enriched.Event.Client.OS, string(enriched.Event.Device),
		enriched.Event.Timestamp.UTC(),
	}
}

func backoff(attempt int) time.Duration {
	return min(firstRetryDelay<<min(attempt-1, maximumRetryDoublings), maximumRetryDelay)
}

func sleepContext(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
