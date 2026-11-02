package collect

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/UrielJaloto/quiet-analytics/internal/presentation/middleware"
)

func get(handler http.Handler, path string) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest("GET", path, nil))
	return response
}

func TestRouter_Healthz(t *testing.T) {
	response := get(NewRouter(&collectorSpy{}, RouterMiddleware{}), "/healthz")

	if response.Code != http.StatusOK || response.Body.String() != `{"status":"ok"}` {
		t.Errorf("GET /healthz = %d %q, want 200 {\"status\":\"ok\"}", response.Code, response.Body.String())
	}
}

func TestRouter_UnknownPath(t *testing.T) {
	if response := get(NewRouter(&collectorSpy{}, RouterMiddleware{}), "/x"); response.Code != http.StatusNotFound {
		t.Errorf("GET /x = %d, want 404", response.Code)
	}
}

func TestRouter_ServesScript(t *testing.T) {
	if response := get(NewRouter(&collectorSpy{}, RouterMiddleware{}), "/script.js"); response.Code != http.StatusOK {
		t.Errorf("GET /script.js = %d, want 200", response.Code)
	}
}

func TestRouter_RateLimited_HasCORS(t *testing.T) {
	spy := &collectorSpy{}
	router := NewRouter(spy, RouterMiddleware{Event: []middleware.Middleware{middleware.RateLimit(rejectingLimiter{}, clientIPKey)}})
	response := httptest.NewRecorder()

	router.ServeHTTP(response, httptest.NewRequest("POST", "/api/event", strings.NewReader(validBody)))

	if response.Code != http.StatusTooManyRequests || response.Header().Get("Access-Control-Allow-Origin") != "*" || spy.calls != 0 {
		t.Errorf("response = %d, CORS %q, calls %d; want 429 with CORS and no collect", response.Code, response.Header().Get("Access-Control-Allow-Origin"), spy.calls)
	}
}

func TestRouter_RoutedSeesPattern(t *testing.T) {
	var seen []string
	capture := func(route func(*http.Request) string) middleware.Middleware {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				seen = append(seen, route(request))
				next.ServeHTTP(writer, request)
			})
		}
	}
	router := NewRouter(&collectorSpy{}, RouterMiddleware{Routed: []middleware.Routed{capture}})

	get(router, "/script.js")
	get(router, "/nowhere")

	if strings.Join(seen, " ") != "/script.js unmatched" {
		t.Errorf("routes = %v", seen)
	}
}
