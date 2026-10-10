package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/apikey"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
)

const (
	apiKeyColumns     = `SELECT id, team_id, name, prefix, token_hash, created_at, last_used_at FROM api_keys`
	createAPIKeySQL   = `INSERT INTO api_keys (team_id, name, prefix, token_hash) VALUES ($1, $2, $3, $4) RETURNING id, created_at`
	activeAPIKeysSQL  = apiKeyColumns + ` WHERE team_id = $1 AND revoked_at IS NULL ORDER BY created_at, id`
	findAPIKeySQL     = apiKeyColumns + ` WHERE token_hash = $1 AND revoked_at IS NULL`
	revokeAPIKeySQL   = `UPDATE api_keys SET revoked_at = now() WHERE team_id = $1 AND id = $2 AND revoked_at IS NULL`
	markAPIKeyUsedSQL = `UPDATE api_keys SET last_used_at = $2 WHERE id = $1`
)

type APIKeyRepository struct {
	pool *pgxpool.Pool
}

func NewAPIKeyRepository(pool *pgxpool.Pool) *APIKeyRepository {
	return &APIKeyRepository{pool: pool}
}

func (r *APIKeyRepository) Create(ctx context.Context, key apikey.APIKey) (apikey.APIKey, error) {
	arguments := []any{key.TeamID, string(key.Name), key.Prefix, key.Hash[:]}
	if err := r.pool.QueryRow(ctx, createAPIKeySQL, arguments...).Scan(&key.ID, &key.CreatedAt); err != nil {
		return apikey.APIKey{}, fmt.Errorf("create api key: %w", err)
	}
	key.CreatedAt = key.CreatedAt.UTC()
	return key, nil
}

func (r *APIKeyRepository) Active(ctx context.Context, teamID string) ([]apikey.APIKey, error) {
	rows, _ := r.pool.Query(ctx, activeAPIKeysSQL, teamID)
	keys, err := pgx.CollectRows(rows, scanAPIKey)
	if err != nil {
		return nil, fmt.Errorf("list api keys: %w", err)
	}
	return append([]apikey.APIKey{}, keys...), nil
}

func (r *APIKeyRepository) Revoke(ctx context.Context, teamID string, id string) error {
	revoked, err := r.pool.Exec(ctx, revokeAPIKeySQL, teamID, id)
	if err != nil {
		return fmt.Errorf("revoke api key: %w", err)
	}
	if revoked.RowsAffected() == 0 {
		return apikey.ErrKeyNotFound
	}
	return nil
}

func (r *APIKeyRepository) FindActive(ctx context.Context, hash token.Hash) (apikey.APIKey, error) {
	rows, _ := r.pool.Query(ctx, findAPIKeySQL, hash[:])
	key, err := pgx.CollectExactlyOneRow(rows, scanAPIKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return apikey.APIKey{}, apikey.ErrKeyNotFound
	}
	if err != nil {
		return apikey.APIKey{}, fmt.Errorf("find api key: %w", err)
	}
	return key, nil
}

func (r *APIKeyRepository) MarkUsed(ctx context.Context, id string, at time.Time) error {
	if _, err := r.pool.Exec(ctx, markAPIKeyUsedSQL, id, at.UTC()); err != nil {
		return fmt.Errorf("mark api key used: %w", err)
	}
	return nil
}

func scanAPIKey(row pgx.CollectableRow) (apikey.APIKey, error) {
	var key apikey.APIKey
	var name string
	var hash []byte
	var lastUsedAt *time.Time
	err := row.Scan(&key.ID, &key.TeamID, &name, &key.Prefix, &hash, &key.CreatedAt, &lastUsedAt)
	key.Name = apikey.KeyName(name)
	copy(key.Hash[:], hash)
	key.CreatedAt = key.CreatedAt.UTC()
	if lastUsedAt != nil {
		key.LastUsedAt = lastUsedAt.UTC()
	}
	return key, err
}
