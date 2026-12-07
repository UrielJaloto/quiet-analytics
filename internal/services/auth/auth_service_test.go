package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
)

const (
	realHash = "$argon2id$real"
	password = "correct horse"
	day      = 24 * time.Hour
)

var (
	signedInAt   = time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC)
	sessionToken = token.NewToken([token.Size]byte{1})
	csrfToken    = token.NewToken([token.Size]byte{2})
)

type fixture struct {
	finder   *finderStub
	sessions *sessionsFake
	hasher   *hasherSpy
	clock    *clockStub
	service  *AuthService
}

func newFixture() fixture {
	setup := fixture{
		finder:   &finderStub{user: account.User{ID: "u1", Email: "ana@example.com", PasswordHash: realHash}},
		sessions: newSessionsFake(),
		hasher:   &hasherSpy{matches: true},
		clock:    &clockStub{now: signedInAt},
	}
	setup.service = NewAuthService(setup.finder, setup.sessions, setup.hasher, &tokenSequence{}, setup.clock)
	return setup
}

func (f fixture) signIn(t *testing.T) SignedIn {
	t.Helper()
	signedIn, err := f.service.SignIn(context.Background(), Credentials{Email: "ana@example.com", Password: password})
	if err != nil {
		t.Fatalf("SignIn error = %v", err)
	}
	return signedIn
}

func TestSignIn_Valid_CreatesSession(t *testing.T) {
	fixture := newFixture()

	got := fixture.signIn(t)

	want := SignedIn{Token: sessionToken.String(), ExpiresAt: time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)}
	if got != want {
		t.Errorf("SignIn = %+v, want %+v", got, want)
	}
	stored := account.Session{UserID: "u1", Email: "ana@example.com", TokenHash: sessionToken.Hash(), CSRF: csrfToken, ExpiresAt: want.ExpiresAt}
	if len(fixture.sessions.rows) != 1 || fixture.sessions.rows[sessionToken.Hash()] != stored {
		t.Errorf("stored sessions = %+v, want only %+v", fixture.sessions.rows, stored)
	}
	if len(fixture.hasher.calls) != 1 || fixture.hasher.calls[0] != (matchCall{encoded: realHash, plain: password}) {
		t.Errorf("hasher calls = %+v, want the stored hash and the password", fixture.hasher.calls)
	}
}

func TestSignIn_WrongPassword_ReturnsInvalidCredentials(t *testing.T) {
	fixture := newFixture()
	fixture.hasher.matches = false

	got, err := fixture.service.SignIn(context.Background(), Credentials{Email: "ana@example.com", Password: "wrong"})

	if !errors.Is(err, account.ErrInvalidCredentials) || got != (SignedIn{}) || len(fixture.sessions.rows) != 0 {
		t.Errorf("SignIn = %+v, %v, %d sessions; want ErrInvalidCredentials and none", got, err, len(fixture.sessions.rows))
	}
}

func TestSignIn_UnknownUser_VerifiesDummyAndReturnsInvalidCredentials(t *testing.T) {
	cases := []struct {
		name    string
		email   string
		findErr error
	}{
		{name: "unknown email", email: "ana@example.com", findErr: account.ErrUserNotFound},
		{name: "malformed email", email: "ana"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newFixture()
			fixture.finder.err = testCase.findErr

			_, err := fixture.service.SignIn(context.Background(), Credentials{Email: testCase.email, Password: password})

			if !errors.Is(err, account.ErrInvalidCredentials) {
				t.Errorf("SignIn error = %v, want ErrInvalidCredentials", err)
			}
			if len(fixture.hasher.calls) != 1 || fixture.hasher.calls[0] != (matchCall{encoded: dummyHash, plain: password}) {
				t.Errorf("hasher calls = %+v, want one dummy verification", fixture.hasher.calls)
			}
		})
	}
}

func TestSignIn_Errors_AreWrapped(t *testing.T) {
	cases := []struct {
		name        string
		breakStep   func(f fixture, cause error)
		wantMessage string
	}{
		{name: "finder", breakStep: func(setup fixture, cause error) { setup.finder.err = cause }, wantMessage: "find user: x"},
		{name: "real hash", breakStep: func(setup fixture, cause error) { setup.hasher.err = cause }, wantMessage: "verify password: x"},
		{name: "dummy hash", breakStep: func(setup fixture, cause error) {
			setup.finder.err = account.ErrUserNotFound
			setup.hasher.err = cause
		}, wantMessage: "verify password: x"},
		{name: "create", breakStep: func(setup fixture, cause error) { setup.sessions.createErr = cause }, wantMessage: "create session: x"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newFixture()
			cause := errors.New("x")
			testCase.breakStep(fixture, cause)

			got, err := fixture.service.SignIn(context.Background(), Credentials{Email: "ana@example.com", Password: password})

			if !errors.Is(err, cause) || err.Error() != testCase.wantMessage || got != (SignedIn{}) {
				t.Errorf("SignIn = %+v, %v; want %q", got, err, testCase.wantMessage)
			}
		})
	}
}

