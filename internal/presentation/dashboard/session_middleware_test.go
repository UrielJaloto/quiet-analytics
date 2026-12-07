package dashboard

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
	"github.com/UrielJaloto/quiet-analytics/internal/services/auth"
)

func probeDashboard(dependencies Dependencies) (*Dashboard, *auth.Viewer) {
	dashboard := &Dashboard{renderer: mustParsePages(templateFiles, discardLog()), dependencies: dependencies, options: Options{BaseURL: baseURL}, baseHost: "q.example", log: discardLog()}
	return dashboard, &auth.Viewer{}
}

func capturing(seen *auth.Viewer, signedIn *bool) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		viewer, found := viewerFrom(request.Context())
		*seen, *signedIn = viewer, found
		writer.WriteHeader(http.StatusNoContent)
	})
}

func TestSession_ValidCookie_SetsViewer(t *testing.T) {
	dashboard, seen := probeDashboard(signedInDependencies())
	var signedIn bool

	getPage(dashboard.session(capturing(seen, &signedIn)), "/", true)

	if !signedIn || *seen != testViewer {
		t.Errorf("viewer = %+v %v, want %+v", *seen, signedIn, testViewer)
	}
}

func TestSession_NoCookie_Anonymous(t *testing.T) {
	dashboard, seen := probeDashboard(signedInDependencies())
	var signedIn bool

	getPage(dashboard.session(capturing(seen, &signedIn)), "/", false)

	if signedIn {
		t.Error("request without a cookie should be anonymous")
	}
}

func TestSession_Unknown_ClearsCookie(t *testing.T) {
	dashboard, seen := probeDashboard(Dependencies{Accounts: Accounts{Authenticator: authenticatorStub{err: account.ErrSessionNotFound}}})
	var signedIn bool

	response := getPage(dashboard.session(capturing(seen, &signedIn)), "/", true)

	cookie := response.Header().Get("Set-Cookie")
	if !strings.Contains(cookie, "quiet_session=;") || !strings.Contains(cookie, "Max-Age=0") || signedIn || response.Code != http.StatusNoContent {
		t.Errorf("Set-Cookie = %q, signed in %v, status %d; want a cleared cookie and an anonymous request", cookie, signedIn, response.Code)
	}
}

func TestSession_AuthError_500(t *testing.T) {
	dashboard, seen := probeDashboard(Dependencies{Accounts: Accounts{Authenticator: authenticatorStub{err: errors.New("x")}}})
	var signedIn bool

	if response := getPage(dashboard.session(capturing(seen, &signedIn)), "/", true); response.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", response.Code)
	}
}

func TestRequireViewer_Anonymous_Redirect(t *testing.T) {
	handler := requireViewer(func(writer http.ResponseWriter, _ *http.Request) { writer.WriteHeader(http.StatusTeapot) })

	response := getPage(handler, "/sites", false)

	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/login" {
		t.Errorf("response = %d %s, want 303 /login", response.Code, response.Header().Get("Location"))
	}
}

func TestRequireViewer_SignedIn_Passes(t *testing.T) {
	dashboard, _ := probeDashboard(signedInDependencies())
	handler := dashboard.session(requireViewer(func(writer http.ResponseWriter, _ *http.Request) { writer.WriteHeader(http.StatusTeapot) }))

	if response := getPage(handler, "/sites", true); response.Code != http.StatusTeapot {
		t.Errorf("status = %d, want the wrapped handler", response.Code)
	}
}

func TestSetSessionCookie_Attributes(t *testing.T) {
	for _, secure := range []bool{true, false} {
		response := httptest.NewRecorder()

		Options{SecureCookies: secure}.setSessionCookie(response, "tok", time.Now().Add(time.Hour))

		cookie := response.Header().Get("Set-Cookie")
		for _, attribute := range []string{"quiet_session=tok", "Path=/", "Max-Age=2592000", "HttpOnly", "SameSite=Lax"} {
			if !strings.Contains(cookie, attribute) {
				t.Errorf("cookie %q lacks %s", cookie, attribute)
			}
		}
		if strings.Contains(cookie, "Secure") != secure {
			t.Errorf("cookie %q: Secure present = %v, want %v", cookie, !secure, secure)
		}
	}
}

