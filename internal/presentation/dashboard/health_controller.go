package dashboard

import (
	"context"
	"net/http"
	"time"
)

const readinessTimeout = 2 * time.Second

type Pinger interface {
	Ping(ctx context.Context) error
}

type HealthController struct {
	pingers []Pinger
}

func (h *HealthController) Healthz(writer http.ResponseWriter, _ *http.Request) {
	writeStatus(writer, http.StatusOK, "ok")
}

func (h *HealthController) Readyz(writer http.ResponseWriter, request *http.Request) {
	if !h.ready(request.Context()) {
		writeStatus(writer, http.StatusServiceUnavailable, "unavailable")
		return
	}
	writeStatus(writer, http.StatusOK, "ok")
}

func (h *HealthController) ready(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, readinessTimeout)
	defer cancel()
	results := make(chan error, len(h.pingers))
	for _, pinger := range h.pingers {
		go func() { results <- pinger.Ping(ctx) }()
	}
	for range h.pingers {
		if !awaitHealthyPing(ctx, results) {
			return false
		}
	}
	return true
}

func awaitHealthyPing(ctx context.Context, results <-chan error) bool {
	select {
	case err := <-results:
		return err == nil
	case <-ctx.Done():
		return false
	}
}

func writeStatus(writer http.ResponseWriter, status int, value string) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	writer.Write([]byte(`{"status":"` + value + `"}`))
}