func TestAuthenticate_ActiveSession_ReturnsViewer(t *testing.T) {
	fixture := newFixture()
	signedIn := fixture.signIn(t)
	fixture.clock.now = signedInAt.Add(29 * day)

	got, err := fixture.service.Authenticate(context.Background(), signedIn.Token)

	want := Viewer{UserID: "u1", Email: "ana@example.com", CSRF: csrfToken.String()}
	if err != nil || got != want {
		t.Errorf("Authenticate = %+v, %v; want %+v, nil", got, err, want)
	}
}

func TestAuthenticate_Expired_DeletesAndReturnsNotFound(t *testing.T) {
	fixture := newFixture()
	signedIn := fixture.signIn(t)
	fixture.clock.now = signedInAt.Add(30 * day)

	got, err := fixture.service.Authenticate(context.Background(), signedIn.Token)

	if !errors.Is(err, account.ErrSessionNotFound) || got != (Viewer{}) {
		t.Errorf("Authenticate = %+v, %v; want ErrSessionNotFound", got, err)
	}
	if len(fixture.sessions.deleted) != 1 || fixture.sessions.deleted[0] != sessionToken.Hash() {
		t.Errorf("deleted = %v, want the session hash", fixture.sessions.deleted)
	}
}

func TestAuthenticate_UnknownOrMalformed_ReturnsNotFound(t *testing.T) {
	for _, value := range []string{token.NewToken([token.Size]byte{42}).String(), "", "abc"} {
		t.Run(value, func(t *testing.T) {
			got, err := newFixture().service.Authenticate(context.Background(), value)

			if !errors.Is(err, account.ErrSessionNotFound) || err.Error() != "session not found" || got != (Viewer{}) {
				t.Errorf("Authenticate = %+v, %v; want ErrSessionNotFound", got, err)
			}
		})
	}
}

func TestAuthenticate_Errors_AreWrapped(t *testing.T) {
	cases := []struct {
		name        string
		breakStep   func(f fixture, cause error)
		wantMessage string
	}{
		{name: "find", breakStep: func(setup fixture, cause error) { setup.sessions.findErr = cause }, wantMessage: "find session: x"},
		{name: "delete expired", breakStep: func(setup fixture, cause error) {
			setup.clock.now = signedInAt.Add(30 * day)
			setup.sessions.deleteErr = cause
		}, wantMessage: "delete session: x"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newFixture()
			signedIn := fixture.signIn(t)
			cause := errors.New("x")
			testCase.breakStep(fixture, cause)

			_, err := fixture.service.Authenticate(context.Background(), signedIn.Token)

			if !errors.Is(err, cause) || err.Error() != testCase.wantMessage {
				t.Errorf("Authenticate error = %v, want %q", err, testCase.wantMessage)
			}
		})
	}
}

func TestSignOut_DeletesSession(t *testing.T) {
	fixture := newFixture()
	signedIn := fixture.signIn(t)

	err := fixture.service.SignOut(context.Background(), signedIn.Token)

	if err != nil || len(fixture.sessions.rows) != 0 {
		t.Fatalf("SignOut = %v with %d sessions left; want nil and none", err, len(fixture.sessions.rows))
	}
	if _, err := fixture.service.Authenticate(context.Background(), signedIn.Token); !errors.Is(err, account.ErrSessionNotFound) {
		t.Errorf("Authenticate after sign out = %v, want ErrSessionNotFound", err)
	}
}

func TestSignOut_Malformed_ReturnsNil(t *testing.T) {
	fixture := newFixture()

	err := fixture.service.SignOut(context.Background(), "abc")

	if err != nil || len(fixture.sessions.deleted) != 0 {
		t.Errorf("SignOut = %v, deleted %v; want nil and nothing deleted", err, fixture.sessions.deleted)
	}
}

func TestSignOut_DeleteFails_WrapsError(t *testing.T) {
	fixture := newFixture()
	cause := errors.New("x")
	fixture.sessions.deleteErr = cause

	err := fixture.service.SignOut(context.Background(), sessionToken.String())

	if !errors.Is(err, cause) || err.Error() != "delete session: x" {
		t.Errorf("SignOut error = %v, want delete session: x", err)
	}
}
