package statsapi

import (
	"log/slog"
	"net/http"
	"slices"

	"github.com/UrielJaloto/quiet-analytics/internal/presentation/middleware"
)

type RouterMiddleware struct {
	Routed  []middleware.Routed
	Outer   []middleware.Middleware
	Limiter middleware.Limiter
}

func NewRouter(keys KeyAuthenticator, request Reports, wrap RouterMiddleware) http.Handler {
	log := slog.Default()
	controller := NewStatsController(request, log)
	handlers := map[string]http.HandlerFunc{
		Routes[0]: controller.Aggregate,
		Routes[1]: controller.Timeseries,
		Routes[2]: controller.Breakdown,
		Routes[3]: controller.Realtime,
	}
	mux := http.NewServeMux()
	for _, route := range Routes {
		mux.Handle(route, middleware.Chain(handlers[route], requireKey(keys, log), middleware.RateLimit(wrap.Limiter, keyIDOf)))
	}
	route := func(request *http.Request) string { return middleware.Route(mux, request) }
	return middleware.Chain(mux, slices.Concat(middleware.Bind(route, wrap.Routed...), wrap.Outer, []middleware.Middleware{middleware.SecurityHeaders()})...)
}
