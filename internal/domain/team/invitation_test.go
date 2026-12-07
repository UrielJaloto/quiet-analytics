package team

import (
	"errors"
	"testing"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
)

func TestMembership_Invite_SevenDays(t *testing.T) {
	admin := Membership{TeamID: "t1", TeamName: "Acme", UserID: "u1", Email: "ana@example.com", Role: Admin}
	secret := token.NewToken([token.Size]byte{7})
	now := time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC)

	got, err := admin.Invite(Invitee{Email: "bia@example.com", Role: Viewer}, secret, now)

	want := Invitation{
		TeamID:    "t1",
		TeamName:  "Acme",
		Email:     "bia@example.com",
		Role:      Viewer,
		TokenHash: secret.Hash(),
		ExpiresAt: time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC),
	}
	if err != nil || got != want {
		t.Errorf("Invite = %+v, %v; want %+v, nil", got, err, want)
	}
}

func TestMembership_Invite_ByViewer_ReturnsErrAdminRequired(t *testing.T) {
	viewer := Membership{TeamID: "t1", UserID: "u2", Role: Viewer}
	now := time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC)

	got, err := viewer.Invite(Invitee{Email: "bia@example.com", Role: Viewer}, token.NewToken([token.Size]byte{7}), now)

	if !errors.Is(err, ErrAdminRequired) || got != (Invitation{}) {
		t.Errorf("Invite = %+v, %v; want zero, ErrAdminRequired", got, err)
	}
}

func TestInvitation_Active_Boundaries(t *testing.T) {
	expiry := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	invitation := Invitation{ExpiresAt: expiry}
	cases := []struct {
		now  time.Time
		want bool
	}{
		{now: expiry.Add(-time.Nanosecond), want: true},
		{now: expiry, want: false},
		{now: expiry.Add(time.Nanosecond), want: false},
	}
	for _, testCase := range cases {
		if got := invitation.Active(testCase.now); got != testCase.want {
			t.Errorf("Active(%s) = %v, want %v", testCase.now, got, testCase.want)
		}
	}
}
