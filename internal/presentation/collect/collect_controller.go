package collect

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/event"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/traffic"
	"github.com/UrielJaloto/quiet-analytics/internal/presentation/middleware"
	"github.com/UrielJaloto/quiet-analytics/internal/services/ingest"
)

const maximumScreenWidth = 100000

type Collector interface {
	Collect(ctx context.Context, in ingest.HitInput) error
}

type hitBody struct {
	Domain   string      `json:"d"`
	Name     string      `json:"n"`
	URL      string      `json:"u"`
	Referrer string      `json:"r"`
	Width    json.Number `json:"w"`
}

type CollectController struct {
	collector Collector
	log       *slog.Logger
}

func NewCollectController(source Collector, log *slog.Logger) *CollectController {
	return &CollectController{collector: source, log: log}
}

func (c *CollectController) Collect(writer http.ResponseWriter, request *http.Request) {
	var body hitBody
	if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
		writeDecodeError(writer, err)
		return
	}
	in := ingest.HitInput{
		Hit:    event.RawHit{Domain: body.Domain, Name: body.Name, URL: body.URL, Referrer: body.Referrer, Width: screenWidth(body.Width)},
		Client: clientHints(request),
	}
	c.present(writer, c.collector.Collect(request.Context(), in))
}

func (c *CollectController) present(writer http.ResponseWriter, err error) {
	switch {
	case err == nil, errors.Is(err, site.ErrSiteNotFound), errors.Is(err, traffic.ErrBot):
		writer.WriteHeader(http.StatusAccepted)
	case errors.Is(err, event.ErrInvalidHit):
		writeError(writer, http.StatusBadRequest, "invalid event")
	default:
		c.log.Error("collect event", slog.String("error", err.Error()))
		writeError(writer, http.StatusServiceUnavailable, "unavailable")
	}
}

func writeDecodeError(writer http.ResponseWriter, err error) {
	if tooLarge := new(http.MaxBytesError); errors.As(err, &tooLarge) {
		writeError(writer, http.StatusRequestEntityTooLarge, "payload too large")
		return
	}
	writeError(writer, http.StatusBadRequest, "invalid event")
}

func writeError(writer http.ResponseWriter, status int, message string) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	json.NewEncoder(writer).Encode(map[string]string{"error": message})
}

func screenWidth(raw json.Number) float64 {
	width, err := strconv.Atoi(raw.String())
	if err != nil || width < 0 || width > maximumScreenWidth {
		return 0
	}
	return float64(width)
}

func clientHints(request *http.Request) traffic.ClientHints {
	return traffic.ClientHints{
		IP:         middleware.ClientAddr(request.Context()),
		UserAgent:  request.UserAgent(),
		IsPrefetch: isPrefetch(request.Header.Get("Purpose")) || isPrefetch(request.Header.Get("Sec-Purpose")),
	}
}

func isPrefetch(purpose string) bool {
	return strings.Contains(strings.ToLower(purpose), "prefetch")
}
