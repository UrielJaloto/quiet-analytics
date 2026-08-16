package account

import (
	"errors"
	"testing"
)

func TestErrors_Messages(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{err: ErrInvalidCredentials, want: "invalid credentials"},
		{err: ErrEmailTaken, want: "email already registered"},
		{err: ErrRegistrationClosed, want: "registration closed"},
		{err: ErrUserNotFound, want: "user not found"},
		{err: ErrSessionNotFound, want: "session not found"},
		{err: ErrResetTokenNotFound, want: "reset link is invalid or expired"},
		{err: ErrInvalidRegistration, want: "registration must be open or invite_only"},
	}
	for _, testCase := range cases {
		t.Run(testCase.want, func(t *testing.T) {
			if got := testCase.err.Error(); got != testCase.want {
				t.Errorf("message = %q, want %q", got, testCase.want)
			}
		})
	}
}

func TestErrors_AreDistinct(t *testing.T) {
	if errors.Is(ErrUserNotFound, ErrSessionNotFound) {
		t.Error("ErrUserNotFound matches ErrSessionNotFound")
	}
}
