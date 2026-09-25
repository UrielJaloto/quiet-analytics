package systemclock

import (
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
