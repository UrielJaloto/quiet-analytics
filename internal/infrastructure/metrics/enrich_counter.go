package metrics

import (
	"context"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/event"
)

type Enricher interface {
	Enrich(ctx context.Context, batch []event.Event) error
}

type EnrichCounter struct {
	next     Enricher
	duration prometheus.Histogram
	enriched prometheus.Counter
}

func NewEnrichCounter(next Enricher, registerer prometheus.Registerer) *EnrichCounter {
	counter := &EnrichCounter{
		next:     next,
		duration: prometheus.NewHistogram(prometheus.HistogramOpts{Name: "quiet_enrich_batch_seconds", Help: "Time to enrich and store one batch."}),
		enriched: prometheus.NewCounter(prometheus.CounterOpts{Name: "quiet_events_enriched_total", Help: "Events enriched and stored."}),
	}
	registerer.MustRegister(counter.duration, counter.enriched)
	return counter
}

func (c *EnrichCounter) Enrich(ctx context.Context, batch []event.Event) error {
	timer := prometheus.NewTimer(c.duration)
	err := c.next.Enrich(ctx, batch)
	timer.ObserveDuration()
	if err != nil {
		return err
	}
	c.enriched.Add(float64(len(batch)))
	return nil
}
