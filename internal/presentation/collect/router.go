package collect

import (
	"log/slog"
	"net/http"
	"slices"

	"github.com/UrielJaloto/quiet-analytics/internal/presentation/middleware"
)

type RouterMiddleware struct {
	Routed []middleware.Routed
	Outer  []middleware.Middleware
	Event  []middleware.Middleware
}

func NewRouter(collector Collector, wrap RouterMiddleware) http.Handler {
	mux := http.NewServeMux()
	RegisterScript(mux)
	controller := NewCollectController(collector, slog.Default())
	mux.Handle("POST /api/event", allowAnyOrigin(middleware.Chain(http.HandlerFunc(controller.Collect), wrap.Event...)))
	mux.Handle("OPTIONS /api/event", allowAnyOrigin(http.HandlerFunc(preflight)))
	mux.HandleFunc("GET /healthz", healthz)
	route := func(request *http.Request) string { return middleware.Route(mux, request) }
	return middleware.Chain(mux, slices.Concat(middleware.Bind(route, wrap.Routed...), wrap.Outer)...)
}

func allowAnyOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Access-Control-Allow-Origin", "*")
		next.ServeHTTP(writer, request)
	})
}

func preflight(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("Access-Control-Allow-Methods", "POST")
	writer.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	writer.WriteHeader(http.StatusNoContent)
}

func healthz(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("Content-Type", "application/json")
	writer.Write([]byte(`{"status":"ok"}`))
}
