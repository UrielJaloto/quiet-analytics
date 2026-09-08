package account

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
)

type UserRepository interface {
	FindByID(ctx context.Context, id string) (account.User, error)
	UpdatePassword(ctx context.Context, userID string, encoded string) error
	RedeemReset(ctx context.Context, hash token.Hash, now time.Time, encoded string) error
}

type PasswordHasher interface {
	Hash(p account.Password) (string, error)
	Matches(encoded string, plain string) (bool, error)
}

type Clock interface {
	Now() time.Time
}

type Profile struct {
	UserID string
	Email  string
}

type PasswordChange struct {
	UserID  string
	Current string
	New     string
}

type PasswordReset struct {
	Token    string
	Password string
}

type AccountService struct {
	users  UserRepository
	hasher PasswordHasher
	clock  Clock
}

func NewAccountService(users UserRepository, hasher PasswordHasher, clock Clock) *AccountService {
	return &AccountService{users: users, hasher: hasher, clock: clock}
}

func (s *AccountService) Profile(ctx context.Context, userID string) (Profile, error) {
	user, err := s.findUser(ctx, userID)
	if err != nil {
		return Profile{}, err
	}
	return Profile{UserID: user.ID, Email: string(user.Email)}, nil
}

func (s *AccountService) ChangePassword(ctx context.Context, in PasswordChange) error {
	password, err := account.ParsePassword(in.New)
	if err != nil {
		return err
	}
	user, err := s.findUser(ctx, in.UserID)
	if err != nil {
		return err
	}
	if err := s.ensureCurrentPassword(user, in.Current); err != nil {
		return err
	}
	encoded, err := s.hash(password)
	if err != nil {
		return err
	}
	if err := s.users.UpdatePassword(ctx, user.ID, encoded); err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	return nil
}

func (s *AccountService) ResetPassword(ctx context.Context, in PasswordReset) error {
	secret, err := token.Parse(in.Token)
	if err != nil {
		return account.ErrResetTokenNotFound
	}
	password, err := account.ParsePassword(in.Password)
	if err != nil {
		return err
	}
	encoded, err := s.hash(password)
	if err != nil {
		return err
	}
	err = s.users.RedeemReset(ctx, secret.Hash(), s.clock.Now(), encoded)
	if err != nil && !errors.Is(err, account.ErrResetTokenNotFound) {
		return fmt.Errorf("redeem reset: %w", err)
	}
	return err
}

func (s *AccountService) findUser(ctx context.Context, userID string) (account.User, error) {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil && !errors.Is(err, account.ErrUserNotFound) {
		return account.User{}, fmt.Errorf("find user: %w", err)
	}
	return user, err
}

func (s *AccountService) ensureCurrentPassword(user account.User, current string) error {
	matches, err := s.hasher.Matches(user.PasswordHash, current)
	if err != nil {
		return fmt.Errorf("verify password: %w", err)
	}
	if !matches {
		return account.ErrInvalidCredentials
	}
	return nil
}

func (s *AccountService) hash(password account.Password) (string, error) {
	encoded, err := s.hasher.Hash(password)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return encoded, nil
}
