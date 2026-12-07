package dashboard

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
	"github.com/UrielJaloto/quiet-analytics/internal/presentation/middleware"
)

var errUnexpected = errors.New("x")

func signupForm() url.Values {
	return url.Values{"email": {"ana@example.com"}, "password": {"secret-password-1"}}
}

func TestSignup_Success_SetsCookieAndRedirects(t *testing.T) {
	fixture := newAccountFixture()
	form := signupForm()
	form.Set("invitation", "inv-token")

	response := postForm(fixture.handler(), "/signup", form, false)

	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/sites" || !strings.Contains(response.Header().Get("Set-Cookie"), "quiet_session=new-token") {
		t.Errorf("POST /signup = %d %v", response.Code, response.Header())
	}
	if fixture.registrar.got.InvitationToken != "inv-token" {
		t.Errorf("registered %+v, want the invitation token passed", fixture.registrar.got)
	}
}

func TestSignup_Errors(t *testing.T) {
	cases := map[error]string{
		account.ErrEmailTaken:         "email already registered",
		account.ErrInvalidEmail:       "enter a valid email",
		account.ErrPasswordLength:     "password must have 10 to 128 characters",
		account.ErrRegistrationClosed: "registration closed",
		team.ErrInvitationNotFound:    "invitation not found",
	}
	for err, message := range cases {
		fixture := newAccountFixture()
		fixture.registrar.err = err

		response := postForm(fixture.handler(), "/signup", signupForm(), false)

		body := response.Body.String()
		if response.Code != http.StatusUnprocessableEntity || !strings.Contains(body, message) || strings.Contains(body, "secret-password-1") || !strings.Contains(body, `value="ana@example.com"`) {
			t.Errorf("%v: %d %s", err, response.Code, body)
		}
	}
}

func TestLogin_Success(t *testing.T) {
	response := postForm(newAccountFixture().handler(), "/login", signupForm(), false)

	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/sites" || !strings.Contains(response.Header().Get("Set-Cookie"), "quiet_session=new-token") {
		t.Errorf("POST /login = %d %v", response.Code, response.Header())
	}
}

func TestLogin_InvalidCredentials(t *testing.T) {
	fixture := newAccountFixture()
	fixture.signIn.signInErr = account.ErrInvalidCredentials

	response := postForm(fixture.handler(), "/login", signupForm(), false)

	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "invalid credentials") || strings.Contains(response.Body.String(), "secret-password-1") {
		t.Errorf("POST /login = %d %s", response.Code, response.Body.String())
	}
}

func TestLogin_RateLimited(t *testing.T) {
	for name, deny := range map[string]func(*Dependencies){
		"by email": func(dependencies *Dependencies) { dependencies.Accounts.LoginEmail = limiterStub{} },
		"by ip":    func(dependencies *Dependencies) { dependencies.Accounts.LoginIP = limiterStub{} },
	} {
		fixture := newAccountFixture()
		deny(&fixture.dependencies)

		response := postForm(fixture.handler(), "/login", signupForm(), false)

		if response.Code != http.StatusTooManyRequests || !strings.Contains(response.Body.String(), "too many attempts") || fixture.signIn.calls != 0 {
			t.Errorf("%s: %d, sign in calls %d", name, response.Code, fixture.signIn.calls)
		}
	}
}

func TestLogin_LimiterKeys(t *testing.T) {
	fixture := newAccountFixture()
	byEmail, byIP := &recordingLimiter{}, &recordingLimiter{}
	fixture.dependencies.Accounts.LoginEmail, fixture.dependencies.Accounts.LoginIP = byEmail, byIP

	handler := NewRouter(fixture.dependencies, Options{BaseURL: baseURL}, RouterMiddleware{Outer: []middleware.Middleware{middleware.ClientIP(nil)}})

	postForm(handler, "/login", url.Values{"email": {"  Ana@Example.COM "}, "password": {"x"}}, false)

	if len(byEmail.keys) != 1 || byEmail.keys[0] != "ana@example.com" || len(byIP.keys) != 1 || byIP.keys[0] != "192.0.2.1" {
		t.Errorf("limiter keys = %v / %v", byEmail.keys, byIP.keys)
	}
}

func TestLogout_ClearsCookie(t *testing.T) {
	fixture := newAccountFixture()

	response := postForm(fixture.handler(), "/logout", url.Values{}, true)

	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/login" || fixture.signIn.signedOut != sessionToken || !strings.Contains(response.Header().Get("Set-Cookie"), "Max-Age=0") {
		t.Errorf("POST /logout = %d %v, signed out %q", response.Code, response.Header(), fixture.signIn.signedOut)
	}
}

func TestForgot_AlwaysSamePage(t *testing.T) {
	var bodies []string
	for _, err := range []error{nil, errUnexpected} {
		fixture := newAccountFixture()
		fixture.dependencies.Accounts.Recovery = recoveryStub{err: err}

		response := postForm(fixture.handler(), "/forgot", url.Values{"email": {"ana@example.com"}}, false)

		if response.Code != http.StatusOK {
			t.Errorf("%v: status %d", err, response.Code)
		}
		bodies = append(bodies, response.Body.String())
	}
	if bodies[0] != bodies[1] || !strings.Contains(bodies[0], "a reset link is on its way") {
		t.Error("forgot page must not reveal whether the email exists")
	}
}

