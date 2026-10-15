package middleware

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestRequestLog_Fields(t *testing.T) {
	var output bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&output, nil))
	handler := RequestLog("collector", log, func(*http.Request) string { return "/api/event" })(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		w.Write([]byte("ok"))
	}))
	request := httptest.NewRequest("POST", "/api/event?x=1", strings.NewReader(`{"d":"secret-body"}`))
	request.Header.Set("User-Agent", "Firefox/1")
	request.Header.Set("Referer", "https://ref.example")
	request.Header.Set("Cookie", "c=1")

	handler.ServeHTTP(httptest.NewRecorder(), request)

	var line map[string]any
	if err := json.Unmarshal(output.Bytes(), &line); err != nil {
		t.Fatal(err)
	}
	keys := make([]string, 0, len(line))
	for key := range line {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	if want := []string{"bytes", "duration_ms", "level", "method", "msg", "route", "server", "status", "time"}; !slices.Equal(keys, want) {
		t.Errorf("keys = %v, want %v", keys, want)
	}
	for _, leaked := range []string{"x=1", "Firefox", "ref.example", "c=1", "secret-body", "192.0.2.1"} {
		if strings.Contains(output.String(), leaked) {
			t.Errorf("log line %s leaks %q", output.String(), leaked)
		}
	}
	if line["status"] != float64(202) || line["bytes"] != float64(2) {
		t.Errorf("status %v bytes %v, want 202 and 2", line["status"], line["bytes"])
	}
}
