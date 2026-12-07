package httpserver

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

const (
	readHeaderTimeout  = 5 * time.Second
	readTimeout        = 10 * time.Second
	writeTimeout       = 30 * time.Second
	idleTimeout        = 120 * time.Second
	maximumHeaderBytes = 16 << 10
)

func NewServer(addr string, handler http.Handler, log *slog.Logger) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maximumHeaderBytes,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
}

func NewTask(server *http.Server, shutdown time.Duration) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		served := make(chan error, 1)
		go func() { served <- server.ListenAndServe() }()
		select {
		case err := <-served:
			return fmt.Errorf("serve %s: %w", server.Addr, err)
		case <-ctx.Done():
		}
		drainCtx, cancel := context.WithTimeout(context.Background(), shutdown)
		defer cancel()
		if err := server.Shutdown(drainCtx); err != nil {
			return fmt.Errorf("shutdown %s: %w", server.Addr, err)
		}
		<-served
		return nil
	}
}
