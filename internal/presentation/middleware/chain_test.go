package middleware

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func appending(letter string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			request.Header.Set("X-Trail", request.Header.Get("X-Trail")+letter)
			next.ServeHTTP(writer, request)
		})
	}
}

func TestChain_Order(t *testing.T) {
	var trail string
	handler := Chain(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) { trail = request.Header.Get("X-Trail") }), appending("a"), appending("b"))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))

	if trail != "ab" {
		t.Errorf("trail = %q, want ab", trail)
	}
}

func TestRoute_PatternWithoutMethod(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /sites/{domain}", func(http.ResponseWriter, *http.Request) {})
	mux.HandleFunc("/healthz", func(http.ResponseWriter, *http.Request) {})

	cases := map[string]string{"/sites/x.com": "/sites/{domain}", "/healthz": "/healthz", "/unknown": "unmatched"}
	for path, want := range cases {
		if got := Route(mux, httptest.NewRequest("GET", path, nil)); got != want {
			t.Errorf("Route(%s) = %q, want %q", path, got, want)
		}
	}
}

func TestRecorder_Unwrap(t *testing.T) {
	inner := httptest.NewRecorder()
	recorder := recordResponse(inner)

	io.WriteString(recorder, "hi")
	recorder.WriteHeader(http.StatusTeapot)

	if recorder.Unwrap() != inner || recorder.status != http.StatusOK || recorder.bytes != 2 {
		t.Errorf("recorder = %+v, want the inner writer, status 200 kept after the first write, 2 bytes", recorder)
	}
}

func TestBind_PassesRouteInOrder(t *testing.T) {
	var order []string
	named := func(name string) Routed {
		return func(route func(*http.Request) string) Middleware {
			return func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
					order = append(order, name+":"+route(request))
					next.ServeHTTP(writer, request)
				})
			}
		}
	}
	route := func(*http.Request) string { return "/p" }

	Chain(http.NotFoundHandler(), Bind(route, named("a"), named("b"))...).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))

	if len(order) != 2 || order[0] != "a:/p" || order[1] != "b:/p" {
		t.Errorf("order = %v", order)
	}
}
