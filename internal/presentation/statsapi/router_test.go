package statsapi

import (
	"net/http"
	"testing"

	"github.com/UrielJaloto/quiet-analytics/internal/presentation/middleware"
)

func TestRouter_RateLimitedPerKey(t *testing.T) {
	limiter := &limiterStub{}
	router := NewRouter(authenticatorStub{}, &reportsSpy{}, RouterMiddleware{Limiter: limiter})

	response := serve(router, "/api/v1/stats/aggregate?site_id=example.com", "Bearer "+validSecret)

	if response.Code != 429 || response.Header().Get("Retry-After") != "2" || limiter.key != "k1" {
		t.Errorf("response = %d Retry-After %q key %q, want 429, 2 and k1", response.Code, response.Header().Get("Retry-After"), limiter.key)
	}
}

func TestRouter_SecurityHeaders(t *testing.T) {
	for _, path := range []string{"/api/v1/stats/aggregate", "/api/v1/unknown"} {
		response := serve(newTestRouter(&reportsSpy{}), path, "")

		if response.Header().Get("X-Content-Type-Options") != "nosniff" || response.Header().Get("Referrer-Policy") != "same-origin" || response.Header().Get("Content-Security-Policy") == "" {
			t.Errorf("%s: headers = %v, want the security headers", path, response.Header())
		}
	}
}

func TestRouter_EveryRouteRegistered(t *testing.T) {
	for _, route := range Routes {
		path := route[len("GET "):]

		if response := serve(newTestRouter(&reportsSpy{}), path+"?site_id=example.com", "Bearer "+validSecret); response.Code != 200 {
			t.Errorf("%s = %d, want 200", route, response.Code)
		}
	}
}

func TestRouter_RoutedSeesPattern(t *testing.T) {
	var seen string
	capture := func(route func(*http.Request) string) middleware.Middleware {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				seen = route(request)
				next.ServeHTTP(writer, request)
			})
		}
	}
	router := NewRouter(authenticatorStub{}, &reportsSpy{}, RouterMiddleware{Routed: []middleware.Routed{capture}, Limiter: &limiterStub{allowed: true}})

	serve(router, "/api/v1/stats/breakdown?site_id=example.com", "")

	if seen != "/api/v1/stats/breakdown" {
		t.Errorf("route = %q", seen)
	}
}
