package recovery

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
)

type ResetStore interface {
	FindByEmail(ctx context.Context, e account.Email) (account.User, error)
	SaveResetToken(ctx context.Context, t account.ResetToken) error
}

type ResetMailer interface {
	CanSend() bool
	SendPasswordReset(ctx context.Context, to account.Email, secret token.Token) error
}

type TokenGenerator interface {
	NewToken() token.Token
}

type Clock interface {
	Now() time.Time
}

type RecoveryService struct {
	store  ResetStore
	tokens TokenGenerator
	mailer ResetMailer
	clock  Clock
}

func NewRecoveryService(store ResetStore, tokens TokenGenerator, mailer ResetMailer, clock Clock) *RecoveryService {
	return &RecoveryService{store: store, tokens: tokens, mailer: mailer, clock: clock}
}

func (s *RecoveryService) RequestReset(ctx context.Context, email string) error {
	if !s.mailer.CanSend() {
		return nil
	}
	address, err := account.ParseEmail(email)
	if err != nil {
		return nil
	}
	user, err := s.store.FindByEmail(ctx, address)
	if errors.Is(err, account.ErrUserNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find user: %w", err)
	}
	return s.sendReset(ctx, user)
}

func (s *RecoveryService) sendReset(ctx context.Context, user account.User) error {
	secret := s.tokens.NewToken()
	if err := s.store.SaveResetToken(ctx, account.NewResetToken(user.ID, secret, s.clock.Now())); err != nil {
		return fmt.Errorf("save reset token: %w", err)
	}
	if err := s.mailer.SendPasswordReset(ctx, user.Email, secret); err != nil {
		return fmt.Errorf("send reset mail: %w", err)
	}
	return nil
}
