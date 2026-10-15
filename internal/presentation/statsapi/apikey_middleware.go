package statsapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/apikey"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
	apikeyservice "github.com/UrielJaloto/quiet-analytics/internal/services/apikey"
)

const bearerScheme = "bearer"

type KeyAuthenticator interface {
	Authenticate(ctx context.Context, secret string) (apikeyservice.KeyPrincipal, error)
}

type keyPrincipalKey struct{}

func requireKey(keys KeyAuthenticator, log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			secret, found := bearerSecret(request.Header.Get("Authorization"))
			if !found {
				writeError(writer, http.StatusUnauthorized, messageInvalidKey)
				return
			}
			principal, err := keys.Authenticate(request.Context(), secret)
			if err != nil {
				presentKeyError(writer, log, err)
				return
			}
			next.ServeHTTP(writer, request.WithContext(context.WithValue(request.Context(), keyPrincipalKey{}, principal)))
		})
	}
}

func bearerSecret(header string) (string, bool) {
	scheme, secret, found := strings.Cut(header, " ")
	if !found || !strings.EqualFold(scheme, bearerScheme) || secret == "" || strings.Contains(secret, " ") {
		return "", false
	}
	return secret, true
}

func presentKeyError(writer http.ResponseWriter, log *slog.Logger, err error) {
	if errors.Is(err, apikey.ErrInvalidKey) || errors.Is(err, apikey.ErrKeyNotFound) {
		writeError(writer, http.StatusUnauthorized, messageInvalidKey)
		return
	}
	writeUnexpected(writer, log, err)
}

func keyPrincipal(ctx context.Context) apikeyservice.KeyPrincipal {
	principal, _ := ctx.Value(keyPrincipalKey{}).(apikeyservice.KeyPrincipal)
	return principal
}

func teamPrincipal(request *http.Request) site.Principal {
	return site.TeamPrincipal(keyPrincipal(request.Context()).TeamID)
}

func keyIDOf(request *http.Request) string {
	return keyPrincipal(request.Context()).KeyID
}
