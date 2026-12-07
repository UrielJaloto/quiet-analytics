package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
)

const dummyHash = "$argon2id$v=19$m=19456,t=2,p=1$AAAAAAAAAAAAAAAAAAAAAA$v0b1Qkhr1Wg4Y7xPEkv+V2Q9KwYw1/LVwKHe2rWQSpY"

type UserFinder interface {
	FindByEmail(ctx context.Context, e account.Email) (account.User, error)
}

type SessionRepository interface {
	Create(ctx context.Context, s account.Session) error
	FindByHash(ctx context.Context, h token.Hash) (account.Session, error)
	Delete(ctx context.Context, h token.Hash) error
}

type PasswordHasher interface {
	Matches(encoded string, plain string) (bool, error)
}

type TokenGenerator interface {
	NewToken() token.Token
}

type Clock interface {
	Now() time.Time
}

type Credentials struct {
	Email    string
	Password string
}

type SignedIn struct {
	Token     string
	ExpiresAt time.Time
}

type Viewer struct {
	UserID string
	Email  string
	CSRF   string
}

type AuthService struct {
	users    UserFinder
	sessions SessionRepository
	hasher   PasswordHasher
	tokens   TokenGenerator
	clock    Clock
}

func NewAuthService(users UserFinder, sessions SessionRepository, hasher PasswordHasher, tokens TokenGenerator, clock Clock) *AuthService {
	return &AuthService{users: users, sessions: sessions, hasher: hasher, tokens: tokens, clock: clock}
}

func (s *AuthService) SignIn(ctx context.Context, in Credentials) (SignedIn, error) {
	user, err := s.findUser(ctx, in.Email)
	if errors.Is(err, account.ErrUserNotFound) {
		return SignedIn{}, s.rejectUnknown(in.Password)
	}
	if err != nil {
		return SignedIn{}, err
	}
	if err := s.verify(user.PasswordHash, in.Password); err != nil {
		return SignedIn{}, err
	}
	secrets := account.SessionSecrets{Token: s.tokens.NewToken(), CSRF: s.tokens.NewToken()}
	session := account.NewSession(user, secrets, s.clock.Now())
	if err := s.sessions.Create(ctx, session); err != nil {
		return SignedIn{}, fmt.Errorf("create session: %w", err)
	}
	return SignedIn{Token: secrets.Token.String(), ExpiresAt: session.ExpiresAt}, nil
}

func (s *AuthService) Authenticate(ctx context.Context, sessionToken string) (Viewer, error) {
	secret, err := token.Parse(sessionToken)
	if err != nil {
		return Viewer{}, account.ErrSessionNotFound
	}
	session, err := s.findSession(ctx, secret.Hash())
	if err != nil {
		return Viewer{}, err
	}
	if !session.Active(s.clock.Now()) {
		return Viewer{}, s.expire(ctx, session)
	}
	return Viewer{UserID: session.UserID, Email: string(session.Email), CSRF: session.CSRF.String()}, nil
}

func (s *AuthService) SignOut(ctx context.Context, sessionToken string) error {
	secret, err := token.Parse(sessionToken)
	if err != nil {
		return nil
	}
	return s.delete(ctx, secret.Hash())
}

func (s *AuthService) findUser(ctx context.Context, email string) (account.User, error) {
	address, err := account.ParseEmail(email)
	if err != nil {
		return account.User{}, account.ErrUserNotFound
	}
	user, err := s.users.FindByEmail(ctx, address)
	if err != nil && !errors.Is(err, account.ErrUserNotFound) {
		return account.User{}, fmt.Errorf("find user: %w", err)
	}
	return user, err
}

func (s *AuthService) findSession(ctx context.Context, hash token.Hash) (account.Session, error) {
	session, err := s.sessions.FindByHash(ctx, hash)
	if err != nil && !errors.Is(err, account.ErrSessionNotFound) {
		return account.Session{}, fmt.Errorf("find session: %w", err)
	}
	return session, err
}

func (s *AuthService) rejectUnknown(password string) error {
	if _, err := s.hasher.Matches(dummyHash, password); err != nil {
		return fmt.Errorf("verify password: %w", err)
	}
	return account.ErrInvalidCredentials
}

func (s *AuthService) verify(encoded, password string) error {
	matches, err := s.hasher.Matches(encoded, password)
	if err != nil {
		return fmt.Errorf("verify password: %w", err)
	}
	if !matches {
		return account.ErrInvalidCredentials
	}
	return nil
}

func (s *AuthService) expire(ctx context.Context, session account.Session) error {
	if err := s.delete(ctx, session.TokenHash); err != nil {
		return err
	}
	return account.ErrSessionNotFound
}

func (s *AuthService) delete(ctx context.Context, hash token.Hash) error {
	if err := s.sessions.Delete(ctx, hash); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}
