package tracing

import (
	"context"
	"strings"
	"testing"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

func TestNewProvider_EmptyEndpoint_Noop(t *testing.T) {
	provider, shutdown, err := NewProvider(context.Background(), "", 1, "test")

	if _, isNoop := provider.(noop.TracerProvider); !isNoop || err != nil || shutdown(context.Background()) != nil {
		t.Errorf("NewProvider = %T, %v; want a no-op provider and a nil shutdown", provider, err)
	}
}

func TestNewProvider_Endpoint_SDK(t *testing.T) {
	provider, shutdown, err := NewProvider(context.Background(), "http://127.0.0.1:4318", 0.5, "test")
	if _, isSDK := provider.(*sdktrace.TracerProvider); !isSDK || err != nil {
		t.Fatalf("NewProvider = %T, %v; want the SDK provider", provider, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	started := time.Now()
	shutdown(ctx)

	if elapsed := time.Since(started); elapsed > time.Second {
		t.Errorf("shutdown took %s, want it to return quickly", elapsed)
	}
}

func TestNewProvider_BadEndpoint(t *testing.T) {
	_, _, err := NewProvider(context.Background(), "://bad", 1, "test")

	if err == nil || !strings.HasPrefix(err.Error(), "create otlp exporter: ") {
		t.Errorf("NewProvider = %v, want a create otlp exporter error", err)
	}
}
