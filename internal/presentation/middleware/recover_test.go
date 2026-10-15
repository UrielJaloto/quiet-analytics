package middleware

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func panicking(value any, writeFirst bool) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		if writeFirst {
			writer.WriteHeader(http.StatusAccepted)
		}
		panic(value)
	})
}

func TestRecover_Panic_500(t *testing.T) {
	var output bytes.Buffer
	response := httptest.NewRecorder()

	Recover(slog.New(slog.NewJSONHandler(&output, nil)))(panicking("boom", false)).ServeHTTP(response, httptest.NewRequest("GET", "/", nil))

	if response.Code != http.StatusInternalServerError || strings.TrimSpace(response.Body.String()) != "internal error" {
		t.Errorf("response = %d %q, want 500 internal error", response.Code, response.Body.String())
	}
	if !strings.Contains(output.String(), "boom") || !strings.Contains(output.String(), `"stack"`) {
		t.Errorf("log = %s, want the panic value and the stack", output.String())
	}
}

func TestRecover_AfterWrite_KeepsStatus(t *testing.T) {
	var output bytes.Buffer
	response := httptest.NewRecorder()

	Recover(slog.New(slog.NewJSONHandler(&output, nil)))(panicking("late", true)).ServeHTTP(response, httptest.NewRequest("GET", "/", nil))

	if response.Code != http.StatusAccepted || response.Body.Len() != 0 {
		t.Errorf("response = %d %q, want the status already written and no body", response.Code, response.Body.String())
	}
}

func TestRecover_NoPanic_PassesThrough(t *testing.T) {
	response := httptest.NewRecorder()

	Recover(slog.Default())(http.NotFoundHandler()).ServeHTTP(response, httptest.NewRequest("GET", "/", nil))

	if response.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", response.Code)
	}
}

func TestRecover_ErrAbortHandler_Repanics(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != http.ErrAbortHandler {
			t.Errorf("recovered %v, want http.ErrAbortHandler", recovered)
		}
	}()

	Recover(slog.Default())(panicking(http.ErrAbortHandler, false)).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
}
