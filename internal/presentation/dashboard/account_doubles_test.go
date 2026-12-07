package dashboard

import (
	"context"
	"net/http"
	"time"

	accountservice "github.com/UrielJaloto/quiet-analytics/internal/services/account"
	"github.com/UrielJaloto/quiet-analytics/internal/services/auth"
	"github.com/UrielJaloto/quiet-analytics/internal/services/invitation"
	"github.com/UrielJaloto/quiet-analytics/internal/services/registration"
)

type registrarStub struct {
	err error
	got registration.SignUp
}

func (r *registrarStub) Register(_ context.Context, in registration.SignUp) (registration.Account, error) {
	r.got = in
	return registration.Account{UserID: "u1", Email: in.Email}, r.err
}

type signInStub struct {
	signInErr  error
	signOutErr error
	calls      int
	signedOut  string
}

func (s *signInStub) SignIn(context.Context, auth.Credentials) (auth.SignedIn, error) {
	s.calls++
	if s.signInErr != nil {
		return auth.SignedIn{}, s.signInErr
	}
	return auth.SignedIn{Token: "new-token", ExpiresAt: time.Now().Add(time.Hour)}, nil
}

func (s *signInStub) SignOut(_ context.Context, token string) error {
	s.signedOut = token
	return s.signOutErr
}

type recoveryStub struct{ err error }

func (r recoveryStub) RequestReset(context.Context, string) error { return r.err }

type passwordsStub struct {
	profileErr error
	changeErr  error
	resetErr   error
	change     accountservice.PasswordChange
}

func (p *passwordsStub) Profile(_ context.Context, userID string) (accountservice.Profile, error) {
	return accountservice.Profile{UserID: userID, Email: testViewer.Email}, p.profileErr
}

func (p *passwordsStub) ChangePassword(_ context.Context, in accountservice.PasswordChange) error {
	p.change = in
	return p.changeErr
}

func (p *passwordsStub) ResetPassword(context.Context, accountservice.PasswordReset) error {
	return p.resetErr
}

type invitationsStub struct {
	findErr   error
	acceptErr error
	accepted  invitation.Acceptance
}

func (i *invitationsStub) Find(context.Context, string) (invitation.InvitationView, error) {
	return invitation.InvitationView{TeamName: "Acme", Email: "bia@example.com", Role: "viewer"}, i.findErr
}

func (i *invitationsStub) Accept(_ context.Context, in invitation.Acceptance) error {
	i.accepted = in
	return i.acceptErr
}

type limiterStub struct{ allowed bool }

func (l limiterStub) Allow(string) (bool, time.Duration) { return l.allowed, time.Minute }

type recordingLimiter struct{ keys []string }

func (l *recordingLimiter) Allow(key string) (bool, time.Duration) {
	l.keys = append(l.keys, key)
	return true, 0
}

type accountFixture struct {
	registrar    *registrarStub
	signIn       *signInStub
	passwords    *passwordsStub
	invitations  *invitationsStub
	dependencies Dependencies
}

func newAccountFixture() *accountFixture {
	fixture := &accountFixture{registrar: &registrarStub{}, signIn: &signInStub{}, passwords: &passwordsStub{}, invitations: &invitationsStub{}}
	fixture.dependencies = signedInDependencies()
	fixture.dependencies.Accounts.Registrar = fixture.registrar
	fixture.dependencies.Accounts.SignIn = fixture.signIn
	fixture.dependencies.Accounts.Recovery = recoveryStub{}
	fixture.dependencies.Accounts.Passwords = fixture.passwords
	fixture.dependencies.Accounts.Invitations = fixture.invitations
	fixture.dependencies.Accounts.LoginEmail = limiterStub{allowed: true}
	fixture.dependencies.Accounts.LoginIP = limiterStub{allowed: true}
	return fixture
}

func (f *accountFixture) handler() http.Handler {
	return newTestHandler(f.dependencies)
}
