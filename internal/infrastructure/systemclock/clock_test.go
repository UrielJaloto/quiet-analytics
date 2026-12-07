package systemclock

import (
	"context"
	"testing"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/services/ingest"
)

var _ ingest.Clock = Clock{}

func TestClock_Now_IsUTC(t *testing.T) {
	got := Clock{}.Now()

	if got.Location() != time.UTC || time.Since(got).Abs() > time.Second {
		t.Errorf("Now = %s, want UTC within one second of the wall clock", got)
	}
}

func TestClock_Tick_DeliversUntilCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	ticks := Clock{}.Tick(ctx, time.Millisecond)

	<-ticks
	<-ticks
	cancel()

	select {
	case <-ticks:
		t.Error("a tick arrived long after the cancel")
	case <-time.After(50 * time.Millisecond):
	}
}

func TestClock_Tick_CancelWhileNobodyReads(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	Clock{}.Tick(ctx, time.Millisecond)

	time.Sleep(10 * time.Millisecond)
	cancel()
}
