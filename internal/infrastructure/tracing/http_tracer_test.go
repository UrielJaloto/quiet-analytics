package tracing

import (
	"net/http/httptest"
	"slices"
	"testing"

	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func recordingProvider() (*sdktrace.TracerProvider, *tracetest.InMemoryExporter) {
	exporter := tracetest.NewInMemoryExporter()
	return sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter)), exporter
}

func TestHTTPTracer_SpanNameAndStatus(t *testing.T) {
	provider, exporter := recordingProvider()
	request := httptest.NewRequest("GET", "/api/v1/stats/aggregate", nil)

	_, finish := NewHTTPTracer(provider).Start(request, "/api/v1/stats/aggregate")
	finish(503)

	spans := exporter.GetSpans()
	if len(spans) != 1 || spans[0].Name != "GET /api/v1/stats/aggregate" || spans[0].Status.Code != codes.Error {
		t.Fatalf("spans = %+v, want one errored GET /api/v1/stats/aggregate span", spans)
	}
	found := false
	for _, attribute := range spans[0].Attributes {
		found = found || (attribute.Key == "http.response.status_code" && attribute.Value.AsInt64() == 503)
	}
	if !found {
		t.Errorf("attributes = %v, want http.response.status_code 503", spans[0].Attributes)
	}
}

func TestHTTPTracer_StatusBoundary(t *testing.T) {
	cases := map[int]codes.Code{499: codes.Unset, 500: codes.Error}
	for status, want := range cases {
		provider, exporter := recordingProvider()

		_, finish := NewHTTPTracer(provider).Start(httptest.NewRequest("GET", "/", nil), "/")
		finish(status)

		if got := exporter.GetSpans()[0].Status.Code; got != want {
			t.Errorf("status %d span code = %v, want %v", status, got, want)
		}
	}
}

func TestHTTPTracer_ParentExtracted(t *testing.T) {
	provider, exporter := recordingProvider()
	request := httptest.NewRequest("GET", "/", nil)
	request.Header.Set("traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")

	_, finish := NewHTTPTracer(provider).Start(request, "/")
	finish(200)

	if got := exporter.GetSpans()[0].SpanContext.TraceID().String(); got != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Errorf("trace id = %s, want the traceparent's", got)
	}
}

func TestHTTPTracer_NoPersonalAttributes(t *testing.T) {
	provider, exporter := recordingProvider()
	request := httptest.NewRequest("GET", "/page?email=ana@example.com", nil)
	request.Header.Set("User-Agent", "Firefox")

	_, finish := NewHTTPTracer(provider).Start(request, "/page")
	finish(200)

	var keys []string
	for _, attribute := range exporter.GetSpans()[0].Attributes {
		keys = append(keys, string(attribute.Key))
	}
	slices.Sort(keys)
	if want := []string{"http.request.method", "http.response.status_code", "http.route"}; !slices.Equal(keys, want) {
		t.Errorf("attribute keys = %v, want %v", keys, want)
	}
}
