package recovery

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
)

var requestedAt = time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC)

type fixture struct {
	store   *storeStub
	mailer  *mailerSpy
	service *RecoveryService
}

func newFixture() fixture {
	setup := fixture{
		store:  &storeStub{user: account.User{ID: "u1", Email: "ana@example.com"}},
		mailer: &mailerSpy{canSend: true},
	}
	setup.service = NewRecoveryService(setup.store, &tokenSequence{}, setup.mailer, clockStub{now: requestedAt})
	return setup
}

func TestRequestReset_KnownEmail_SavesTokenAndMails(t *testing.T) {
	fixture := newFixture()
	secret := token.NewToken([token.Size]byte{1})

	err := fixture.service.RequestReset(context.Background(), " ANA@example.com")

	wantSaved := account.ResetToken{UserID: "u1", Hash: secret.Hash(), ExpiresAt: time.Date(2026, 11, 3, 11, 0, 0, 0, time.UTC)}
	if err != nil || len(fixture.store.saved) != 1 || fixture.store.saved[0] != wantSaved {
		t.Fatalf("RequestReset = %v, saved %+v; want one %+v", err, fixture.store.saved, wantSaved)
	}
	wantSent := sentReset{to: "ana@example.com", secret: secret}
	if len(fixture.mailer.sent) != 1 || fixture.mailer.sent[0] != wantSent || fixture.store.lookups[0] != "ana@example.com" {
		t.Errorf("sent %+v, lookups %v; want one %+v for ana@example.com", fixture.mailer.sent, fixture.store.lookups, wantSent)
	}
}

func TestRequestReset_UnknownEmail_ReturnsNil(t *testing.T) {
	fixture := newFixture()
	fixture.store.findErr = account.ErrUserNotFound

	err := fixture.service.RequestReset(context.Background(), "ana@example.com")

	if err != nil || len(fixture.store.saved) != 0 || len(fixture.mailer.sent) != 0 {
		t.Errorf("RequestReset = %v, saved %d, sent %d; want nil, 0, 0", err, len(fixture.store.saved), len(fixture.mailer.sent))
	}
}

func TestRequestReset_NothingLookedUp_ReturnsNil(t *testing.T) {
	cases := []struct {
		name    string
		email   string
		canSend bool
	}{
		{name: "invalid email", email: "not-an-email", canSend: true},
		{name: "mail disabled", email: "ana@example.com", canSend: false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newFixture()
			fixture.mailer.canSend = testCase.canSend

			err := fixture.service.RequestReset(context.Background(), testCase.email)

			if err != nil || len(fixture.store.lookups) != 0 || len(fixture.mailer.sent) != 0 {
				t.Errorf("RequestReset = %v, lookups %d, sent %d; want nil, 0, 0", err, len(fixture.store.lookups), len(fixture.mailer.sent))
			}
		})
	}
}

func TestRequestReset_Errors_AreWrapped(t *testing.T) {
	cases := []struct {
		name        string
		breakStep   func(f fixture, cause error)
		wantMessage string
		wantSent    int
	}{
		{name: "find", breakStep: func(setup fixture, cause error) { setup.store.findErr = cause }, wantMessage: "find user: x"},
		{name: "save", breakStep: func(setup fixture, cause error) { setup.store.saveErr = cause }, wantMessage: "save reset token: x"},
		{name: "mail", breakStep: func(setup fixture, cause error) { setup.mailer.err = cause }, wantMessage: "send reset mail: x", wantSent: 1},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newFixture()
			cause := errors.New("x")
			testCase.breakStep(fixture, cause)

			err := fixture.service.RequestReset(context.Background(), "ana@example.com")

			if !errors.Is(err, cause) || err.Error() != testCase.wantMessage || len(fixture.mailer.sent) != testCase.wantSent {
				t.Errorf("RequestReset = %v after %d mails; want %q after %d", err, len(fixture.mailer.sent), testCase.wantMessage, testCase.wantSent)
			}
		})
	}
}
