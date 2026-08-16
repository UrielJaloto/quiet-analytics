package account

import (
	"errors"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
)

const (
	SessionDuration = 30 * 24 * time.Hour
	ResetDuration   = time.Hour
)

var (
	ErrSessionNotFound    = errors.New("session not found")
	ErrResetTokenNotFound = errors.New("reset link is invalid or expired")
)

type Session struct {
	UserID    string
	Email     Email
	TokenHash token.Hash
	CSRF      token.Token
	ExpiresAt time.Time
}

type SessionSecrets struct {
	Token token.Token
	CSRF  token.Token
}

func NewSession(user User, secrets SessionSecrets, now time.Time) Session {
	return Session{
		UserID:    user.ID,
		Email:     user.Email,
		TokenHash: secrets.Token.Hash(),
		CSRF:      secrets.CSRF,
		ExpiresAt: now.Add(SessionDuration),
	}
}

func (s Session) Active(now time.Time) bool {
	return now.Before(s.ExpiresAt)
}

type ResetToken struct {
	UserID    string
	Hash      token.Hash
	ExpiresAt time.Time
}

func NewResetToken(userID string, secret token.Token, now time.Time) ResetToken {
	return ResetToken{UserID: userID, Hash: secret.Hash(), ExpiresAt: now.Add(ResetDuration)}
}
