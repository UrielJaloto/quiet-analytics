package tracing

import (
	"context"
	"log/slog"
	"time"
)

const flushTimeout = 5 * time.Second

type Flusher struct {
	shutdown func(context.Context) error
	log      *slog.Logger
}

func NewFlusher(shutdown func(context.Context) error, log *slog.Logger) *Flusher {
	return &Flusher{shutdown: shutdown, log: log}
}

func (f *Flusher) Open(context.Context) error {
	return nil
}

func (f *Flusher) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), flushTimeout)
	defer cancel()
	if err := f.shutdown(ctx); err != nil {
		f.log.Warn("flush traces", slog.String("error", err.Error()))
	}
	return nil
}
