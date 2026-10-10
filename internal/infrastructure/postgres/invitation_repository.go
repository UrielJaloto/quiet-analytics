package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
)

const (
	invitationColumns    = `SELECT i.id, i.team_id, t.name, i.email, i.role, i.token_hash, i.expires_at FROM invitations i JOIN teams t ON t.id = i.team_id`
	replaceInvitationSQL = `INSERT INTO invitations (team_id, email, role, token_hash, expires_at) VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (team_id, email) DO UPDATE SET role = EXCLUDED.role, token_hash = EXCLUDED.token_hash, expires_at = EXCLUDED.expires_at, created_at = now()
RETURNING id`
	pendingInvitationsSQL = invitationColumns + ` WHERE i.team_id = $1 ORDER BY i.email`
	findInvitationSQL     = invitationColumns + ` WHERE i.token_hash = $1`
	revokeInvitationSQL   = `DELETE FROM invitations WHERE team_id = $1 AND id = $2`
	acceptInvitationSQL   = `WITH accepted AS (DELETE FROM invitations WHERE id = $1 RETURNING team_id),
joined AS (INSERT INTO memberships (team_id, user_id, role) SELECT team_id, $2, $3 FROM accepted RETURNING team_id)
SELECT count(*) FROM joined`
)

type InvitationRepository struct {
	pool *pgxpool.Pool
}

func NewInvitationRepository(pool *pgxpool.Pool) *InvitationRepository {
	return &InvitationRepository{pool: pool}
}

func (r *InvitationRepository) Replace(ctx context.Context, invitation team.Invitation) (team.Invitation, error) {
	hash := invitation.TokenHash
	arguments := []any{invitation.TeamID, string(invitation.Email), string(invitation.Role), hash[:], invitation.ExpiresAt.UTC()}
	if err := r.pool.QueryRow(ctx, replaceInvitationSQL, arguments...).Scan(&invitation.ID); err != nil {
		return team.Invitation{}, fmt.Errorf("replace invitation: %w", err)
	}
	return invitation, nil
}

func (r *InvitationRepository) Pending(ctx context.Context, teamID string) ([]team.Invitation, error) {
	rows, _ := r.pool.Query(ctx, pendingInvitationsSQL, teamID)
	invitations, err := pgx.CollectRows(rows, scanInvitation)
	if err != nil {
		return nil, fmt.Errorf("list invitations: %w", err)
	}
	return append([]team.Invitation{}, invitations...), nil
}

func (r *InvitationRepository) Revoke(ctx context.Context, teamID string, id string) error {
	revoked, err := r.pool.Exec(ctx, revokeInvitationSQL, teamID, id)
	if err != nil {
		return fmt.Errorf("revoke invitation: %w", err)
	}
	if revoked.RowsAffected() == 0 {
		return team.ErrInvitationNotFound
	}
	return nil
}

func (r *InvitationRepository) FindPending(ctx context.Context, hash token.Hash) (team.Invitation, error) {
	rows, _ := r.pool.Query(ctx, findInvitationSQL, hash[:])
	invitation, err := pgx.CollectExactlyOneRow(rows, scanInvitation)
	if errors.Is(err, pgx.ErrNoRows) {
		return team.Invitation{}, team.ErrInvitationNotFound
	}
	if err != nil {
		return team.Invitation{}, fmt.Errorf("find invitation: %w", err)
	}
	return invitation, nil
}

func (r *InvitationRepository) Accept(ctx context.Context, invitation team.Invitation, userID string) error {
	var joined int64
	err := r.pool.QueryRow(ctx, acceptInvitationSQL, invitation.ID, userID, string(invitation.Role)).Scan(&joined)
	if isUniqueViolation(err) {
		return team.ErrAlreadyMember
	}
	if err != nil {
		return fmt.Errorf("accept invitation: %w", err)
	}
	if joined == 0 {
		return team.ErrInvitationNotFound
	}
	return nil
}

func scanInvitation(row pgx.CollectableRow) (team.Invitation, error) {
	var invitation team.Invitation
	var teamName, email, role string
	var hash []byte
	err := row.Scan(&invitation.ID, &invitation.TeamID, &teamName, &email, &role, &hash, &invitation.ExpiresAt)
	invitation.TeamName = team.TeamName(teamName)
	invitation.Email = account.Email(email)
	invitation.Role = team.Role(role)
	copy(invitation.TokenHash[:], hash)
	invitation.ExpiresAt = invitation.ExpiresAt.UTC()
	return invitation, err
}
