package account

import (
	"errors"
	"strings"
	"testing"
)

func TestParseEmail_Valid_Normalizes(t *testing.T) {
	got, err := ParseEmail("  Ana@Example.COM ")

	if err != nil || got != "ana@example.com" {
		t.Errorf("ParseEmail = %q, %v; want ana@example.com, nil", got, err)
	}
}

func TestParseEmail_Valid_KeepsPlusAndDots(t *testing.T) {
	got, err := ParseEmail("a.b+c@sub.example.com")

	if err != nil || got != "a.b+c@sub.example.com" {
		t.Errorf("ParseEmail = %q, %v", got, err)
	}
}

func TestParseEmail_Limits(t *testing.T) {
	domain := "@" + strings.Repeat("d", 63) + "." + strings.Repeat("e", 63) + "." + strings.Repeat("f", 63) + ".com"
	cases := []struct {
		name    string
		length  int
		wantErr error
	}{
		{name: "254 bytes", length: 254},
		{name: "255 bytes", length: 255, wantErr: ErrInvalidEmail},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			input := strings.Repeat("a", testCase.length-len(domain)) + domain

			got, err := ParseEmail(input)

			if !errors.Is(err, testCase.wantErr) {
				t.Fatalf("ParseEmail(%d bytes) error = %v, want %v", len(input), err, testCase.wantErr)
			}
			if testCase.wantErr == nil && string(got) != input {
				t.Errorf("ParseEmail = %q, want %q", got, input)
			}
		})
	}
}

func TestParseEmail_Invalid_ReturnsErrInvalidEmail(t *testing.T) {
	inputs := []string{
		"",
		"   ",
		"ana",
		"ana@",
		"@example.com",
		"Ana <ana@example.com>",
		"ana@example.com,b@example.com",
		"ana smith@example.com",
	}
	for _, input := range inputs {
		t.Run(input, func(t *testing.T) {
			got, err := ParseEmail(input)

			if !errors.Is(err, ErrInvalidEmail) || got != "" {
				t.Errorf("ParseEmail(%q) = %q, %v; want ErrInvalidEmail", input, got, err)
			}
		})
	}
}

func TestEmail_LocalPart_ReturnsBeforeAt(t *testing.T) {
	if got := Email("ana.b@example.com").LocalPart(); got != "ana.b" {
		t.Errorf("LocalPart = %q, want ana.b", got)
	}
}

func TestErrInvalidEmail_Message(t *testing.T) {
	if got := ErrInvalidEmail.Error(); got != "invalid email" {
		t.Errorf("message = %q", got)
	}
}
