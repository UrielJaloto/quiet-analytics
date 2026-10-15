package collect

import (
	"context"
	"net/http"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/services/ingest"
)

type collectorSpy struct {
	got   ingest.HitInput
	calls int
	err   error
}

func (c *collectorSpy) Collect(_ context.Context, in ingest.HitInput) error {
	c.got = in
	c.calls++
	return c.err
}

type rejectingLimiter struct{}

func (rejectingLimiter) Allow(string) (bool, time.Duration) {
	return false, 3 * time.Second
}

func clientIPKey(request *http.Request) string {
	return request.RemoteAddr
}
