package tracing

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

func TestFlusher_LogsAFailedFlush(t *testing.T) {
	var output bytes.Buffer
	flusher := NewFlusher(func(context.Context) error { return errors.New("exporter down") }, slog.New(slog.NewJSONHandler(&output, nil)))

	openErr, closeErr := flusher.Open(context.Background()), flusher.Close()

	if openErr != nil || closeErr != nil || !strings.Contains(output.String(), `"msg":"flush traces","error":"exporter down"`) {
		t.Errorf("Open = %v, Close = %v, log %s; want nil, nil and a flush traces warning", openErr, closeErr, output.String())
	}
}

func TestFlusher_SuccessfulFlush_LogsNothing(t *testing.T) {
	var output bytes.Buffer
	flusher := NewFlusher(func(context.Context) error { return nil }, slog.New(slog.NewJSONHandler(&output, nil)))

	if err := flusher.Close(); err != nil || output.Len() != 0 {
		t.Errorf("Close = %v, log %q; want nil and nothing logged", err, output.String())
	}
}
