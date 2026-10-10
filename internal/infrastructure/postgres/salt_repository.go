package postgres

import (
	"context"
	"fmt"
	"io"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/visitor"
)

const (
	claimSaltSQL         = `INSERT INTO salts (day, value) VALUES ($1, $2) ON CONFLICT (day) DO UPDATE SET value = salts.value RETURNING value`
	deleteSaltsBeforeSQL = `DELETE FROM salts WHERE day < $1`
)

type SaltRepository struct {
	pool   *pgxpool.Pool
	random io.Reader
}

func NewSaltRepository(pool *pgxpool.Pool, random io.Reader) *SaltRepository {
	return &SaltRepository{pool: pool, random: random}
}

func (r *SaltRepository) Salt(ctx context.Context, day visitor.Day) (visitor.Salt, error) {
	var candidate visitor.Salt
	if _, err := io.ReadFull(r.random, candidate[:]); err != nil {
		return visitor.Salt{}, fmt.Errorf("generate salt: %w", err)
	}
	var stored []byte
	if err := r.pool.QueryRow(ctx, claimSaltSQL, day.Time(), candidate[:]).Scan(&stored); err != nil {
		return visitor.Salt{}, fmt.Errorf("claim salt: %w", err)
	}
	var salt visitor.Salt
	copy(salt[:], stored)
	return salt, nil
}

func (r *SaltRepository) DeleteBefore(ctx context.Context, day visitor.Day) (int64, error) {
	deleted, err := r.pool.Exec(ctx, deleteSaltsBeforeSQL, day.Time())
	if err != nil {
		return 0, fmt.Errorf("delete salts: %w", err)
	}
	return deleted.RowsAffected(), nil
}
