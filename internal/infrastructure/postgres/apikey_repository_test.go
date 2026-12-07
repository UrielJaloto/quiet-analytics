//go:build integration

package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/apikey"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
	apikeyservice "github.com/UrielJaloto/quiet-analytics/internal/services/apikey"
)

var _ apikeyservice.APIKeyRepository = (*APIKeyRepository)(nil)

func createKey(t *testing.T, pool *pgxpool.Pool, teamID string, seed byte) apikey.APIKey {
	t.Helper()
	secret := apikey.NewSecret(token.NewToken([token.Size]byte{seed, 3}))
	created, err := NewAPIKeyRepository(pool).Create(context.Background(), secret.Issue(teamID, "deploy"))
	if err != nil || created.ID == "" || created.CreatedAt.Location() != time.UTC {
		t.Fatalf("Create = %+v, %v; want an ID and a UTC time", created, err)
	}
	return created
}

func TestAPIKey_CreateFindRevoke(t *testing.T) {
	pool := newTestPool(t)
	keys := NewAPIKeyRepository(pool)
	ctx := context.Background()
	teamID := teamOf(t, pool, createUser(t, pool, "ana@example.com"))
	created := createKey(t, pool, teamID, 1)

	found, err := keys.FindActive(ctx, created.Hash)
	if err != nil || found != created || found.HasBeenUsed() {
		t.Fatalf("FindActive = %+v, %v; want %+v unused", found, err, created)
	}
	if active, err := keys.Active(ctx, teamID); err != nil || len(active) != 1 || active[0] != created {
		t.Errorf("Active = %+v, %v; want only the new key", active, err)
	}
	if err := keys.Revoke(ctx, teamID, created.ID); err != nil {
		t.Fatalf("Revoke = %v", err)
	}
	if _, err := keys.FindActive(ctx, created.Hash); !errors.Is(err, apikey.ErrKeyNotFound) {
		t.Errorf("FindActive(revoked) = %v, want ErrKeyNotFound", err)
	}
	if err := keys.Revoke(ctx, teamID, created.ID); !errors.Is(err, apikey.ErrKeyNotFound) {
		t.Errorf("second Revoke = %v, want ErrKeyNotFound", err)
	}
	if active, err := keys.Active(ctx, teamID); active == nil || len(active) != 0 || err != nil {
		t.Errorf("Active after revoke = %#v, %v; want an empty non-nil slice", active, err)
	}
}

func TestAPIKey_MarkUsed(t *testing.T) {
	pool := newTestPool(t)
	keys := NewAPIKeyRepository(pool)
	ctx := context.Background()
	created := createKey(t, pool, teamOf(t, pool, createUser(t, pool, "ana@example.com")), 1)
	usedAt := time.Date(2026, 3, 1, 12, 30, 0, 0, time.FixedZone("BRT", -3*3600))

	if err := keys.MarkUsed(ctx, created.ID, usedAt); err != nil {
		t.Fatalf("MarkUsed = %v", err)
	}

	found, err := keys.FindActive(ctx, created.Hash)
	if err != nil || !found.LastUsedAt.Equal(usedAt) || found.LastUsedAt.Location() != time.UTC {
		t.Errorf("LastUsedAt = %v, %v; want %v in UTC", found.LastUsedAt, err, usedAt)
	}
}

func TestAPIKey_RevokeOtherTeam(t *testing.T) {
	pool := newTestPool(t)
	keys := NewAPIKeyRepository(pool)
	teamA := teamOf(t, pool, createUser(t, pool, "ana@example.com"))
	teamB := teamOf(t, pool, createUser(t, pool, "bob@example.com"))
	created := createKey(t, pool, teamA, 1)

	err := keys.Revoke(context.Background(), teamB, created.ID)

	if !errors.Is(err, apikey.ErrKeyNotFound) {
		t.Errorf("Revoke = %v, want ErrKeyNotFound", err)
	}
	if _, err := keys.FindActive(context.Background(), created.Hash); err != nil {
		t.Errorf("FindActive = %v, want the key still active", err)
	}
}
