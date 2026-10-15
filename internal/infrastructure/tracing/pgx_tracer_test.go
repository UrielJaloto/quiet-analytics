package tracing

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel/codes"
)

var _ pgx.QueryTracer = (*PgxTracer)(nil)

func TestPgxTracer_QuerySpan(t *testing.T) {
	provider, exporter := recordingProvider()
	tracer := NewPgxTracer(provider)

	ctx := tracer.TraceQueryStart(context.Background(), nil, pgx.TraceQueryStartData{SQL: "SELECT 1", Args: []any{"secret"}})
	tracer.TraceQueryEnd(ctx, nil, pgx.TraceQueryEndData{Err: errors.New("boom")})

	spans := exporter.GetSpans()
	if len(spans) != 1 || spans[0].Name != "postgres.query" || spans[0].Status.Code != codes.Error || len(spans[0].Events) != 1 {
		t.Fatalf("spans = %+v, want one errored postgres.query span with an error event", spans)
	}
	statement := ""
	for _, attribute := range spans[0].Attributes {
		if attribute.Key == "db.query.text" {
			statement = attribute.Value.AsString()
		}
		if attribute.Value.AsString() == "secret" {
			t.Errorf("attribute %s records a query parameter", attribute.Key)
		}
	}
	if statement != "SELECT 1" {
		t.Errorf("db.query.text = %q, want SELECT 1", statement)
	}
}

func TestPgxTracer_SuccessEndsSpan(t *testing.T) {
	provider, exporter := recordingProvider()
	tracer := NewPgxTracer(provider)

	ctx := tracer.TraceQueryStart(context.Background(), nil, pgx.TraceQueryStartData{SQL: "SELECT 1"})
	tracer.TraceQueryEnd(ctx, nil, pgx.TraceQueryEndData{})

	if spans := exporter.GetSpans(); len(spans) != 1 || spans[0].Status.Code != codes.Unset {
		t.Errorf("spans = %+v, want one span with unset status", spans)
	}
}
