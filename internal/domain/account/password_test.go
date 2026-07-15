package account

import (
	"errors"
	"strings"
	"testing"
)

func TestParsePassword_Limits(t *testing.T) {
	cases := []struct {
		runes   int
		wantErr error
	}{
		{runes: 9, wantErr: ErrPasswordLength},
		{runes: 10},
		{runes: 11},
		{runes: 127},
		{runes: 128},
		{runes: 129, wantErr: ErrPasswordLength},
	}
	for _, testCase := range cases {
		input := strings.Repeat("a", testCase.runes)

		got, err := ParsePassword(input)

		assertPassword(t, input, got, err, testCase.wantErr)
	}
}

func TestParsePassword_CountsRunesNotBytes(t *testing.T) {
	cases := []struct {
		runes   int
		wantErr error
	}{
		{runes: 10},
		{runes: 128},
		{runes: 129, wantErr: ErrPasswordLength},
	}
	for _, testCase := range cases {
		input := strings.Repeat("é", testCase.runes)

		got, err := ParsePassword(input)

		assertPassword(t, input, got, err, testCase.wantErr)
	}
}

func TestParsePassword_KeepsSpaces(t *testing.T) {
	got, err := ParsePassword("  abcdefgh  ")

	assertPassword(t, "  abcdefgh  ", got, err, nil)
}

func TestParsePassword_Empty_ReturnsErrPasswordLength(t *testing.T) {
	got, err := ParsePassword("")

	assertPassword(t, "", got, err, ErrPasswordLength)
}

func TestErrPasswordLength_Message(t *testing.T) {
	if got := ErrPasswordLength.Error(); got != "password must have 10 to 128 characters" {
		t.Errorf("message = %q", got)
	}
}

func assertPassword(t *testing.T, input string, got Password, err, wantErr error) {
	t.Helper()
	if !errors.Is(err, wantErr) {
		t.Fatalf("ParsePassword(%d runes) error = %v, want %v", len([]rune(input)), err, wantErr)
	}
	want := Password(input)
	if wantErr != nil {
		want = ""
	}
	if got != want {
		t.Errorf("ParsePassword = %q, want %q", got, want)
	}
}
