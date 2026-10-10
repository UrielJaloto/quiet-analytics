package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
)

const (
	createSessionSQL = `INSERT INTO user_sessions (token_hash, user_id, csrf, expires_at) VALUES ($1, $2, $3, $4)`
	findSessionSQL   = `SELECT s.user_id, u.email, s.csrf, s.expires_at FROM user_sessions s JOIN users u ON u.id = s.user_id WHERE s.token_hash = $1`
	deleteSessionSQL = `DELETE FROM user_sessions WHERE token_hash = $1`
)

type SessionRepository struct {
	pool *pgxpool.Pool
}

func NewSessionRepository(pool *pgxpool.Pool) *SessionRepository {
	return &SessionRepository{pool: pool}
}

func (r *SessionRepository) Create(ctx context.Context, session account.Session) error {
	if _, err := r.pool.Exec(ctx, createSessionSQL, session.TokenHash[:], session.UserID, session.CSRF.String(), session.ExpiresAt.UTC()); err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	return nil
}

func (r *SessionRepository) FindByHash(ctx context.Context, hash token.Hash) (account.Session, error) {
	session := account.Session{TokenHash: hash}
	var email, csrf string
	err := r.pool.QueryRow(ctx, findSessionSQL, hash[:]).Scan(&session.UserID, &email, &csrf, &session.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return account.Session{}, account.ErrSessionNotFound
	}
	if err != nil {
		return account.Session{}, fmt.Errorf("find session: %w", err)
	}
	session.Email = account.Email(email)
	session.CSRF = token.Token(csrf)
	session.ExpiresAt = session.ExpiresAt.UTC()
	return session, nil
}

func (r *SessionRepository) Delete(ctx context.Context, hash token.Hash) error {
	if _, err := r.pool.Exec(ctx, deleteSessionSQL, hash[:]); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}
