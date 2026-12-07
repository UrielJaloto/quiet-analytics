package token

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
)

const Size = 32

var ErrInvalidToken = errors.New("invalid token")

type Token string

func NewToken(raw [Size]byte) Token {
	return Token(base64.RawURLEncoding.EncodeToString(raw[:]))
}

func Parse(text string) (Token, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(text)
	if err != nil || len(decoded) != Size {
		return "", ErrInvalidToken
	}
	return Token(text), nil
}

func (t Token) String() string {
	return string(t)
}

func (t Token) Hash() Hash {
	return sha256.Sum256([]byte(t))
}

type Hash [32]byte

func (h Hash) String() string {
	return hex.EncodeToString(h[:])
}
