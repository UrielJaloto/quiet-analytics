package middleware

import (
	"log/slog"
	"net/http"
	"runtime/debug"
)

func Recover(log *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			recorder := recordResponse(writer)
			defer func() {
				recovered := recover()
				if recovered == nil {
					return
				}
				if recovered == http.ErrAbortHandler {
					panic(recovered)
				}
				log.Error("panic", slog.Any("panic", recovered), slog.String("stack", string(debug.Stack())))
				if !recorder.wrote {
					http.Error(recorder, "internal error", http.StatusInternalServerError)
				}
			}()
			next.ServeHTTP(recorder, request)
		})
	}
}
