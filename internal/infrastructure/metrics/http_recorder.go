package metrics

import (
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

var requestDurationBuckets = []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5}

type HTTPRecorder struct {
	requests *prometheus.CounterVec
	duration *prometheus.HistogramVec
}

func NewHTTPRecorder(registerer prometheus.Registerer) *HTTPRecorder {
	recorder := &HTTPRecorder{
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "quiet_http_requests_total", Help: "HTTP requests by server, route and status.",
		}, []string{"server", "route", "status"}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "quiet_http_request_duration_seconds", Help: "HTTP request duration by server and route.", Buckets: requestDurationBuckets,
		}, []string{"server", "route"}),
	}
	registerer.MustRegister(recorder.requests, recorder.duration)
	return recorder
}

func (h *HTTPRecorder) Record(server, route string, status int, duration time.Duration) {
	h.requests.WithLabelValues(server, route, strconv.Itoa(status)).Inc()
	h.duration.WithLabelValues(server, route).Observe(duration.Seconds())
}
