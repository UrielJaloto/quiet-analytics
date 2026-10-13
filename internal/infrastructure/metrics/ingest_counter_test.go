package metrics

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/event"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/traffic"
	"github.com/UrielJaloto/quiet-analytics/internal/services/ingest"
)

type collectorStub struct {
	err error
}

func (c *collectorStub) Collect(context.Context, ingest.HitInput) error {
	return c.err
}

var _ Collector = (*ingest.IngestService)(nil)

func TestIngestCounter_Outcomes(t *testing.T) {
	cases := map[string]error{
		"accepted":     nil,
		"invalid":      fmt.Errorf("%w: bad url", event.ErrInvalidHit),
		"bot":          traffic.ErrBot,
		"unknown_site": site.ErrSiteNotFound,
		"failed":       ingest.ErrPublish,
	}
	stub := &collectorStub{}
	counter := NewIngestCounter(stub, prometheus.NewRegistry())
	for outcome, err := range cases {
		stub.err = err

		got := counter.Collect(context.Background(), ingest.HitInput{})

		if !errors.Is(got, err) || got != err {
			t.Errorf("%s: Collect = %v, want %v unchanged", outcome, got, err)
		}
		if value := testutil.ToFloat64(counter.received.WithLabelValues(outcome)); value != 1 {
			t.Errorf("%s counter = %v, want 1", outcome, value)
		}
	}
}

func TestIngestCounter_InitialisedToZero(t *testing.T) {
	counter := NewIngestCounter(&collectorStub{}, prometheus.NewRegistry())

	if series := testutil.CollectAndCount(counter.received); series != 5 {
		t.Errorf("series = %d, want 5", series)
	}
}
