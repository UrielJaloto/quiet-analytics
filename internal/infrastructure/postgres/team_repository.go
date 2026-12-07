package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
)

const (
	membershipColumns    = `SELECT m.team_id, t.name, m.user_id, u.email, m.role FROM memberships m JOIN teams t ON t.id = m.team_id JOIN users u ON u.id = m.user_id`
	countAdministeredSQL = `SELECT count(*) FROM memberships WHERE user_id = $1 AND role = 'admin'`
	createTeamSQL        = `WITH new_team AS (INSERT INTO teams (name) VALUES ($1) RETURNING id, created_at),
admin AS (INSERT INTO memberships (team_id, user_id, role) SELECT id, $2, 'admin' FROM new_team)
SELECT id, created_at FROM new_team`
	renameTeamSQL       = `UPDATE teams SET name = $2 WHERE id = $1`
	findMembershipSQL   = membershipColumns + ` WHERE m.team_id = $1 AND m.user_id = $2`
	listMembershipsSQL  = membershipColumns + ` WHERE m.user_id = $1 ORDER BY t.name, t.id`
	listMembersSQL      = membershipColumns + ` WHERE m.team_id = $1 ORDER BY u.email`
	updateRoleSQL       = `UPDATE memberships SET role = $3 WHERE team_id = $1 AND user_id = $2`
	removeMembershipSQL = `DELETE FROM memberships WHERE team_id = $1 AND user_id = $2`
)

type TeamRepository struct {
	pool *pgxpool.Pool
}

func NewTeamRepository(pool *pgxpool.Pool) *TeamRepository {
	return &TeamRepository{pool: pool}
}

func (r *TeamRepository) CountAdministered(ctx context.Context, userID string) (int64, error) {
	var count int64
	if err := r.pool.QueryRow(ctx, countAdministeredSQL, userID).Scan(&count); err != nil {
		return 0, fmt.Errorf("count administered teams: %w", err)
	}
	return count, nil
}

func (r *TeamRepository) Create(ctx context.Context, name team.TeamName, adminID string) (team.Team, error) {
	created := team.Team{Name: name}
	if err := r.pool.QueryRow(ctx, createTeamSQL, string(name), adminID).Scan(&created.ID, &created.CreatedAt); err != nil {
		return team.Team{}, fmt.Errorf("create team: %w", err)
	}
	created.CreatedAt = created.CreatedAt.UTC()
	return created, nil
}

func (r *TeamRepository) Rename(ctx context.Context, teamID string, name team.TeamName) error {
	renamed, err := r.pool.Exec(ctx, renameTeamSQL, teamID, string(name))
	if err != nil {
		return fmt.Errorf("rename team: %w", err)
	}
	if renamed.RowsAffected() == 0 {
		return team.ErrTeamNotFound
	}
	return nil
}

func (r *TeamRepository) Membership(ctx context.Context, teamID string, userID string) (team.Membership, error) {
	rows, _ := r.pool.Query(ctx, findMembershipSQL, teamID, userID)
	membership, err := pgx.CollectExactlyOneRow(rows, scanMembership)
	if errors.Is(err, pgx.ErrNoRows) {
		return team.Membership{}, team.ErrTeamNotFound
	}
	if err != nil {
		return team.Membership{}, fmt.Errorf("find membership: %w", err)
	}
	return membership, nil
}

func (r *TeamRepository) Memberships(ctx context.Context, userID string) ([]team.Membership, error) {
	return r.listMemberships(ctx, listMembershipsSQL, userID)
}

func (r *TeamRepository) Members(ctx context.Context, teamID string) ([]team.Membership, error) {
	return r.listMemberships(ctx, listMembersSQL, teamID)
}

func (r *TeamRepository) UpdateRole(ctx context.Context, teamID string, userID string, role team.Role) error {
	return r.changeMembership(ctx, "update role", updateRoleSQL, teamID, userID, string(role))
}

func (r *TeamRepository) DeleteMember(ctx context.Context, teamID string, userID string) error {
	return r.changeMembership(ctx, "remove member", removeMembershipSQL, teamID, userID)
}

func (r *TeamRepository) listMemberships(ctx context.Context, query string, id string) ([]team.Membership, error) {
	rows, _ := r.pool.Query(ctx, query, id)
	memberships, err := pgx.CollectRows(rows, scanMembership)
	if err != nil {
		return nil, fmt.Errorf("list memberships: %w", err)
	}
	return append([]team.Membership{}, memberships...), nil
}

func (r *TeamRepository) changeMembership(ctx context.Context, operation string, query string, arguments ...any) error {
	changed, err := r.pool.Exec(ctx, query, arguments...)
	if err != nil {
		return fmt.Errorf("%s: %w", operation, err)
	}
	if changed.RowsAffected() == 0 {
		return team.ErrMemberNotFound
	}
	return nil
}

func scanMembership(row pgx.CollectableRow) (team.Membership, error) {
	var membership team.Membership
	var teamName, email, role string
	err := row.Scan(&membership.TeamID, &teamName, &membership.UserID, &email, &role)
	membership.TeamName = team.TeamName(teamName)
	membership.Email = account.Email(email)
	membership.Role = team.Role(role)
	return membership, err
}
