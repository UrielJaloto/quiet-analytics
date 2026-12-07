//go:build integration

package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
	"github.com/UrielJaloto/quiet-analytics/internal/services/apikey"
	"github.com/UrielJaloto/quiet-analytics/internal/services/invitation"
	"github.com/UrielJaloto/quiet-analytics/internal/services/registration"
	"github.com/UrielJaloto/quiet-analytics/internal/services/site"
	teamservice "github.com/UrielJaloto/quiet-analytics/internal/services/team"
)

var (
	_ teamservice.TeamRepository       = (*TeamRepository)(nil)
	_ teamservice.MembershipRepository = (*TeamRepository)(nil)
	_ invitation.MembershipReader      = (*TeamRepository)(nil)
	_ apikey.MembershipReader          = (*TeamRepository)(nil)
	_ site.MembershipReader            = (*TeamRepository)(nil)
	_ invitation.InvitationRepository  = (*InvitationRepository)(nil)
	_ registration.InvitationFinder    = (*InvitationRepository)(nil)
)

func TestTeam_CreateMakesActorAdmin(t *testing.T) {
	pool := newTestPool(t)
	teams := NewTeamRepository(pool)
	ctx := context.Background()
	userID := createUser(t, pool, "ana@example.com")

	created, err := teams.Create(ctx, "Second", userID)

	if err != nil || created.ID == "" || created.Name != "Second" || created.CreatedAt.Location() != time.UTC {
		t.Fatalf("Create = %+v, %v; want an ID, the name and a UTC time", created, err)
	}
	membership, err := teams.Membership(ctx, created.ID, userID)
	want := team.Membership{TeamID: created.ID, TeamName: "Second", UserID: userID, Email: "ana@example.com", Role: team.Admin}
	if err != nil || membership != want {
		t.Errorf("Membership = %+v, %v; want %+v", membership, err, want)
	}
	if count, err := teams.CountAdministered(ctx, userID); count != 2 || err != nil {
		t.Errorf("CountAdministered = %d, %v; want 2, nil", count, err)
	}
}

func TestTeam_Rename(t *testing.T) {
	pool := newTestPool(t)
	teams := NewTeamRepository(pool)
	ctx := context.Background()
	teamID := teamOf(t, pool, createUser(t, pool, "ana@example.com"))

	if err := teams.Rename(ctx, teamID, "Renamed"); err != nil {
		t.Fatalf("Rename = %v", err)
	}
	if count := countRows(t, pool, `SELECT count(*) FROM teams WHERE id = $1 AND name = 'Renamed'`, teamID); count != 1 {
		t.Errorf("renamed teams = %d, want 1", count)
	}
	if err := teams.Rename(ctx, unknownUUID, "Ghost"); !errors.Is(err, team.ErrTeamNotFound) {
		t.Errorf("Rename(unknown) = %v, want ErrTeamNotFound", err)
	}
}

func TestTeam_MembershipOfOutsider_IsNotFound(t *testing.T) {
	pool := newTestPool(t)
	teams := NewTeamRepository(pool)
	teamID := teamOf(t, pool, createUser(t, pool, "ana@example.com"))
	outsider := createUser(t, pool, "bob@example.com")

	_, err := teams.Membership(context.Background(), teamID, outsider)

	if !errors.Is(err, team.ErrTeamNotFound) {
		t.Errorf("Membership = %v, want ErrTeamNotFound", err)
	}
}

func TestTeam_MembershipsOrderedByTeamName(t *testing.T) {
	pool := newTestPool(t)
	teams := NewTeamRepository(pool)
	ctx := context.Background()
	userID := createUser(t, pool, "zed@example.com")
	for _, name := range []team.TeamName{"beta", "alpha"} {
		if _, err := teams.Create(ctx, name, userID); err != nil {
			t.Fatal(err)
		}
	}

	memberships, err := teams.Memberships(ctx, userID)

	names := teamNames(memberships)
	if err != nil || names != "alpha,beta,zed@example.com team" {
		t.Errorf("Memberships = %s, %v; want alpha,beta,zed@example.com team", names, err)
	}
	empty, err := teams.Memberships(ctx, unknownUUID)
	if empty == nil || len(empty) != 0 || err != nil {
		t.Errorf("Memberships(unknown) = %#v, %v; want an empty non-nil slice", empty, err)
	}
}

func teamNames(memberships []team.Membership) string {
	names := make([]string, 0, len(memberships))
	for _, membership := range memberships {
		names = append(names, string(membership.TeamName))
	}
	return strings.Join(names, ",")
}

