package token

import (
	"errors"
	"strings"
	"testing"
)

func TestNewToken_AllZeroBytes_Encodes43Chars(t *testing.T) {
	got := NewToken([Size]byte{})

	if got != "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" {
		t.Errorf("NewToken(zero) = %q", got)
	}
}

func TestNewToken_AllFFBytes_UsesURLAlphabet(t *testing.T) {
	var raw [Size]byte
	for index := range raw {
		raw[index] = 0xff
	}

	got := NewToken(raw)

	if want := strings.Repeat("_", 42) + "8"; got.String() != want {
		t.Errorf("NewToken(0xff) = %q, want %q", got, want)
	}
}

func TestParse_ValidToken_RoundTrips(t *testing.T) {
	var raw [Size]byte
	for index := range raw {
		raw[index] = byte(index)
	}
	want := NewToken(raw)

	got, err := Parse(want.String())

	if err != nil || got != want {
		t.Errorf("Parse(%q) = %q, %v; want the same token, nil", want, got, err)
	}
}

func TestParse_Invalid_ReturnsErrInvalidToken(t *testing.T) {
	cases := map[string]string{
		"empty":           "",
		"spaces":          "   ",
		"42 chars":        strings.Repeat("A", 42),
		"44 chars":        strings.Repeat("A", 44),
		"plus sign":       strings.Repeat("A", 42) + "+",
		"padding sign":    strings.Repeat("A", 42) + "=",
		"padded standard": strings.Repeat("A", 43) + "=",
		"non ascii":       strings.Repeat("é", 22),
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := Parse(input)

			if !errors.Is(err, ErrInvalidToken) || got != "" {
				t.Errorf("Parse(%q) = %q, %v; want ErrInvalidToken", input, got, err)
			}
		})
	}
}

func TestHash_KnownToken_ReturnsSHA256(t *testing.T) {
	got := Token("abc").Hash().String()

	if got != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Errorf("Hash(abc) = %s", got)
	}
}

func TestHash_DifferentTokens_DifferentHashes(t *testing.T) {
	first := NewToken([Size]byte{1}).Hash()
	second := NewToken([Size]byte{2}).Hash()

	if first == second {
		t.Errorf("hashes of different tokens are equal: %s", first)
	}
}

func TestErrInvalidToken_Message(t *testing.T) {
	if got := ErrInvalidToken.Error(); got != "invalid token" {
		t.Errorf("message = %q", got)
	}
}
