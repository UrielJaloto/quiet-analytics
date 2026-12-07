package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
	"github.com/UrielJaloto/quiet-analytics/internal/services/registration"
)

const (
	countUsersSQL     = `SELECT count(*) FROM users`
	createWithTeamSQL = `WITH new_user AS (INSERT INTO users (email, password_hash) VALUES ($1, $2) RETURNING id),
new_team AS (INSERT INTO teams (name) VALUES ($3) RETURNING id)
INSERT INTO memberships (team_id, user_id, role) SELECT new_team.id, new_user.id, 'admin' FROM new_user, new_team RETURNING user_id`
	createInvitedSQL = `WITH invitation AS (DELETE FROM invitations WHERE id = $3 RETURNING team_id),
new_user AS (INSERT INTO users (email, password_hash) SELECT $1, $2 FROM invitation RETURNING id)
INSERT INTO memberships (team_id, user_id, role) SELECT invitation.team_id, new_user.id, $4 FROM invitation, new_user RETURNING user_id`
	findUserByEmailSQL = `SELECT id, email, password_hash, created_at FROM users WHERE email = $1`
	findUserByIDSQL    = `SELECT id, email, password_hash, created_at FROM users WHERE id = $1`
	updatePasswordSQL  = `WITH updated AS (UPDATE users SET password_hash = $2 WHERE id = $1 RETURNING id),
revoked AS (DELETE FROM user_sessions WHERE user_id IN (SELECT id FROM updated))
SELECT count(*) FROM updated`
	saveResetTokenSQL = `INSERT INTO reset_tokens (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`
	redeemResetSQL    = `WITH redeemed AS (UPDATE reset_tokens SET used_at = $2 WHERE token_hash = $1 AND used_at IS NULL AND expires_at > $2 RETURNING user_id),
updated AS (UPDATE users SET password_hash = $3 WHERE id IN (SELECT user_id FROM redeemed) RETURNING id),
revoked AS (DELETE FROM user_sessions WHERE user_id IN (SELECT id FROM updated))
SELECT count(*) FROM redeemed`
)

type UserRepository struct {
	pool *pgxpool.Pool
}

func NewUserRepository(pool *pgxpool.Pool) *UserRepository {
	return &UserRepository{pool: pool}
}

func (r *UserRepository) CountUsers(ctx context.Context) (int64, error) {
	var count int64
	if err := r.pool.QueryRow(ctx, countUsersSQL).Scan(&count); err != nil {
		return 0, fmt.Errorf("count users: %w", err)
	}
	return count, nil
}

func (r *UserRepository) CreateOwner(ctx context.Context, user registration.NewUser, name team.TeamName) (string, error) {
	var userID string
	err := r.pool.QueryRow(ctx, createWithTeamSQL, string(user.Email), user.PasswordHash, string(name)).Scan(&userID)
	if isUniqueViolation(err) {
		return "", account.ErrEmailTaken
	}
	if err != nil {
		return "", fmt.Errorf("create user with team: %w", err)
	}
	return userID, nil
}

func (r *UserRepository) CreateInvited(ctx context.Context, user registration.NewUser, invitation team.Invitation) (string, error) {
	var userID string
	err := r.pool.QueryRow(ctx, createInvitedSQL, string(user.Email), user.PasswordHash, invitation.ID, string(invitation.Role)).Scan(&userID)
	if isUniqueViolation(err) {
		return "", account.ErrEmailTaken
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return "", team.ErrInvitationNotFound
	}
	if err != nil {
		return "", fmt.Errorf("create invited user: %w", err)
	}
	return userID, nil
}

func (r *UserRepository) FindByEmail(ctx context.Context, email account.Email) (account.User, error) {
	return r.findUser(ctx, findUserByEmailSQL, string(email))
}

func (r *UserRepository) FindByID(ctx context.Context, id string) (account.User, error) {
	return r.findUser(ctx, findUserByIDSQL, id)
}

func (r *UserRepository) UpdatePassword(ctx context.Context, userID string, encoded string) error {
	var updated int64
	if err := r.pool.QueryRow(ctx, updatePasswordSQL, userID, encoded).Scan(&updated); err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	if updated == 0 {
		return account.ErrUserNotFound
	}
	return nil
}

func (r *UserRepository) SaveResetToken(ctx context.Context, reset account.ResetToken) error {
	if _, err := r.pool.Exec(ctx, saveResetTokenSQL, reset.Hash[:], reset.UserID, reset.ExpiresAt.UTC()); err != nil {
		return fmt.Errorf("save reset token: %w", err)
	}
	return nil
}

func (r *UserRepository) RedeemReset(ctx context.Context, hash token.Hash, now time.Time, encoded string) error {
	var redeemed int64
	if err := r.pool.QueryRow(ctx, redeemResetSQL, hash[:], now.UTC(), encoded).Scan(&redeemed); err != nil {
		return fmt.Errorf("redeem reset token: %w", err)
	}
	if redeemed == 0 {
		return account.ErrResetTokenNotFound
	}
	return nil
}

func (r *UserRepository) findUser(ctx context.Context, query string, argument string) (account.User, error) {
	var user account.User
	var email string
	err := r.pool.QueryRow(ctx, query, argument).Scan(&user.ID, &email, &user.PasswordHash, &user.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return account.User{}, account.ErrUserNotFound
	}
	if err != nil {
		return account.User{}, fmt.Errorf("find user: %w", err)
	}
	user.Email = account.Email(email)
	user.CreatedAt = user.CreatedAt.UTC()
	return user, nil
}