func joinTeam(t *testing.T, teams *TeamRepository, teamID, userID string, role team.Role) {
	t.Helper()
	query := `INSERT INTO memberships (team_id, user_id, role) VALUES ($1, $2, $3)`
	if _, err := teams.pool.Exec(context.Background(), query, teamID, userID, string(role)); err != nil {
		t.Fatalf("join team = %v", err)
	}
}

func TestTeam_MembersOrderedByEmail_UpdateAndRemove(t *testing.T) {
	pool := newTestPool(t)
	teams := NewTeamRepository(pool)
	ctx := context.Background()
	teamID := teamOf(t, pool, createUser(t, pool, "zed@example.com"))
	viewerID := createUser(t, pool, "amy@example.com")
	joinTeam(t, teams, teamID, viewerID, team.Viewer)

	members, err := teams.Members(ctx, teamID)
	if err != nil || len(members) != 2 || members[0].Email != "amy@example.com" || members[1].Email != "zed@example.com" {
		t.Fatalf("Members = %+v, %v; want amy then zed", members, err)
	}
	if err := teams.UpdateRole(ctx, teamID, viewerID, team.Admin); err != nil {
		t.Fatalf("UpdateRole = %v", err)
	}
	if membership, _ := teams.Membership(ctx, teamID, viewerID); membership.Role != team.Admin {
		t.Errorf("role after UpdateRole = %s, want admin", membership.Role)
	}
	if err := teams.DeleteMember(ctx, teamID, viewerID); err != nil {
		t.Fatalf("Remove = %v", err)
	}
	if err := teams.DeleteMember(ctx, teamID, viewerID); !errors.Is(err, team.ErrMemberNotFound) {
		t.Errorf("second Remove = %v, want ErrMemberNotFound", err)
	}
	if err := teams.UpdateRole(ctx, teamID, viewerID, team.Viewer); !errors.Is(err, team.ErrMemberNotFound) {
		t.Errorf("UpdateRole(removed) = %v, want ErrMemberNotFound", err)
	}
}

func newInvitation(teamID, email string, role team.Role, seed byte) team.Invitation {
	secret := token.NewToken([token.Size]byte{seed, 7})
	return team.Invitation{TeamID: teamID, Email: account.Email(email), Role: role, TokenHash: secret.Hash(), ExpiresAt: time.Now().Add(time.Hour).Truncate(time.Microsecond).UTC()}
}

func TestInvitation_ReplaceKeepsOnePerEmail(t *testing.T) {
	pool := newTestPool(t)
	invitations := NewInvitationRepository(pool)
	ctx := context.Background()
	teamID := teamOf(t, pool, createUser(t, pool, "ana@example.com"))

	first, err := invitations.Replace(ctx, newInvitation(teamID, "bob@example.com", team.Viewer, 1))
	if err != nil || first.ID == "" {
		t.Fatalf("Replace = %+v, %v", first, err)
	}
	second, err := invitations.Replace(ctx, newInvitation(teamID, "bob@example.com", team.Admin, 2))
	if err != nil || second.ID != first.ID {
		t.Fatalf("second Replace = %+v, %v; want the same ID %s", second, err, first.ID)
	}

	if _, err := invitations.FindPending(ctx, first.TokenHash); !errors.Is(err, team.ErrInvitationNotFound) {
		t.Errorf("FindPending(old hash) = %v, want ErrInvitationNotFound", err)
	}
	found, err := invitations.FindPending(ctx, second.TokenHash)
	second.TeamName = "ana@example.com team"
	if err != nil || found != second {
		t.Errorf("FindPending = %+v, %v; want %+v", found, err, second)
	}
}

func TestInvitation_PendingOrderedByEmail_AndRevoke(t *testing.T) {
	pool := newTestPool(t)
	invitations := NewInvitationRepository(pool)
	ctx := context.Background()
	teamID := teamOf(t, pool, createUser(t, pool, "ana@example.com"))
	for index, email := range []string{"zoe@example.com", "bob@example.com"} {
		if _, err := invitations.Replace(ctx, newInvitation(teamID, email, team.Viewer, byte(index+1))); err != nil {
			t.Fatal(err)
		}
	}

	pending, err := invitations.Pending(ctx, teamID)
	if err != nil || len(pending) != 2 || pending[0].Email != "bob@example.com" || pending[1].TeamName != "ana@example.com team" {
		t.Fatalf("Pending = %+v, %v; want bob then zoe with the team name", pending, err)
	}
	if err := invitations.Revoke(ctx, teamID, pending[0].ID); err != nil {
		t.Fatalf("Revoke = %v", err)
	}
	if err := invitations.Revoke(ctx, teamID, pending[0].ID); !errors.Is(err, team.ErrInvitationNotFound) {
		t.Errorf("second Revoke = %v, want ErrInvitationNotFound", err)
	}
	empty, err := invitations.Pending(ctx, unknownUUID)
	if empty == nil || len(empty) != 0 || err != nil {
		t.Errorf("Pending(unknown) = %#v, %v; want an empty non-nil slice", empty, err)
	}
}

