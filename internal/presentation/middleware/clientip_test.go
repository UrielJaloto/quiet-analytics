package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestClientIP_Cases(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	cases := []struct {
		name, remote string
		forwarded    []string
		want         string
	}{
		{"no header", "198.51.100.7:5000", nil, "198.51.100.7"},
		{"trusted proxy chain", "10.0.0.2:443", []string{"203.0.113.9, 10.0.0.3"}, "203.0.113.9"},
		{"header split across lines", "10.0.0.2:443", []string{"203.0.113.9", "10.0.0.3"}, "203.0.113.9"},
		{"untrusted remote ignores header", "198.51.100.7:5000", []string{"203.0.113.9"}, "198.51.100.7"},
		{"garbage header", "10.0.0.2:443", []string{"garbage"}, "10.0.0.2"},
		{"every entry trusted", "10.0.0.2:443", []string{"10.0.0.5, 10.0.0.3"}, "10.0.0.5"},
		{"mapped ipv4 remote", "[::ffff:198.51.100.7]:5000", nil, "198.51.100.7"},
	}
	for _, testCase := range cases {
		request := httptest.NewRequest("GET", "/", nil)
		request.RemoteAddr = testCase.remote
		for _, value := range testCase.forwarded {
			request.Header.Add("X-Forwarded-For", value)
		}
		var got netip.Addr

		ClientIP(trusted)(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) { got = ClientAddr(request.Context()) })).ServeHTTP(httptest.NewRecorder(), request)

		if got.String() != testCase.want {
			t.Errorf("%s: client = %s, want %s", testCase.name, got, testCase.want)
		}
	}
}

func TestClientAddr_Missing_IsZero(t *testing.T) {
	if addr := ClientAddr(context.Background()); addr.IsValid() {
		t.Errorf("ClientAddr = %s, want the zero address", addr)
	}
}
