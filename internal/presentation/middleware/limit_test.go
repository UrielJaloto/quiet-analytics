package middleware

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type limiterStub struct {
	allowed bool
	wait    time.Duration
	key     string
}

func (l *limiterStub) Allow(key string) (bool, time.Duration) {
	l.key = key
	return l.allowed, l.wait
}

func TestBodyLimit_Over(t *testing.T) {
	var readErr error
	handler := BodyLimit(4096)(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) { _, readErr = io.ReadAll(request.Body) }))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/", strings.NewReader(strings.Repeat("a", 4097))))

	var tooLarge *http.MaxBytesError
	if !errors.As(readErr, &tooLarge) {
		t.Errorf("read error = %v, want *http.MaxBytesError", readErr)
	}
}

func TestRateLimit_Rejects(t *testing.T) {
	limiter := &limiterStub{wait: 11500 * time.Millisecond}
	response := httptest.NewRecorder()

	RateLimit(limiter, func(*http.Request) string { return "k" })(http.NotFoundHandler()).ServeHTTP(response, httptest.NewRequest("GET", "/", nil))

	if response.Code != http.StatusTooManyRequests || response.Header().Get("Retry-After") != "12" || limiter.key != "k" {
		t.Errorf("response = %d Retry-After %q, want 429 and 12", response.Code, response.Header().Get("Retry-After"))
	}
	if response.Body.String() != `{"error":"rate limit exceeded"}` || response.Header().Get("Content-Type") != "application/json" {
		t.Errorf("body = %s %s, want the JSON error", response.Body.String(), response.Header().Get("Content-Type"))
	}
}

func TestRateLimit_Allows(t *testing.T) {
	response := httptest.NewRecorder()

	RateLimit(&limiterStub{allowed: true}, func(*http.Request) string { return "k" })(http.NotFoundHandler()).ServeHTTP(response, httptest.NewRequest("GET", "/", nil))

	if response.Code != http.StatusNotFound {
		t.Errorf("status = %d, want the next handler's 404", response.Code)
	}
}
