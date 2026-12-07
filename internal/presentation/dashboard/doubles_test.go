package dashboard

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/services/auth"
)

const (
	sessionToken = "session-token"
	csrfToken    = "csrf-token"
	baseURL      = "https://q.example"
)

var testViewer = auth.Viewer{UserID: "u1", Email: "ana@example.com", CSRF: csrfToken}

type authenticatorStub struct {
	viewer auth.Viewer
	err    error
}

func (a authenticatorStub) Authenticate(_ context.Context, token string) (auth.Viewer, error) {
	if a.err != nil {
		return auth.Viewer{}, a.err
	}
	if token != sessionToken {
		return auth.Viewer{}, context.Canceled
	}
	return a.viewer, nil
}

type pingerStub struct {
	err   error
	delay time.Duration
}

func (p pingerStub) Ping(context.Context) error {
	time.Sleep(p.delay)
	return p.err
}

func signedInDependencies() Dependencies {
	return Dependencies{Accounts: Accounts{Authenticator: authenticatorStub{viewer: testViewer}}, Operations: Operations{Stats: http.NotFoundHandler()}}
}

func newTestHandler(dependencies Dependencies) http.Handler {
	return NewRouter(dependencies, Options{BaseURL: baseURL, CollectorURL: "https://c.example"}, RouterMiddleware{})
}

type request struct {
	method   string
	path     string
	form     url.Values
	signedIn bool
	headers  map[string]string
}

func (r request) send(handler http.Handler) *httptest.ResponseRecorder {
	var body *strings.Reader
	if r.form != nil {
		body = strings.NewReader(r.form.Encode())
	} else {
		body = strings.NewReader("")
	}
	built := httptest.NewRequest(r.method, r.path, body)
	if r.form != nil {
		built.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if r.signedIn {
		built.AddCookie(&http.Cookie{Name: sessionCookie, Value: sessionToken})
	}
	for name, value := range r.headers {
		built.Header.Set(name, value)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, built)
	return response
}

func getPage(handler http.Handler, path string, signedIn bool) *httptest.ResponseRecorder {
	return request{method: "GET", path: path, signedIn: signedIn}.send(handler)
}

func postForm(handler http.Handler, path string, form url.Values, signedIn bool) *httptest.ResponseRecorder {
	if signedIn {
		form.Set(csrfField, csrfToken)
	}
	return request{method: "POST", path: path, form: form, signedIn: signedIn}.send(handler)
}

func sendAs(handler http.Handler, method, path string, signedIn bool) *httptest.ResponseRecorder {
	if method == http.MethodPost {
		return postForm(handler, path, url.Values{}, signedIn)
	}
	return getPage(handler, path, signedIn)
}
