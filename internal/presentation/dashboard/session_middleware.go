package dashboard

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
	"github.com/UrielJaloto/quiet-analytics/internal/services/auth"
)

const (
	sessionCookie       = "quiet_session"
	sessionLifetime     = 30 * 24 * 60 * 60
	csrfField           = "csrf_token"
	messageInvalidCSRF  = "invalid form token"
	messageFormTooLarge = "form too large"
	messageInvalidForm  = "invalid form"
	formBodyLimit       = 64 << 10
)

type Authenticator interface {
	Authenticate(ctx context.Context, sessionToken string) (auth.Viewer, error)
}

type viewerKey struct{}

func viewerFrom(ctx context.Context) (auth.Viewer, bool) {
	viewer, found := ctx.Value(viewerKey{}).(auth.Viewer)
	return viewer, found
}

func (d *Dashboard) session(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		cookie, err := request.Cookie(sessionCookie)
		if err != nil {
			next.ServeHTTP(writer, request)
			return
		}
		viewer, err := d.dependencies.Accounts.Authenticator.Authenticate(request.Context(), cookie.Value)
		if errors.Is(err, account.ErrSessionNotFound) {
			d.options.clearSessionCookie(writer)
			next.ServeHTTP(writer, request)
			return
		}
		if err != nil {
			d.presentError(writer, request, err)
			return
		}
		next.ServeHTTP(writer, request.WithContext(context.WithValue(request.Context(), viewerKey{}, viewer)))
	})
}

func (d *Dashboard) formLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost {
			next.ServeHTTP(writer, request)
			return
		}
		request.Body = http.MaxBytesReader(writer, request.Body, formBodyLimit)
		if err := request.ParseForm(); err != nil {
			if tooLarge := new(http.MaxBytesError); errors.As(err, &tooLarge) {
				d.render(writer, request, page{name: errorPage, status: http.StatusRequestEntityTooLarge, data: messageFormTooLarge})
				return
			}
			d.render(writer, request, page{name: errorPage, status: http.StatusBadRequest, data: messageInvalidForm})
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func (d *Dashboard) csrf(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodPost && !d.trustedForm(request) {
			d.render(writer, request, page{name: errorPage, status: http.StatusForbidden, data: messageInvalidCSRF})
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func (d *Dashboard) trustedForm(request *http.Request) bool {
	if viewer, signedIn := viewerFrom(request.Context()); signedIn {
		return subtle.ConstantTimeCompare([]byte(request.PostFormValue(csrfField)), []byte(viewer.CSRF)) == 1
	}
	return d.sameOrigin(request)
}

func (d *Dashboard) sameOrigin(request *http.Request) bool {
	source := request.Header.Get("Origin")
	if source == "" {
		source = request.Header.Get("Referer")
	}
	if source == "" {
		return true
	}
	parsed, err := url.Parse(source)
	return err == nil && parsed.Host == d.baseHost
}

func requireViewer(next http.HandlerFunc) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		if _, signedIn := viewerFrom(request.Context()); !signedIn {
			http.Redirect(writer, request, "/login", http.StatusSeeOther)
			return
		}
		next(writer, request)
	}
}

func (o Options) setSessionCookie(writer http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(writer, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", Expires: expires, MaxAge: sessionLifetime,
		HttpOnly: true, Secure: o.SecureCookies, SameSite: http.SameSiteLaxMode,
	})
}

func (o Options) clearSessionCookie(writer http.ResponseWriter) {
	http.SetCookie(writer, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: o.SecureCookies, SameSite: http.SameSiteLaxMode,
	})
}
