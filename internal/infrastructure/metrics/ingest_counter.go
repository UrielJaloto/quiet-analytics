package metrics

import (
	"context"
	"errors"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/event"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/traffic"
	"github.com/UrielJaloto/quiet-analytics/internal/services/ingest"
)

const (
	outcomeAccepted    = "accepted"
	outcomeInvalid     = "invalid"
	outcomeBot         = "bot"
	outcomeUnknownSite = "unknown_site"
	outcomeFailed      = "failed"
)

var rejectionOutcomes = []struct {
	reason  error
	outcome string
}{
	{event.ErrInvalidHit, outcomeInvalid},
	{traffic.ErrBot, outcomeBot},
	{site.ErrSiteNotFound, outcomeUnknownSite},
}

type Collector interface {
	Collect(ctx context.Context, in ingest.HitInput) error
}

type IngestCounter struct {
	next     Collector
	received *prometheus.CounterVec
}

func NewIngestCounter(next Collector, registerer prometheus.Registerer) *IngestCounter {
	received := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "quiet_events_received_total", Help: "Collected hits by outcome.",
	}, []string{"outcome"})
	registerer.MustRegister(received)
	for _, outcome := range []string{outcomeAccepted, outcomeInvalid, outcomeBot, outcomeUnknownSite, outcomeFailed} {
		received.WithLabelValues(outcome)
	}
	return &IngestCounter{next: next, received: received}
}

func (c *IngestCounter) Collect(ctx context.Context, in ingest.HitInput) error {
	err := c.next.Collect(ctx, in)
	c.received.WithLabelValues(classifyOutcome(err)).Inc()
	return err
}

func classifyOutcome(err error) string {
	if err == nil {
		return outcomeAccepted
	}
	for _, rejection := range rejectionOutcomes {
		if errors.Is(err, rejection.reason) {
			return rejection.outcome
		}
	}
	return outcomeFailed
}
