package account

import (
	"testing"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
)

func TestNewSession_SetsHashAndExpiry(t *testing.T) {
	user := User{ID: "u1", Email: "ana@example.com"}
	secrets := SessionSecrets{Token: token.NewToken([token.Size]byte{1}), CSRF: token.NewToken([token.Size]byte{2})}
	now := time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC)

	got := NewSession(user, secrets, now)

	want := Session{
		UserID:    "u1",
		Email:     "ana@example.com",
		TokenHash: secrets.Token.Hash(),
		CSRF:      secrets.CSRF,
		ExpiresAt: time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC),
	}
	if got != want {
		t.Errorf("NewSession = %+v, want %+v", got, want)
	}
}

func TestSession_Active_Boundaries(t *testing.T) {
	expiry := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	session := Session{ExpiresAt: expiry}
	cases := []struct {
		name string
		now  time.Time
		want bool
	}{
		{name: "just before expiry", now: expiry.Add(-time.Nanosecond), want: true},
		{name: "at expiry", now: expiry, want: false},
		{name: "just after expiry", now: expiry.Add(time.Nanosecond), want: false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := session.Active(testCase.now); got != testCase.want {
				t.Errorf("Active = %v, want %v", got, testCase.want)
			}
		})
	}
}

func TestNewResetToken_ValidOneHour(t *testing.T) {
	secret := token.NewToken([token.Size]byte{3})
	now := time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC)

	got := NewResetToken("u1", secret, now)

	want := ResetToken{UserID: "u1", Hash: secret.Hash(), ExpiresAt: time.Date(2026, 11, 3, 11, 0, 0, 0, time.UTC)}
	if got != want {
		t.Errorf("NewResetToken = %+v, want %+v", got, want)
	}
}
