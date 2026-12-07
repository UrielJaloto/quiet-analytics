package account

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
)

const (
	stubHash    = "$argon2id$stub"
	storedHash  = "$argon2id$stored"
	newPassword = "new password 1"
)

var (
	ana       = account.User{ID: "u1", Email: "ana@example.com", PasswordHash: storedHash}
	resetAt   = time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC)
	resetLink = token.NewToken([token.Size]byte{9})
)

type fixture struct {
	users   *usersStub
	hasher  *hasherStub
	service *AccountService
}

func newFixture() fixture {
	setup := fixture{users: &usersStub{user: ana}, hasher: &hasherStub{encoded: stubHash, matches: true}}
	setup.service = NewAccountService(setup.users, setup.hasher, clockStub{now: resetAt})
	return setup
}

func change() PasswordChange {
	return PasswordChange{UserID: "u1", Current: "old password", New: newPassword}
}

func TestProfile_ReturnsEmail(t *testing.T) {
	got, err := newFixture().service.Profile(context.Background(), "u1")

	if err != nil || got != (Profile{UserID: "u1", Email: "ana@example.com"}) {
		t.Errorf("Profile = %+v, %v; want {u1 ana@example.com}, nil", got, err)
	}
}

func TestProfile_Unknown_ReturnsErrUserNotFound(t *testing.T) {
	fixture := newFixture()
	fixture.users.findErr = account.ErrUserNotFound

	got, err := fixture.service.Profile(context.Background(), "u1")

	if !errors.Is(err, account.ErrUserNotFound) || err.Error() != "user not found" || got != (Profile{}) {
		t.Errorf("Profile = %+v, %v; want ErrUserNotFound unwrapped", got, err)
	}
}

func TestProfile_RepositoryFails_WrapsError(t *testing.T) {
	fixture := newFixture()
	cause := errors.New("db down")
	fixture.users.findErr = cause

	_, err := fixture.service.Profile(context.Background(), "u1")

	if !errors.Is(err, cause) || err.Error() != "find user: db down" {
		t.Errorf("Profile error = %v, want find user: db down", err)
	}
}

func TestChangePassword_Valid_UpdatesHash(t *testing.T) {
	fixture := newFixture()

	err := fixture.service.ChangePassword(context.Background(), change())

	if err != nil || len(fixture.users.updated) != 1 || fixture.users.updated[0] != (passwordUpdate{userID: "u1", encoded: stubHash}) {
		t.Fatalf("ChangePassword = %v, updates %+v; want one {u1 %s}", err, fixture.users.updated, stubHash)
	}
	if len(fixture.hasher.matched) != 1 || fixture.hasher.matched[0] != (matchCall{encoded: storedHash, plain: "old password"}) {
		t.Errorf("Matches calls = %+v, want the stored hash and the current password", fixture.hasher.matched)
	}
}

func TestChangePassword_WrongCurrent_ReturnsInvalidCredentials(t *testing.T) {
	fixture := newFixture()
	fixture.hasher.matches = false

	err := fixture.service.ChangePassword(context.Background(), change())

	if !errors.Is(err, account.ErrInvalidCredentials) || len(fixture.users.updated) != 0 || fixture.hasher.hashCalls != 0 {
		t.Errorf("ChangePassword = %v, updates %d, hashes %d; want ErrInvalidCredentials without changes", err, len(fixture.users.updated), fixture.hasher.hashCalls)
	}
}

func TestChangePassword_ShortNew_ReturnsErrPasswordLength(t *testing.T) {
	fixture := newFixture()
	in := change()
	in.New = "123456789"

	err := fixture.service.ChangePassword(context.Background(), in)

	if !errors.Is(err, account.ErrPasswordLength) || fixture.users.finds != 0 {
		t.Errorf("ChangePassword = %v after %d lookups; want ErrPasswordLength without lookup", err, fixture.users.finds)
	}
}

func TestChangePassword_UnknownUser_ReturnsErrUserNotFound(t *testing.T) {
	fixture := newFixture()
	fixture.users.findErr = account.ErrUserNotFound

	err := fixture.service.ChangePassword(context.Background(), change())

	if !errors.Is(err, account.ErrUserNotFound) || len(fixture.hasher.matched) != 0 {
		t.Errorf("ChangePassword = %v, matches %d; want ErrUserNotFound without verifying", err, len(fixture.hasher.matched))
	}
}