func TestCSRF_MissingOrWrong_403(t *testing.T) {
	dashboard, _ := probeDashboard(signedInDependencies())
	handler := dashboard.session(dashboard.csrf(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) { writer.WriteHeader(http.StatusNoContent) })))
	cases := map[string]int{"": http.StatusForbidden, "wrong": http.StatusForbidden, csrfToken: http.StatusNoContent}
	for token, want := range cases {
		form := url.Values{}
		if token != "" {
			form.Set(csrfField, token)
		}

		response := request{method: "POST", path: "/logout", form: form, signedIn: true}.send(handler)

		if response.Code != want {
			t.Errorf("token %q: status = %d, want %d", token, response.Code, want)
		}
		if want == http.StatusForbidden && !strings.Contains(response.Body.String(), "invalid form token") {
			t.Errorf("token %q: body lacks the message", token)
		}
	}
}

func TestAnonymousPost_Origins(t *testing.T) {
	dashboard, _ := probeDashboard(signedInDependencies())
	handler := dashboard.csrf(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) { writer.WriteHeader(http.StatusNoContent) }))
	cases := []struct {
		headers map[string]string
		want    int
	}{
		{map[string]string{"Origin": "https://evil.example"}, http.StatusForbidden},
		{map[string]string{"Referer": "https://evil.example/login"}, http.StatusForbidden},
		{map[string]string{"Origin": "://bad"}, http.StatusForbidden},
		{map[string]string{"Origin": "https://q.example"}, http.StatusNoContent},
		{map[string]string{"Referer": "https://q.example/login"}, http.StatusNoContent},
		{nil, http.StatusNoContent},
	}
	for _, testCase := range cases {
		response := request{method: "POST", path: "/login", form: url.Values{}, headers: testCase.headers}.send(handler)

		if response.Code != testCase.want {
			t.Errorf("%v: status = %d, want %d", testCase.headers, response.Code, testCase.want)
		}
	}
}

func TestParseHost(t *testing.T) {
	if parseHost("https://q.example/x") != "q.example" || parseHost("://bad") != "" {
		t.Error("parseHost should return the host, or nothing for a bad URL")
	}
}

func TestFormLimit(t *testing.T) {
	dashboard, _ := probeDashboard(signedInDependencies())
	handler := dashboard.formLimit(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.PostFormValue("name") == "" && request.Method == http.MethodPost {
			writer.WriteHeader(http.StatusTeapot)
			return
		}
		writer.WriteHeader(http.StatusNoContent)
	}))
	cases := []struct {
		name   string
		method string
		body   string
		want   int
		says   string
	}{
		{"get passes", http.MethodGet, "", http.StatusNoContent, ""},
		{"form at the limit", http.MethodPost, "name=" + strings.Repeat("a", formBodyLimit-len("name=")), http.StatusNoContent, ""},
		{"form over the limit", http.MethodPost, "name=" + strings.Repeat("a", formBodyLimit), http.StatusRequestEntityTooLarge, "form too large"},
		{"malformed form", http.MethodPost, "name=%zz", http.StatusBadRequest, "invalid form"},
	}
	for _, testCase := range cases {
		request := httptest.NewRequest(testCase.method, "/sites/new", strings.NewReader(testCase.body))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		writer := httptest.NewRecorder()

		handler.ServeHTTP(writer, request)

		if writer.Code != testCase.want || !strings.Contains(writer.Body.String(), testCase.says) {
			t.Errorf("%s: status %d, want %d with %q", testCase.name, writer.Code, testCase.want, testCase.says)
		}
	}
}
