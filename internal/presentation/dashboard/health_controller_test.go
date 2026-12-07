package dashboard

import (
	"errors"
	"net/http"
	"testing"
	"time"
)

func TestHealthz(t *testing.T) {
	response := getPage(newTestHandler(signedInDependencies()), "/healthz", false)

	if response.Code != http.StatusOK || response.Body.String() != `{"status":"ok"}` {
		t.Errorf("GET /healthz = %d %s", response.Code, response.Body.String())
	}
}

func TestReadyz(t *testing.T) {
	cases := []struct {
		name    string
		pingers []Pinger
		want    int
		body    string
	}{
		{"all ok", []Pinger{pingerStub{}, pingerStub{}}, 200, `{"status":"ok"}`},
		{"one failing", []Pinger{pingerStub{}, pingerStub{err: errors.New("down")}}, 503, `{"status":"unavailable"}`},
		{"one blocking", []Pinger{pingerStub{}, pingerStub{delay: 3 * time.Second}}, 503, `{"status":"unavailable"}`},
	}
	for _, testCase := range cases {
		dependencies := signedInDependencies()
		dependencies.Operations.Pingers = testCase.pingers
		started := time.Now()

		response := getPage(newTestHandler(dependencies), "/readyz", false)

		if response.Code != testCase.want || response.Body.String() != testCase.body || time.Since(started) > 2500*time.Millisecond {
			t.Errorf("%s: %d %s after %s, want %d %s within 2.5s", testCase.name, response.Code, response.Body.String(), time.Since(started), testCase.want, testCase.body)
		}
	}
}
