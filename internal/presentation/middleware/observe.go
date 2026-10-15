package middleware

import (
	"net/http"
	"time"
)

type RequestRecorder interface {
	Record(server, route string, status int, d time.Duration)
}

type RequestTracer interface {
	Start(r *http.Request, route string) (*http.Request, func(status int))
}

func Observe(server string, rec RequestRecorder, tr RequestTracer, route func(*http.Request) string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			pattern := route(r)
			traced, finish := tr.Start(r, pattern)
			recorder := record(w)
			started := time.Now()
			next.ServeHTTP(recorder, traced)
			rec.Record(server, pattern, recorder.status, time.Since(started))
			finish(recorder.status)
		})
	}
}
