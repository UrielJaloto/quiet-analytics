package account

import (
	"errors"
	"testing"
)

func TestParseRegistration_Values(t *testing.T) {
	cases := []struct {
		input   string
		want    Registration
		wantErr error
	}{
		{input: "open", want: OpenRegistration},
		{input: "invite_only", want: InviteOnlyRegistration},
		{input: "Open", wantErr: ErrInvalidRegistration},
		{input: "", wantErr: ErrInvalidRegistration},
		{input: "closed", wantErr: ErrInvalidRegistration},
	}
	for _, testCase := range cases {
		t.Run(testCase.input, func(t *testing.T) {
			got, err := ParseRegistration(testCase.input)

			if got != testCase.want || !errors.Is(err, testCase.wantErr) {
				t.Errorf("ParseRegistration(%q) = %q, %v; want %q, %v", testCase.input, got, err, testCase.want, testCase.wantErr)
			}
		})
	}
}

func TestRegistration_AllowsSignUp(t *testing.T) {
	cases := []struct {
		policy Registration
		users  int64
		want   bool
	}{
		{policy: OpenRegistration, users: 0, want: true},
		{policy: OpenRegistration, users: 5, want: true},
		{policy: InviteOnlyRegistration, users: 0, want: true},
		{policy: InviteOnlyRegistration, users: 1, want: false},
		{policy: InviteOnlyRegistration, users: 5, want: false},
	}
	for _, testCase := range cases {
		if got := testCase.policy.AllowsSignUp(testCase.users); got != testCase.want {
			t.Errorf("%s.AllowsSignUp(%d) = %v, want %v", testCase.policy, testCase.users, got, testCase.want)
		}
	}
}
