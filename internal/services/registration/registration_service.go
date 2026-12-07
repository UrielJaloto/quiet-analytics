package registration

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
)

type NewUser struct {
	Email        account.Email
	PasswordHash string
}

type UserRegistry interface {
	CountUsers(ctx context.Context) (int64, error)
	CreateOwner(ctx context.Context, u NewUser, name team.TeamName) (string, error)
	CreateInvited(ctx context.Context, u NewUser, inv team.Invitation) (string, error)
}

type InvitationFinder interface {
	FindPending(ctx context.Context, hash token.Hash) (team.Invitation, error)
}

type PasswordHasher interface {
	Hash(p account.Password) (string, error)
}

type Clock interface {
	Now() time.Time
}

type SignUp struct {
	Email           string
	Password        string
	InvitationToken string
}

type Account struct {
	UserID string
	Email  string
}

type RegistrationService struct {
	users       UserRegistry
	invitations InvitationFinder
	hasher      PasswordHasher
	clock       Clock
	policy      account.Registration
}

func NewRegistrationService(users UserRegistry, invitations InvitationFinder, hasher PasswordHasher, clock Clock, policy account.Registration) *RegistrationService {
	return &RegistrationService{users: users, invitations: invitations, hasher: hasher, clock: clock, policy: policy}
}

func (s *RegistrationService) Register(ctx context.Context, in SignUp) (Account, error) {
	email, err := account.ParseEmail(in.Email)
	if err != nil {
		return Account{}, err
	}
	password, err := account.ParsePassword(in.Password)
	if err != nil {
		return Account{}, err
	}
	var userID string
	if in.InvitationToken == "" {
		userID, err = s.registerOpen(ctx, email, password)
	} else {
		userID, err = s.registerInvited(ctx, email, password, in.InvitationToken)
	}
	if err != nil {
		return Account{}, err
	}
	return Account{UserID: userID, Email: string(email)}, nil
}

func (s *RegistrationService) registerOpen(ctx context.Context, email account.Email, password account.Password) (string, error) {
	existing, err := s.users.CountUsers(ctx)
	if err != nil {
		return "", fmt.Errorf("count users: %w", err)
	}
	if !s.policy.AllowsSignUp(existing) {
		return "", account.ErrRegistrationClosed
	}
	user, err := s.newUser(email, password)
	if err != nil {
		return "", err
	}
	id, err := s.users.CreateOwner(ctx, user, team.PersonalTeamName(email))
	if err != nil {
		return "", fmt.Errorf("create user: %w", err)
	}
	return id, nil
}

func (s *RegistrationService) registerInvited(ctx context.Context, email account.Email, password account.Password, secret string) (string, error) {
	invitation, err := s.pendingInvitation(ctx, secret)
	if err != nil {
		return "", err
	}
	if !invitation.Active(s.clock.Now()) || invitation.Email != email {
		return "", team.ErrInvitationNotFound
	}
	user, err := s.newUser(email, password)
	if err != nil {
		return "", err
	}
	id, err := s.users.CreateInvited(ctx, user, invitation)
	if err != nil {
		return "", fmt.Errorf("create user: %w", err)
	}
	return id, nil
}

func (s *RegistrationService) pendingInvitation(ctx context.Context, secret string) (team.Invitation, error) {
	issued, err := token.Parse(secret)
	if err != nil {
		return team.Invitation{}, team.ErrInvitationNotFound
	}
	invitation, err := s.invitations.FindPending(ctx, issued.Hash())
	if errors.Is(err, team.ErrInvitationNotFound) {
		return team.Invitation{}, err
	}
	if err != nil {
		return team.Invitation{}, fmt.Errorf("find invitation: %w", err)
	}
	return invitation, nil
}

func (s *RegistrationService) newUser(email account.Email, password account.Password) (NewUser, error) {
	encoded, err := s.hasher.Hash(password)
	if err != nil {
		return NewUser{}, fmt.Errorf("hash password: %w", err)
	}
	return NewUser{Email: email, PasswordHash: encoded}, nil
}
