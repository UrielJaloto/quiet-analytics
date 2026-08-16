package apikey

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
)

const (
	SecretPrefix         = "qa_"
	MaximumActivePerTeam = 20
	UsageInterval        = time.Minute
	maximumKeyNameRunes  = 60
	visiblePrefixLength  = 8
)

var (
	ErrInvalidKeyName = errors.New("key name must have 1 to 60 characters")
	ErrInvalidKey     = errors.New("invalid api key")
	ErrKeyNotFound    = errors.New("api key not found")
	ErrKeyLimit       = errors.New("api key limit reached")
)

type KeyName string

func ParseKeyName(text string) (KeyName, error) {
	trimmed := strings.TrimSpace(text)
	length := utf8.RuneCountInString(trimmed)
	if length < 1 || length > maximumKeyNameRunes {
		return "", ErrInvalidKeyName
	}
	return KeyName(trimmed), nil
}

type Secret string

func NewSecret(value token.Token) Secret {
	return Secret(SecretPrefix + value.String())
}

func ParseSecret(text string) (Secret, error) {
	rest, hasPrefix := strings.CutPrefix(text, SecretPrefix)
	if !hasPrefix {
		return "", ErrInvalidKey
	}
	if _, err := token.Parse(rest); err != nil {
		return "", ErrInvalidKey
	}
	return Secret(text), nil
}

func (s Secret) Prefix() string {
	return s.token().String()[:visiblePrefixLength]
}

func (s Secret) Hash() token.Hash {
	return s.token().Hash()
}

func (s Secret) token() token.Token {
	return token.Token(strings.TrimPrefix(string(s), SecretPrefix))
}

func (s Secret) Issue(teamID string, name KeyName) APIKey {
	return APIKey{TeamID: teamID, Name: name, Prefix: s.Prefix(), Hash: s.Hash()}
}

type APIKey struct {
	ID         string
	TeamID     string
	Name       KeyName
	Prefix     string
	Hash       token.Hash
	CreatedAt  time.Time
	LastUsedAt time.Time
}

func (k APIKey) HasBeenUsed() bool {
	return !k.LastUsedAt.IsZero()
}

func (k APIKey) UsageStale(now time.Time) bool {
	return now.Sub(k.LastUsedAt) >= UsageInterval
}
