package team

import (
	"errors"
	"testing"
)

func TestParseRole_Values(t *testing.T) {
	cases := []struct {
		input   string
		want    Role
		wantErr error
	}{
		{input: "admin", want: Admin},
		{input: "viewer", want: Viewer},
		{input: "Admin", wantErr: ErrInvalidRole},
		{input: "", wantErr: ErrInvalidRole},
		{input: "owner", wantErr: ErrInvalidRole},
	}
	for _, testCase := range cases {
		got, err := ParseRole(testCase.input)

		if got != testCase.want || !errors.Is(err, testCase.wantErr) {
			t.Errorf("ParseRole(%q) = %q, %v; want %q, %v", testCase.input, got, err, testCase.want, testCase.wantErr)
		}
	}
}

func TestRole_Manages(t *testing.T) {
	if !Admin.Manages() || Viewer.Manages() {
		t.Errorf("Manages: admin %v, viewer %v; want true, false", Admin.Manages(), Viewer.Manages())
	}
}

func TestEnsureAdminRemains_Cases(t *testing.T) {
	admin := Membership{UserID: "a1", Role: Admin}
	otherAdmin := Membership{UserID: "a2", Role: Admin}
	viewer := Membership{UserID: "v1", Role: Viewer}
	cases := []struct {
		name    string
		members []Membership
		userID  string
		next    Role
		wantErr error
	}{
		{name: "two admins, demote one", members: []Membership{admin, otherAdmin}, userID: "a1", next: Viewer},
		{name: "one admin, demote it", members: []Membership{admin, viewer}, userID: "a1", next: Viewer, wantErr: ErrTeamNeedsAdmin},
		{name: "one admin, remove it", members: []Membership{admin, viewer}, userID: "a1", next: "", wantErr: ErrTeamNeedsAdmin},
		{name: "one admin, remove a viewer", members: []Membership{admin, viewer}, userID: "v1", next: ""},
		{name: "one admin, promote viewer", members: []Membership{admin, viewer}, userID: "v1", next: Admin},
		{name: "empty list, demote anyone", members: nil, userID: "a1", next: Viewer, wantErr: ErrTeamNeedsAdmin},
		{name: "one admin, keep it admin", members: []Membership{admin}, userID: "a1", next: Admin},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			err := EnsureAdminRemains(testCase.members, testCase.userID, testCase.next)

			if !errors.Is(err, testCase.wantErr) {
				t.Errorf("EnsureAdminRemains = %v, want %v", err, testCase.wantErr)
			}
		})
	}
}
