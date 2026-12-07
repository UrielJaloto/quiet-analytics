package middleware

import (
	"log/slog"
	"net/http"
	"time"
)

type Clock interface {
	Now() time.Time
}

type RequestRecorder interface {
	Record(server, route string, status int, duration time.Duration)
}

type RequestTracer interface {
	Start(request *http.Request, route string) (*http.Request, func(status int))
}

type Observation struct {
	Server   string
	Log      *slog.Logger
	Recorder RequestRecorder
	Tracer   RequestTracer
	Clock    Clock
}

func (o Observation) LogRequests(route func(*http.Request) string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			started := o.Clock.Now()
			recorder := recordResponse(writer)
			next.ServeHTTP(recorder, request)
			o.Log.Info("request",
				slog.String("server", o.Server),
				slog.String("method", request.Method),
				slog.String("route", route(request)),
				slog.Int("status", recorder.status),
				slog.Int64("duration_ms", o.Clock.Now().Sub(started).Milliseconds()),
				slog.Int("bytes", recorder.bytes),
			)
		})
	}
}

func (o Observation) RecordRequests(route func(*http.Request) string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			pattern := route(request)
			traced, finish := o.Tracer.Start(request, pattern)
			recorder := recordResponse(writer)
			started := o.Clock.Now()
			next.ServeHTTP(recorder, traced)
			o.Recorder.Record(o.Server, pattern, recorder.status, o.Clock.Now().Sub(started))
			finish(recorder.status)
		})
	}
}
