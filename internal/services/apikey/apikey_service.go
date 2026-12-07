package apikey

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/apikey"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
)

type APIKeyRepository interface {
	Create(ctx context.Context, k apikey.APIKey) (apikey.APIKey, error)
	Active(ctx context.Context, teamID string) ([]apikey.APIKey, error)
	Revoke(ctx context.Context, teamID string, id string) error
	FindActive(ctx context.Context, hash token.Hash) (apikey.APIKey, error)
	MarkUsed(ctx context.Context, id string, at time.Time) error
}

type MembershipReader interface {
	Membership(ctx context.Context, teamID string, userID string) (team.Membership, error)
}

type TokenGenerator interface {
	NewToken() token.Token
}

type Clock interface {
	Now() time.Time
}

type NewKey struct {
	ActorID string
	TeamID  string
	Name    string
}

type KeyRevocation struct {
	ActorID string
	TeamID  string
	KeyID   string
}

type KeyView struct {
	ID          string
	Name        string
	Prefix      string
	CreatedAt   time.Time
	LastUsedAt  time.Time
	HasBeenUsed bool
}

type CreatedKey struct {
	Key    KeyView
	Secret string
}

type KeyPrincipal struct {
	KeyID  string
	TeamID string
}

type APIKeyService struct {
	keys    APIKeyRepository
	members MembershipReader
	tokens  TokenGenerator
	clock   Clock
}

func NewAPIKeyService(keys APIKeyRepository, members MembershipReader, tokens TokenGenerator, clock Clock) *APIKeyService {
	return &APIKeyService{keys: keys, members: members, tokens: tokens, clock: clock}
}

func (s *APIKeyService) Create(ctx context.Context, in NewKey) (CreatedKey, error) {
	name, err := apikey.ParseKeyName(in.Name)
	if err != nil {
		return CreatedKey{}, err
	}
	active, err := s.adminKeys(ctx, in.TeamID, in.ActorID)
	if err != nil {
		return CreatedKey{}, err
	}
	if len(active) >= apikey.MaximumActivePerTeam {
		return CreatedKey{}, apikey.ErrKeyLimit
	}
	secret := apikey.NewSecret(s.tokens.NewToken())
	created, err := s.keys.Create(ctx, secret.Issue(in.TeamID, name))
	if err != nil {
		return CreatedKey{}, fmt.Errorf("create key: %w", err)
	}
	return CreatedKey{Key: toView(created), Secret: string(secret)}, nil
}

func (s *APIKeyService) List(ctx context.Context, actorID, teamID string) ([]KeyView, error) {
	active, err := s.adminKeys(ctx, teamID, actorID)
	if err != nil {
		return nil, err
	}
	views := make([]KeyView, 0, len(active))
	for _, key := range active {
		views = append(views, toView(key))
	}
	return views, nil
}

func (s *APIKeyService) Revoke(ctx context.Context, in KeyRevocation) error {
	if err := s.requireAdmin(ctx, in.TeamID, in.ActorID); err != nil {
		return err
	}
	err := s.keys.Revoke(ctx, in.TeamID, in.KeyID)
	if err == nil || errors.Is(err, apikey.ErrKeyNotFound) {
		return err
	}
	return fmt.Errorf("revoke key: %w", err)
}

func (s *APIKeyService) Authenticate(ctx context.Context, secret string) (KeyPrincipal, error) {
	parsed, err := apikey.ParseSecret(secret)
	if err != nil {
		return KeyPrincipal{}, err
	}
	key, err := s.keys.FindActive(ctx, parsed.Hash())
	if errors.Is(err, apikey.ErrKeyNotFound) {
		return KeyPrincipal{}, err
	}
	if err != nil {
		return KeyPrincipal{}, fmt.Errorf("find key: %w", err)
	}
	if err := s.recordUsage(ctx, key); err != nil {
		return KeyPrincipal{}, err
	}
	return KeyPrincipal{KeyID: key.ID, TeamID: key.TeamID}, nil
}

func (s *APIKeyService) adminKeys(ctx context.Context, teamID, actorID string) ([]apikey.APIKey, error) {
	if err := s.requireAdmin(ctx, teamID, actorID); err != nil {
		return nil, err
	}
	active, err := s.keys.Active(ctx, teamID)
	if err != nil {
		return nil, fmt.Errorf("list keys: %w", err)
	}
	return active, nil
}

func (s *APIKeyService) requireAdmin(ctx context.Context, teamID, actorID string) error {
	membership, err := s.members.Membership(ctx, teamID, actorID)
	if errors.Is(err, team.ErrTeamNotFound) {
		return err
	}
	if err != nil {
		return fmt.Errorf("find membership: %w", err)
	}
	if !membership.Role.Manages() {
		return team.ErrAdminRequired
	}
	return nil
}

func (s *APIKeyService) recordUsage(ctx context.Context, key apikey.APIKey) error {
	now := s.clock.Now()
	if !key.UsageStale(now) {
		return nil
	}
	if err := s.keys.MarkUsed(ctx, key.ID, now); err != nil {
		return fmt.Errorf("mark key used: %w", err)
	}
	return nil
}

func toView(key apikey.APIKey) KeyView {
	return KeyView{
		ID:          key.ID,
		Name:        string(key.Name),
		Prefix:      key.Prefix,
		CreatedAt:   key.CreatedAt,
		LastUsedAt:  key.LastUsedAt,
		HasBeenUsed: key.HasBeenUsed(),
	}
}
