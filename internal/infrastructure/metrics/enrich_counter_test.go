package metrics

import (
	"context"
	"errors"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/event"
	"github.com/UrielJaloto/quiet-analytics/internal/services/enrich"
)

var _ Enricher = (*enrich.EnrichService)(nil)

type enricherStub struct {
	err error
}

func (e enricherStub) Enrich(context.Context, []event.Event) error {
	return e.err
}

func TestEnrichCounter_Success_AddsBatch(t *testing.T) {
	registry := prometheus.NewRegistry()
	counter := NewEnrichCounter(enricherStub{}, registry)

	if err := counter.Enrich(context.Background(), make([]event.Event, 3)); err != nil {
		t.Fatal(err)
	}

	if got := testutil.ToFloat64(counter.enriched); got != 3 {
		t.Errorf("enriched = %v, want 3", got)
	}
	if got := gatheredValue(t, registry, "quiet_enrich_batch_seconds"); got != 1 {
		t.Errorf("batch samples = %v, want 1", got)
	}
}

func TestEnrichCounter_Failure_NoAdd(t *testing.T) {
	failure := errors.New("x")
	counter := NewEnrichCounter(enricherStub{err: failure}, prometheus.NewRegistry())

	err := counter.Enrich(context.Background(), make([]event.Event, 3))

	if !errors.Is(err, failure) || testutil.ToFloat64(counter.enriched) != 0 {
		t.Errorf("Enrich = %v, enriched %v; want x and 0", err, testutil.ToFloat64(counter.enriched))
	}
}
