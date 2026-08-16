package team

import (
	"errors"
	"strings"
	"testing"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
)

func TestParseTeamName_Limits(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		want    TeamName
		wantErr error
	}{
		{name: "empty", input: "", wantErr: ErrInvalidTeamName},
		{name: "spaces", input: "   ", wantErr: ErrInvalidTeamName},
		{name: "one rune", input: "a", want: "a"},
		{name: "60 runes", input: strings.Repeat("a", 60), want: TeamName(strings.Repeat("a", 60))},
		{name: "61 runes", input: strings.Repeat("a", 61), wantErr: ErrInvalidTeamName},
		{name: "surrounding spaces", input: "  Acme  ", want: "Acme"},
		{name: "60 multibyte runes", input: strings.Repeat("ç", 60), want: TeamName(strings.Repeat("ç", 60))},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := ParseTeamName(testCase.input)

			if got != testCase.want || !errors.Is(err, testCase.wantErr) {
				t.Errorf("ParseTeamName = %q, %v; want %q, %v", got, err, testCase.want, testCase.wantErr)
			}
		})
	}
}

func TestPersonalTeamName_Short(t *testing.T) {
	if got := PersonalTeamName("ana@example.com"); got != "ana's team" {
		t.Errorf("PersonalTeamName = %q, want ana's team", got)
	}
}

func TestPersonalTeamName_LongLocalPart_TruncatesTo60Runes(t *testing.T) {
	got := PersonalTeamName(account.Email(strings.Repeat("a", 64) + "@example.com"))

	if want := TeamName(strings.Repeat("a", 60)); got != want {
		t.Errorf("PersonalTeamName = %q, want %q", got, want)
	}
}

func TestErrors_Messages(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{err: ErrInvalidTeamName, want: "team name must have 1 to 60 characters"},
		{err: ErrTeamNotFound, want: "team not found"},
		{err: ErrMemberNotFound, want: "member not found"},
		{err: ErrTeamLimit, want: "team limit reached"},
		{err: ErrTeamNeedsAdmin, want: "team needs an admin"},
		{err: ErrAlreadyMember, want: "already a member"},
		{err: ErrInvitationNotFound, want: "invitation not found"},
		{err: ErrAdminRequired, want: "admin role required"},
		{err: ErrInvalidRole, want: "invalid role"},
	}
	for _, testCase := range cases {
		if got := testCase.err.Error(); got != testCase.want {
			t.Errorf("message = %q, want %q", got, testCase.want)
		}
	}
}