func TestInvitation_AcceptJoinsAndConsumes(t *testing.T) {
	pool := newTestPool(t)
	invitations := NewInvitationRepository(pool)
	ctx := context.Background()
	teamID := teamOf(t, pool, createUser(t, pool, "ana@example.com"))
	bobID := createUser(t, pool, "bob@example.com")
	invite := insertInvitation(t, pool, teamID, "bob@example.com", team.Viewer)

	if err := invitations.Accept(ctx, invite, bobID); err != nil {
		t.Fatalf("Accept = %v", err)
	}
	if count := countRows(t, pool, `SELECT count(*) FROM memberships WHERE team_id = $1 AND user_id = $2 AND role = 'viewer'`, teamID, bobID); count != 1 {
		t.Errorf("viewer memberships = %d, want 1", count)
	}
	if err := invitations.Accept(ctx, invite, bobID); !errors.Is(err, team.ErrInvitationNotFound) {
		t.Errorf("second Accept = %v, want ErrInvitationNotFound", err)
	}
}

func TestInvitation_AcceptByMember_KeepsInvitation(t *testing.T) {
	pool := newTestPool(t)
	invitations := NewInvitationRepository(pool)
	anaID := createUser(t, pool, "ana@example.com")
	teamID := teamOf(t, pool, anaID)
	invite := insertInvitation(t, pool, teamID, "ana@example.com", team.Viewer)

	err := invitations.Accept(context.Background(), invite, anaID)

	if !errors.Is(err, team.ErrAlreadyMember) {
		t.Errorf("Accept = %v, want ErrAlreadyMember", err)
	}
	if count := countRows(t, pool, `SELECT count(*) FROM invitations WHERE id = $1`, invite.ID); count != 1 {
		t.Errorf("invitations left = %d, want 1 after the rollback", count)
	}
}

func TestTeamAndInvitation_ClosedPool_WrapErrors(t *testing.T) {
	pool := closedPool(t)
	teams := NewTeamRepository(pool)
	invitations := NewInvitationRepository(pool)
	ctx := context.Background()
	calls := map[string]func() error{
		"count administered teams: ": func() error { _, err := teams.CountAdministered(ctx, unknownUUID); return err },
		"create team: ":              func() error { _, err := teams.Create(ctx, "a", unknownUUID); return err },
		"rename team: ":              func() error { return teams.Rename(ctx, unknownUUID, "a") },
		"find membership: ":          func() error { _, err := teams.Membership(ctx, unknownUUID, unknownUUID); return err },
		"list memberships: ":         func() error { _, err := teams.Members(ctx, unknownUUID); return err },
		"update role: ":              func() error { return teams.UpdateRole(ctx, unknownUUID, unknownUUID, team.Admin) },
		"remove member: ":            func() error { return teams.DeleteMember(ctx, unknownUUID, unknownUUID) },
		"replace invitation: ":       func() error { _, err := invitations.Replace(ctx, team.Invitation{}); return err },
		"list invitations: ":         func() error { _, err := invitations.Pending(ctx, unknownUUID); return err },
		"revoke invitation: ":        func() error { return invitations.Revoke(ctx, unknownUUID, unknownUUID) },
		"find invitation: ":          func() error { _, err := invitations.FindPending(ctx, token.Hash{}); return err },
		"accept invitation: ":        func() error { return invitations.Accept(ctx, team.Invitation{ID: unknownUUID}, unknownUUID) },
	}
	for prefix, call := range calls {
		err := call()

		if err == nil || !strings.HasPrefix(err.Error(), prefix) || isTeamSentinel(err) {
			t.Errorf("%s error = %v, want it wrapped with the operation name", prefix, err)
		}
	}
}

func isTeamSentinel(err error) bool {
	sentinels := []error{team.ErrTeamNotFound, team.ErrMemberNotFound, team.ErrInvitationNotFound, team.ErrAlreadyMember}
	for _, sentinel := range sentinels {
		if errors.Is(err, sentinel) {
			return true
		}
	}
	return false
}
