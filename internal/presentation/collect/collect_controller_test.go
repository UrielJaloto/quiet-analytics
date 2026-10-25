package collect

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/event"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/traffic"
	"github.com/UrielJaloto/quiet-analytics/internal/presentation/middleware"
	"github.com/UrielJaloto/quiet-analytics/internal/services/ingest"
)

var _ Collector = (*ingest.IngestService)(nil)

const validBody = `{"d":"example.com","n":"pageview","u":"https://example.com/a","r":"https://ref.example","w":1280}`

func postEvent(collector Collector, body string, headers map[string]string) *httptest.ResponseRecorder {
	request := httptest.NewRequest("POST", "/api/event", strings.NewReader(body))
	request.Header.Set("Content-Type", "text/plain")
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response := httptest.NewRecorder()
	router := NewRouter(collector, RouterMiddleware{Outer: []middleware.Middleware{middleware.ClientIP(nil)}, Event: []middleware.Middleware{middleware.BodyLimit(4096)}})
	router.ServeHTTP(response, request)
	return response
}

func TestCollect_Accepted(t *testing.T) {
	spy := &collectorSpy{}

	response := postEvent(spy, validBody, map[string]string{"User-Agent": "Firefox/1"})

	if response.Code != http.StatusAccepted || response.Body.Len() != 0 || response.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("response = %d %q, want 202, empty body and CORS", response.Code, response.Body.String())
	}
	want := ingest.HitInput{
		Hit:    event.RawHit{Domain: "example.com", Name: "pageview", URL: "https://example.com/a", Referrer: "https://ref.example", Width: 1280},
		Client: traffic.ClientHints{IP: netip.MustParseAddr("192.0.2.1"), UserAgent: "Firefox/1"},
	}
	if spy.got != want {
		t.Errorf("collector got %+v, want %+v", spy.got, want)
	}
}

func TestCollect_ErrorMapping(t *testing.T) {
	cases := []struct {
		err  error
		want int
		body string
	}{
		{nil, 202, ""},
		{site.ErrSiteNotFound, 202, ""},
		{traffic.ErrBot, 202, ""},
		{fmt.Errorf("%w: bad", event.ErrInvalidHit), 400, `{"error":"invalid event"}`},
		{fmt.Errorf("%w: down", ingest.ErrPublish), 503, `{"error":"unavailable"}`},
		{errors.New("x"), 503, `{"error":"unavailable"}`},
	}
	for _, testCase := range cases {
		response := postEvent(&collectorSpy{err: testCase.err}, validBody, nil)

		if response.Code != testCase.want || strings.TrimSpace(response.Body.String()) != testCase.body {
			t.Errorf("%v: response = %d %q, want %d %q", testCase.err, response.Code, response.Body.String(), testCase.want, testCase.body)
		}
	}
}

func TestCollect_UnexpectedError_LoggedNotShown(t *testing.T) {
	var output strings.Builder
	controller := NewCollectController(&collectorSpy{err: errors.New("broker secret detail")}, slog.New(slog.NewTextHandler(&output, nil)))
	response := httptest.NewRecorder()

	controller.Collect(response, httptest.NewRequest("POST", "/api/event", strings.NewReader(validBody)))

	if strings.Contains(response.Body.String(), "secret") || !strings.Contains(output.String(), "broker secret detail") {
		t.Errorf("body %q, log %q; want the cause only in the log", response.Body.String(), output.String())
	}
}

func TestCollect_BadJSON(t *testing.T) {
	for _, body := range []string{"{", `{"d":1}`} {
		spy := &collectorSpy{}

		if response := postEvent(spy, body, nil); response.Code != http.StatusBadRequest || spy.calls != 0 {
			t.Errorf("%s: status = %d with %d calls, want 400 and none", body, response.Code, spy.calls)
		}
	}
}

func TestCollect_TooLarge(t *testing.T) {
	body := `{"d":"` + strings.Repeat("a", 4097) + `"}`

	response := postEvent(&collectorSpy{}, body, nil)

	if response.Code != http.StatusRequestEntityTooLarge || response.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Errorf("response = %d, want 413 with CORS", response.Code)
	}
}

func TestCollect_UnknownFields_Ignored(t *testing.T) {
	if response := postEvent(&collectorSpy{}, `{"d":"example.com","x":true}`, nil); response.Code != http.StatusAccepted {
		t.Errorf("status = %d, want 202", response.Code)
	}
}

func TestCollect_Width(t *testing.T) {
	cases := map[string]float64{"1280": 1280, "0": 0, "100000": 100000, "1280.5": 0, "-1": 0, "100001": 0, "": 0}
	for raw, want := range cases {
		spy := &collectorSpy{}
		body := `{"d":"example.com"}`
		if raw != "" {
			body = `{"d":"example.com","w":` + raw + `}`
		}

		postEvent(spy, body, nil)

		if spy.got.Hit.Width != want {
			t.Errorf("w=%q: width = %v, want %v", raw, spy.got.Hit.Width, want)
		}
	}
}

func TestCollect_Prefetch(t *testing.T) {
	headers := []map[string]string{{"Purpose": "prefetch"}, {"Sec-Purpose": "Prefetch;prerender"}, {}}
	for index, header := range headers {
		spy := &collectorSpy{}

		postEvent(spy, validBody, header)

		if want := index < 2; spy.got.Client.IsPrefetch != want {
			t.Errorf("%v: IsPrefetch = %v, want %v", header, spy.got.Client.IsPrefetch, want)
		}
	}
}

func TestOptions_CORS(t *testing.T) {
	response := httptest.NewRecorder()

	NewRouter(&collectorSpy{}, RouterMiddleware{}).ServeHTTP(response, httptest.NewRequest("OPTIONS", "/api/event", nil))

	headers := response.Header()
	if response.Code != http.StatusNoContent || headers.Get("Access-Control-Allow-Origin") != "*" || headers.Get("Access-Control-Allow-Methods") != "POST" || headers.Get("Access-Control-Allow-Headers") != "Content-Type" {
		t.Errorf("OPTIONS = %d %v, want 204 and the three CORS headers", response.Code, headers)
	}
}
