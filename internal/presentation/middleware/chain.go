package middleware

import (
	"net/http"
	"strings"
)

const unmatchedRoute = "unmatched"

type Middleware func(http.Handler) http.Handler

type Routed func(route func(*http.Request) string) Middleware

func Bind(route func(*http.Request) string, routed ...Routed) []Middleware {
	bound := make([]Middleware, len(routed))
	for index, item := range routed {
		bound[index] = item(route)
	}
	return bound
}

func Chain(handler http.Handler, middlewares ...Middleware) http.Handler {
	for index := len(middlewares) - 1; index >= 0; index-- {
		handler = middlewares[index](handler)
	}
	return handler
}

func Route(mux *http.ServeMux, request *http.Request) string {
	_, pattern := mux.Handler(request)
	if pattern == "" {
		return unmatchedRoute
	}
	if _, path, hasMethod := strings.Cut(pattern, " "); hasMethod {
		return path
	}
	return pattern
}
