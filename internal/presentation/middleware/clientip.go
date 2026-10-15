package middleware

import (
	"context"
	"net/http"
	"net/netip"
	"strings"
)

type clientAddrKey struct{}

func ClientIP(trusted []netip.Prefix) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			ctx := context.WithValue(request.Context(), clientAddrKey{}, clientAddress(request, trusted))
			next.ServeHTTP(writer, request.WithContext(ctx))
		})
	}
}

func ClientAddr(ctx context.Context) netip.Addr {
	addr, _ := ctx.Value(clientAddrKey{}).(netip.Addr)
	return addr
}

func clientAddress(request *http.Request, trusted []netip.Prefix) netip.Addr {
	connection, _ := netip.ParseAddrPort(request.RemoteAddr)
	remote := connection.Addr().Unmap()
	forwarded := strings.Join(request.Header.Values("X-Forwarded-For"), ",")
	if forwarded == "" || !isTrusted(remote, trusted) {
		return remote
	}
	chain, parsed := parseForwarded(forwarded)
	if !parsed {
		return remote
	}
	for index := len(chain) - 1; index >= 0; index-- {
		if !isTrusted(chain[index], trusted) {
			return chain[index]
		}
	}
	return chain[0]
}

func parseForwarded(header string) ([]netip.Addr, bool) {
	entries := strings.Split(header, ",")
	chain := make([]netip.Addr, 0, len(entries))
	for _, entry := range entries {
		addr, err := netip.ParseAddr(strings.TrimSpace(entry))
		if err != nil {
			return nil, false
		}
		chain = append(chain, addr.Unmap())
	}
	return chain, true
}

func isTrusted(addr netip.Addr, trusted []netip.Prefix) bool {
	for _, prefix := range trusted {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}