func TestReset_InvalidToken(t *testing.T) {
	fixture := newAccountFixture()
	fixture.passwords.resetErr = account.ErrResetTokenNotFound

	response := postForm(fixture.handler(), "/reset/tok", url.Values{"password": {"secret-password-1"}}, false)

	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "reset link is invalid or expired") {
		t.Errorf("POST /reset = %d %s", response.Code, response.Body.String())
	}
}

func TestReset_Success(t *testing.T) {
	response := postForm(newAccountFixture().handler(), "/reset/tok", url.Values{"password": {"secret-password-1"}}, false)

	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/login" {
		t.Errorf("POST /reset = %d %v", response.Code, response.Header())
	}
}

func TestAccountPassword_Success_SignsOut(t *testing.T) {
	fixture := newAccountFixture()

	response := postForm(fixture.handler(), "/account/password", url.Values{"current": {"old-password-1"}, "new": {"new-password-1"}}, true)

	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/login" || !strings.Contains(response.Header().Get("Set-Cookie"), "Max-Age=0") {
		t.Errorf("POST /account/password = %d %v", response.Code, response.Header())
	}
	if fixture.passwords.change.UserID != testViewer.UserID || fixture.passwords.change.Current != "old-password-1" || fixture.passwords.change.New != "new-password-1" {
		t.Errorf("change = %+v", fixture.passwords.change)
	}
}

func TestAccountPassword_WrongCurrent(t *testing.T) {
	fixture := newAccountFixture()
	fixture.passwords.changeErr = account.ErrInvalidCredentials

	response := postForm(fixture.handler(), "/account/password", url.Values{"current": {"old-password-1"}, "new": {"new-password-1"}}, true)

	if response.Code != http.StatusUnprocessableEntity || strings.Contains(response.Body.String(), "old-password-1") {
		t.Errorf("POST /account/password = %d %s", response.Code, response.Body.String())
	}
}

func TestAccountPages_Render(t *testing.T) {
	handler := newAccountFixture().handler()
	cases := map[string]string{"/signup": "Create an account", "/login": "Sign in", "/forgot": "Reset your password", "/reset/tok": `action="/reset/tok"`}
	for path, want := range cases {
		response := getPage(handler, path, false)

		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), want) {
			t.Errorf("GET %s = %d, want %q", path, response.Code, want)
		}
	}
	if response := getPage(handler, "/account", true); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), testViewer.Email) {
		t.Errorf("GET /account = %d", response.Code)
	}
}

func TestAccountPages_UnexpectedError_500(t *testing.T) {
	cases := map[string]struct {
		breakIt  func(*accountFixture)
		method   string
		path     string
		signedIn bool
	}{
		"register":        {func(fixture *accountFixture) { fixture.registrar.err = errUnexpected }, "POST", "/signup", false},
		"sign in after":   {func(fixture *accountFixture) { fixture.signIn.signInErr = errUnexpected }, "POST", "/signup", false},
		"login":           {func(fixture *accountFixture) { fixture.signIn.signInErr = errUnexpected }, "POST", "/login", false},
		"logout":          {func(fixture *accountFixture) { fixture.signIn.signOutErr = errUnexpected }, "POST", "/logout", true},
		"reset":           {func(fixture *accountFixture) { fixture.passwords.resetErr = errUnexpected }, "POST", "/reset/tok", false},
		"profile":         {func(fixture *accountFixture) { fixture.passwords.profileErr = errUnexpected }, "GET", "/account", true},
		"change password": {func(fixture *accountFixture) { fixture.passwords.changeErr = errUnexpected }, "POST", "/account/password", true},
		"find invitation": {func(fixture *accountFixture) { fixture.invitations.findErr = errUnexpected }, "GET", "/invite/tok", false},
		"accept":          {func(fixture *accountFixture) { fixture.invitations.acceptErr = errUnexpected }, "POST", "/invite/tok", true},
	}
	for name, testCase := range cases {
		fixture := newAccountFixture()
		testCase.breakIt(fixture)

		response := sendAs(fixture.handler(), testCase.method, testCase.path, testCase.signedIn)

		if response.Code != http.StatusInternalServerError || !strings.Contains(response.Body.String(), "something went wrong") {
			t.Errorf("%s: %d", name, response.Code)
		}
	}
}

func TestLogout_WithoutCookie_ClearsCookieWithoutSigningOut(t *testing.T) {
	fixture := newAccountFixture()
	controller := &AccountController{&Dashboard{dependencies: fixture.dependencies}}
	response := httptest.NewRecorder()

	controller.Logout(response, httptest.NewRequest(http.MethodPost, "/logout", nil))

	if response.Code != http.StatusSeeOther || fixture.signIn.signedOut != "" || !strings.Contains(response.Header().Get("Set-Cookie"), "Max-Age=0") {
		t.Errorf("POST /logout = %d %v, signed out %q", response.Code, response.Header(), fixture.signIn.signedOut)
	}
}
