package metrics

import (
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestHTTPRecorder_Record(t *testing.T) {
	registry := prometheus.NewRegistry()
	recorder := NewHTTPRecorder(registry)

	recorder.Record("collector", "POST /api/event", 202, 3*time.Millisecond)

	if got := testutil.ToFloat64(recorder.requests.WithLabelValues("collector", "POST /api/event", "202")); got != 1 {
		t.Errorf("requests = %v, want 1", got)
	}
	if got := gatheredValue(t, registry, "quiet_http_request_duration_seconds"); got != 1 {
		t.Errorf("duration samples = %v, want 1", got)
	}
}
