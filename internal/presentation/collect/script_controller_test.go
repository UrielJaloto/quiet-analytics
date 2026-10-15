package collect

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func scriptMux() *http.ServeMux {
	mux := http.NewServeMux()
	RegisterScript(mux)
	return mux
}

func TestScript_Headers(t *testing.T) {
	response := httptest.NewRecorder()

	scriptMux().ServeHTTP(response, httptest.NewRequest("GET", "/script.js", nil))

	if response.Code != http.StatusOK || !bytes.Equal(response.Body.Bytes(), trackerScript) {
		t.Fatalf("GET /script.js = %d, want 200 with the embedded script", response.Code)
	}
	if response.Header().Get("Content-Type") != "application/javascript; charset=utf-8" || response.Header().Get("Cache-Control") != "public, max-age=3600" {
		t.Errorf("headers = %v, want the javascript type and an hour of caching", response.Header())
	}
}

func TestScript_SizeLimit(t *testing.T) {
	if len(trackerScript) > 1024 {
		t.Errorf("script is %d bytes, want at most 1024", len(trackerScript))
	}
}

func TestScript_Content(t *testing.T) {
	text := string(trackerScript)
	for _, required := range []string{"data-domain", "sendBeacon", "pushState", "popstate", "window.quiet", "localhost", "file:"} {
		if !strings.Contains(text, required) {
			t.Errorf("script lacks %q", required)
		}
	}
	for _, forbidden := range []string{"cookie", "localStorage", "sessionStorage", "canvas"} {
		if strings.Contains(text, forbidden) {
			t.Errorf("script mentions %q", forbidden)
		}
	}
}

func TestScript_OtherMethod(t *testing.T) {
	response := httptest.NewRecorder()

	scriptMux().ServeHTTP(response, httptest.NewRequest("POST", "/script.js", nil))

	if response.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST /script.js = %d, want 405", response.Code)
	}
}
