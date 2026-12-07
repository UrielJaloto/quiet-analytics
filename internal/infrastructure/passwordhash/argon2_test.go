package passwordhash

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"golang.org/x/crypto/argon2"

	"github.com/UrielJaloto/quiet-analytics/internal/services/account"
	"github.com/UrielJaloto/quiet-analytics/internal/services/auth"
	"github.com/UrielJaloto/quiet-analytics/internal/services/registration"
)

var (
	_ account.PasswordHasher      = (*Hasher)(nil)
	_ auth.PasswordHasher         = (*Hasher)(nil)
	_ registration.PasswordHasher = (*Hasher)(nil)
)

func zeroSaltHasher() *Hasher {
	return NewHasher(bytes.NewReader(make([]byte, saltSize)))
}

func TestHash_Format(t *testing.T) {
	got, err := zeroSaltHasher().Hash("correct horse")

	prefix := "$argon2id$v=19$m=19456,t=2,p=1$AAAAAAAAAAAAAAAAAAAAAA$"
	key, hasPrefix := strings.CutPrefix(got, prefix)
	if err != nil || !hasPrefix || len(key) != 43 {
		t.Errorf("Hash = %q, %v; want prefix %q and a 43-character key", got, err, prefix)
	}
}

func TestHash_ThenMatches_True(t *testing.T) {
	hasher := NewHasher(rand.Reader)
	encoded, err := hasher.Hash("correct horse")
	if err != nil {
		t.Fatalf("Hash = %v", err)
	}

	matches, err := hasher.Matches(encoded, "correct horse")

	if !matches || err != nil {
		t.Errorf("Matches = %v, %v; want true, nil", matches, err)
	}
}

func TestMatches_WrongPassword_False(t *testing.T) {
	hasher := zeroSaltHasher()
	encoded, err := hasher.Hash("correct horse")
	if err != nil {
		t.Fatalf("Hash = %v", err)
	}

	matches, err := hasher.Matches(encoded, "correct horsf")

	if matches || err != nil {
		t.Errorf("Matches = %v, %v; want false, nil", matches, err)
	}
}

func TestMatches_OtherParameters_Verified(t *testing.T) {
	salt := []byte("0123456789abcdef")
	key := argon2.IDKey([]byte("battery staple"), salt, 1, 8, 1, 16)
	encode := base64.RawStdEncoding.EncodeToString
	encoded := "$argon2id$v=19$m=8,t=1,p=1$" + encode(salt) + "$" + encode(key)

	matches, err := NewHasher(rand.Reader).Matches(encoded, "battery staple")

	if !matches || err != nil {
		t.Errorf("Matches = %v, %v; want true, nil", matches, err)
	}
}

func TestMatches_Malformed_ReturnsErr(t *testing.T) {
	cases := map[string]string{
		"empty":             "",
		"other algorithm":   "$argon2i$v=19$m=1,t=1,p=1$AA$AA",
		"other version":     "$argon2id$v=16$m=1,t=1,p=1$AA$AA",
		"text before":       "x$argon2id$v=19$m=1,t=1,p=1$AA$AA",
		"extra part":        "$argon2id$v=19$m=1,t=1,p=1$AA$AA$AA",
		"bad parameters":    "$argon2id$v=19$x$AA$AA",
		"bad base64 salt":   "$argon2id$v=19$m=8,t=1,p=1$!!$AAAA",
		"bad base64 key":    "$argon2id$v=19$m=8,t=1,p=1$AAAA$!!",
		"empty key":         "$argon2id$v=19$m=8,t=1,p=1$AAAA$",
		"parallelism > 255": "$argon2id$v=19$m=8,t=1,p=256$AAAA$AAAA",
		"zero parallelism":  "$argon2id$v=19$m=8,t=1,p=0$AAAA$AAAA",
		"zero iterations":   "$argon2id$v=19$m=8,t=0,p=1$AAAA$AAAA",
	}
	for name, encoded := range cases {
		t.Run(name, func(t *testing.T) {
			matches, err := NewHasher(rand.Reader).Matches(encoded, "x")

			if matches || !errors.Is(err, ErrMalformedHash) {
				t.Errorf("Matches = %v, %v; want false, ErrMalformedHash", matches, err)
			}
		})
	}
}

func TestHash_SaltReadFails_ReturnsErr(t *testing.T) {
	got, err := NewHasher(iotest.ErrReader(io.ErrUnexpectedEOF)).Hash("correct horse")

	if got != "" || !errors.Is(err, io.ErrUnexpectedEOF) || err.Error() != "read salt: unexpected EOF" {
		t.Errorf("Hash = %q, %v; want read salt: unexpected EOF", got, err)
	}
}

func TestDummyHash_Matches(t *testing.T) {
	matches, err := NewHasher(rand.Reader).Matches(DummyHash, "dummy-password-for-timing")

	if !matches || err != nil {
		t.Errorf("Matches(DummyHash) = %v, %v; want true, nil", matches, err)
	}
}

func TestErrMalformedHash_Message(t *testing.T) {
	if got := ErrMalformedHash.Error(); got != "malformed password hash" {
		t.Errorf("message = %q", got)
	}
}
