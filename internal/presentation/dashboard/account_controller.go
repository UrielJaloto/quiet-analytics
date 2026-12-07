package dashboard

import (
	"context"
	"net/http"
	"strings"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
	"github.com/UrielJaloto/quiet-analytics/internal/presentation/middleware"
	accountservice "github.com/UrielJaloto/quiet-analytics/internal/services/account"
	"github.com/UrielJaloto/quiet-analytics/internal/services/auth"
	"github.com/UrielJaloto/quiet-analytics/internal/services/registration"
)

const (
	signupPage  = "signup.html"
	loginPage   = "login.html"
	forgotPage  = "forgot.html"
	resetPage   = "reset.html"
	accountPage = "account.html"

	messageTooManyAttempts = "too many attempts"
	messageResetRequested  = "If an account exists for that email, a reset link is on its way."
)

type Registrar interface {
	Register(ctx context.Context, in registration.SignUp) (registration.Account, error)
}

type SignInService interface {
	SignIn(ctx context.Context, in auth.Credentials) (auth.SignedIn, error)
	SignOut(ctx context.Context, sessionToken string) error
}

type Recovery interface {
	RequestReset(ctx context.Context, email string) error
}

type Passwords interface {
	Profile(ctx context.Context, userID string) (accountservice.Profile, error)
	ChangePassword(ctx context.Context, in accountservice.PasswordChange) error
	ResetPassword(ctx context.Context, in accountservice.PasswordReset) error
}

type formView struct {
	Email      string
	Token      string
	Notice     string
	Invitation string
}

var accountMessages = formMessages{
	{account.ErrEmailTaken, "email already registered"},
	{account.ErrInvalidEmail, "enter a valid email"},
	{account.ErrPasswordLength, "password must have 10 to 128 characters"},
	{account.ErrRegistrationClosed, "registration closed"},
	{team.ErrInvitationNotFound, "invitation not found"},
	{account.ErrInvalidCredentials, "invalid credentials"},
	{account.ErrResetTokenNotFound, "reset link is invalid or expired"},
}

type AccountController struct {
	*Dashboard
}

func (c *AccountController) SignupForm(writer http.ResponseWriter, request *http.Request) {
	c.render(writer, request, page{name: signupPage, status: http.StatusOK, data: formView{}})
}

func (c *AccountController) Signup(writer http.ResponseWriter, request *http.Request) {
	in := registration.SignUp{Email: request.PostFormValue("email"), Password: request.PostFormValue("password"), InvitationToken: request.PostFormValue("invitation")}
	view := formView{Email: in.Email, Invitation: in.InvitationToken}
	if _, err := c.dependencies.Accounts.Registrar.Register(request.Context(), in); err != nil {
		c.presentFormError(writer, request, formFailure{page: signupPage, data: view, messages: accountMessages, err: err})
		return
	}
	signedIn, err := c.dependencies.Accounts.SignIn.SignIn(request.Context(), auth.Credentials{Email: in.Email, Password: in.Password})
	if err != nil {
		c.presentError(writer, request, err)
		return
	}
	c.options.setSessionCookie(writer, signedIn.Token, signedIn.ExpiresAt)
	http.Redirect(writer, request, "/sites", http.StatusSeeOther)
}

func (c *AccountController) LoginForm(writer http.ResponseWriter, request *http.Request) {
	c.render(writer, request, page{name: loginPage, status: http.StatusOK, data: formView{}})
}

func (c *AccountController) Login(writer http.ResponseWriter, request *http.Request) {
	credentials := auth.Credentials{Email: request.PostFormValue("email"), Password: request.PostFormValue("password")}
	view := formView{Email: credentials.Email}
	if !c.allowLogin(request, credentials.Email) {
		c.render(writer, request, page{name: loginPage, status: http.StatusTooManyRequests, data: view, message: messageTooManyAttempts})
		return
	}
	signedIn, err := c.dependencies.Accounts.SignIn.SignIn(request.Context(), credentials)
	if err != nil {
		c.presentFormError(writer, request, formFailure{page: loginPage, data: view, messages: accountMessages, err: err})
		return
	}
	c.options.setSessionCookie(writer, signedIn.Token, signedIn.ExpiresAt)
	http.Redirect(writer, request, "/sites", http.StatusSeeOther)
}

func (c *AccountController) allowLogin(request *http.Request, email string) bool {
	byEmail, _ := c.dependencies.Accounts.LoginEmail.Allow(strings.ToLower(strings.TrimSpace(email)))
	if !byEmail {
		return false
	}
	byIP, _ := c.dependencies.Accounts.LoginIP.Allow(middleware.ClientAddr(request.Context()).String())
	return byIP
}

func (c *AccountController) Logout(writer http.ResponseWriter, request *http.Request) {
	if cookie, err := request.Cookie(sessionCookie); err == nil {
		if err := c.dependencies.Accounts.SignIn.SignOut(request.Context(), cookie.Value); err != nil {
			c.presentError(writer, request, err)
			return
		}
	}
	c.options.clearSessionCookie(writer)
	http.Redirect(writer, request, "/login", http.StatusSeeOther)
}

func (c *AccountController) ForgotForm(writer http.ResponseWriter, request *http.Request) {
	c.render(writer, request, page{name: forgotPage, status: http.StatusOK, data: formView{}})
}

func (c *AccountController) Forgot(writer http.ResponseWriter, request *http.Request) {
	if err := c.dependencies.Accounts.Recovery.RequestReset(request.Context(), request.PostFormValue("email")); err != nil {
		c.log.Error("request password reset", "error", err.Error())
	}
	c.render(writer, request, page{name: forgotPage, status: http.StatusOK, data: formView{Notice: messageResetRequested}})
}

func (c *AccountController) ResetForm(writer http.ResponseWriter, request *http.Request) {
	c.render(writer, request, page{name: resetPage, status: http.StatusOK, data: formView{Token: request.PathValue("token")}})
}

func (c *AccountController) Reset(writer http.ResponseWriter, request *http.Request) {
	in := accountservice.PasswordReset{Token: request.PathValue("token"), Password: request.PostFormValue("password")}
	if err := c.dependencies.Accounts.Passwords.ResetPassword(request.Context(), in); err != nil {
		c.presentFormError(writer, request, formFailure{page: resetPage, data: formView{Token: in.Token}, messages: accountMessages, err: err})
		return
	}
	http.Redirect(writer, request, "/login", http.StatusSeeOther)
}

func (c *AccountController) Show(writer http.ResponseWriter, request *http.Request) {
	viewer, _ := viewerFrom(request.Context())
	profile, err := c.dependencies.Accounts.Passwords.Profile(request.Context(), viewer.UserID)
	if err != nil {
		c.presentError(writer, request, err)
		return
	}
	c.render(writer, request, page{name: accountPage, status: http.StatusOK, data: formView{Email: profile.Email}})
}

func (c *AccountController) ChangePassword(writer http.ResponseWriter, request *http.Request) {
	viewer, _ := viewerFrom(request.Context())
	change := accountservice.PasswordChange{UserID: viewer.UserID, Current: request.PostFormValue("current"), New: request.PostFormValue("new")}
	if err := c.dependencies.Accounts.Passwords.ChangePassword(request.Context(), change); err != nil {
		c.presentFormError(writer, request, formFailure{page: accountPage, data: formView{Email: viewer.Email}, messages: accountMessages, err: err})
		return
	}
	c.options.clearSessionCookie(writer)
	http.Redirect(writer, request, "/login", http.StatusSeeOther)
}
