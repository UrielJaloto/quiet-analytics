package middleware

import (
	"math"
	"net/http"
	"strconv"
	"time"
)

const rateLimitedBody = `{"error":"rate limit exceeded"}`

type Limiter interface {
	Allow(key string) (bool, time.Duration)
}

func BodyLimit(limit int64) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			request.Body = http.MaxBytesReader(writer, request.Body, limit)
			next.ServeHTTP(writer, request)
		})
	}
}

func RateLimit(limiter Limiter, key func(*http.Request) string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			allowed, retryAfter := limiter.Allow(key(request))
			if allowed {
				next.ServeHTTP(writer, request)
				return
			}
			writer.Header().Set("Content-Type", "application/json")
			writer.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(retryAfter.Seconds()))))
			writer.WriteHeader(http.StatusTooManyRequests)
			writer.Write([]byte(rateLimitedBody))
		})
	}
}
