package statsapi

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/apikey"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
	apikeyservice "github.com/UrielJaloto/quiet-analytics/internal/services/apikey"
)

var _ KeyAuthenticator = (*apikeyservice.APIKeyService)(nil)

func TestKeyMiddleware_Cases(t *testing.T) {
	cases := []struct {
		name, header string
		err          error
		want         int
	}{
		{"no header", "", nil, 401},
		{"basic scheme", "Basic x", nil, 401},
		{"bearer without secret", "Bearer", nil, 401},
		{"double space", "Bearer  qa_x", nil, 401},
		{"lower case scheme", "bearer " + validSecret, nil, 200},
		{"invalid key", "Bearer qa_bad", apikey.ErrInvalidKey, 401},
		{"unknown key", "Bearer qa_gone", apikey.ErrKeyNotFound, 401},
		{"authenticator failure", "Bearer qa_x", errors.New("x"), 500},
	}
	for _, testCase := range cases {
		var principal site.Principal
		next := http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) { principal = teamPrincipal(request) })
		handler := requireKey(authenticatorStub{err: testCase.err}, slog.Default())(next)

		response := serve(handler, "/", testCase.header)

		if response.Code != testCase.want {
			t.Errorf("%s: status = %d, want %d", testCase.name, response.Code, testCase.want)
		}
		if testCase.want == 401 && response.Body.String() != `{"error":"missing or invalid api key"}` {
			t.Errorf("%s: body = %s", testCase.name, response.Body.String())
		}
		if testCase.want == 200 && principal != site.TeamPrincipal("t1") {
			t.Errorf("%s: principal = %+v, want team t1", testCase.name, principal)
		}
	}
}

func TestKeyPrincipal_Missing_IsZero(t *testing.T) {
	if got := keyIDOf(httptest.NewRequest("GET", "/", nil)); got != "" {
		t.Errorf("keyIDOf = %q, want empty", got)
	}
}