func TestChangePassword_Errors_AreWrapped(t *testing.T) {
	cases := []struct {
		name        string
		breakStep   func(f fixture, cause error)
		wantMessage string
	}{
		{name: "find", breakStep: func(setup fixture, cause error) { setup.users.findErr = cause }, wantMessage: "find user: x"},
		{name: "match", breakStep: func(setup fixture, cause error) { setup.hasher.matchErr = cause }, wantMessage: "verify password: x"},
		{name: "hash", breakStep: func(setup fixture, cause error) { setup.hasher.hashErr = cause }, wantMessage: "hash password: x"},
		{name: "update", breakStep: func(setup fixture, cause error) { setup.users.updateErr = cause }, wantMessage: "update password: x"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newFixture()
			cause := errors.New("x")
			testCase.breakStep(fixture, cause)

			err := fixture.service.ChangePassword(context.Background(), change())

			if !errors.Is(err, cause) || err.Error() != testCase.wantMessage {
				t.Errorf("ChangePassword error = %v, want %q", err, testCase.wantMessage)
			}
		})
	}
}

func TestResetPassword_Valid_RedeemsToken(t *testing.T) {
	fixture := newFixture()

	err := fixture.service.ResetPassword(context.Background(), PasswordReset{Token: resetLink.String(), Password: newPassword})

	want := redeemCall{hash: resetLink.Hash(), now: resetAt, encoded: stubHash}
	if err != nil || len(fixture.users.redeemed) != 1 || fixture.users.redeemed[0] != want {
		t.Errorf("ResetPassword = %v, redeems %+v; want one %+v", err, fixture.users.redeemed, want)
	}
}

func TestResetPassword_MalformedToken_ReturnsNotFound(t *testing.T) {
	fixture := newFixture()

	err := fixture.service.ResetPassword(context.Background(), PasswordReset{Token: "x", Password: newPassword})

	if !errors.Is(err, account.ErrResetTokenNotFound) || fixture.hasher.hashCalls != 0 {
		t.Errorf("ResetPassword = %v after %d hashes; want ErrResetTokenNotFound without hashing", err, fixture.hasher.hashCalls)
	}
}

func TestResetPassword_ShortPassword_ReturnsErrPasswordLength(t *testing.T) {
	fixture := newFixture()

	err := fixture.service.ResetPassword(context.Background(), PasswordReset{Token: resetLink.String(), Password: "123456789"})

	if !errors.Is(err, account.ErrPasswordLength) || len(fixture.users.redeemed) != 0 {
		t.Errorf("ResetPassword = %v, redeems %d; want ErrPasswordLength without redeem", err, len(fixture.users.redeemed))
	}
}

func TestResetPassword_UsedOrExpired_ReturnsNotFound(t *testing.T) {
	fixture := newFixture()
	fixture.users.redeemErr = account.ErrResetTokenNotFound

	err := fixture.service.ResetPassword(context.Background(), PasswordReset{Token: resetLink.String(), Password: newPassword})

	if !errors.Is(err, account.ErrResetTokenNotFound) || err.Error() != "reset link is invalid or expired" {
		t.Errorf("ResetPassword = %v, want ErrResetTokenNotFound unwrapped", err)
	}
}

func TestResetPassword_Errors_AreWrapped(t *testing.T) {
	cases := []struct {
		name        string
		breakStep   func(f fixture, cause error)
		wantMessage string
		wantRedeems int
	}{
		{name: "hash", breakStep: func(setup fixture, cause error) { setup.hasher.hashErr = cause }, wantMessage: "hash password: x"},
		{name: "redeem", breakStep: func(setup fixture, cause error) { setup.users.redeemErr = cause }, wantMessage: "redeem reset: x", wantRedeems: 1},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newFixture()
			cause := errors.New("x")
			testCase.breakStep(fixture, cause)

			err := fixture.service.ResetPassword(context.Background(), PasswordReset{Token: resetLink.String(), Password: newPassword})

			if !errors.Is(err, cause) || err.Error() != testCase.wantMessage || len(fixture.users.redeemed) != testCase.wantRedeems {
				t.Errorf("ResetPassword = %v after %d redeems; want %q after %d", err, len(fixture.users.redeemed), testCase.wantMessage, testCase.wantRedeems)
			}
		})
	}
}
