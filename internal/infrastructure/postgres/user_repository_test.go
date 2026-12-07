//go:build integration

package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
	accountservice "github.com/UrielJaloto/quiet-analytics/internal/services/account"
	"github.com/UrielJaloto/quiet-analytics/internal/services/auth"
	"github.com/UrielJaloto/quiet-analytics/internal/services/recovery"
	"github.com/UrielJaloto/quiet-analytics/internal/services/registration"
)

var (
	_ registration.UserRegistry     = (*UserRepository)(nil)
	_ auth.UserFinder               = (*UserRepository)(nil)
	_ accountservice.UserRepository = (*UserRepository)(nil)
	_ recovery.ResetStore           = (*UserRepository)(nil)
	_ auth.SessionRepository        = (*SessionRepository)(nil)
)

const unknownUUID = "0198f1a2-0000-7000-8000-000000000000"

func newUser(email string) registration.NewUser {
	return registration.NewUser{Email: account.Email(email), PasswordHash: "hash-" + email}
}

func createUser(t *testing.T, pool *pgxpool.Pool, email string) string {
	t.Helper()
	id, err := NewUserRepository(pool).CreateOwner(context.Background(), newUser(email), team.TeamName(email+" team"))
	if err != nil {
		t.Fatalf("CreateOwner(%s) = %v", email, err)
	}
	return id
}

func countRows(t *testing.T, pool *pgxpool.Pool, query string, arguments ...any) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(context.Background(), query, arguments...).Scan(&count); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return count
}

func createSessions(t *testing.T, pool *pgxpool.Pool, userID string, count int) {
	t.Helper()
	sessions := NewSessionRepository(pool)
	for index := range count {
		secret := token.NewToken([token.Size]byte{byte(index + 1), 9})
		session := account.Session{UserID: userID, TokenHash: secret.Hash(), CSRF: secret, ExpiresAt: time.Now().Add(time.Hour)}
		if err := sessions.Create(context.Background(), session); err != nil {
			t.Fatalf("Create session = %v", err)
		}
	}
}

func TestCreateOwner_CreatesUserTeamAdmin(t *testing.T) {
	pool := newTestPool(t)
	users := NewUserRepository(pool)

	id, err := users.CreateOwner(context.Background(), newUser("ana@example.com"), "ana's team")

	if err != nil {
		t.Fatalf("CreateOwner = %v", err)
	}
	found, err := users.FindByEmail(context.Background(), "ana@example.com")
	if err != nil || found.ID != id || found.PasswordHash != "hash-ana@example.com" || found.CreatedAt.Location() != time.UTC {
		t.Errorf("FindByEmail = %+v, %v; want id %s with its hash in UTC", found, err, id)
	}
	memberships := countRows(t, pool, `SELECT count(*) FROM memberships m JOIN teams t ON t.id = m.team_id WHERE m.user_id = $1 AND m.role = 'admin' AND t.name = $2`, id, "ana's team")
	if memberships != 1 {
		t.Errorf("admin memberships in ana's team = %d, want 1", memberships)
	}
}

func TestCreateOwner_EmailTaken(t *testing.T) {
	pool := newTestPool(t)
	createUser(t, pool, "ana@example.com")

	_, err := NewUserRepository(pool).CreateOwner(context.Background(), newUser("ana@example.com"), "second")

	if err != account.ErrEmailTaken || countRows(t, pool, `SELECT count(*) FROM teams`) != 1 {
		t.Errorf("CreateOwner = %v, teams %d; want ErrEmailTaken and one team", err, countRows(t, pool, `SELECT count(*) FROM teams`))
	}
}

func insertInvitation(t *testing.T, pool *pgxpool.Pool, teamID, email string, role team.Role) team.Invitation {
	t.Helper()
	secret := token.NewToken([token.Size]byte{42})
	invitation := team.Invitation{TeamID: teamID, Email: account.Email(email), Role: role, TokenHash: secret.Hash(), ExpiresAt: time.Now().Add(time.Hour)}
	query := `INSERT INTO invitations (team_id, email, role, token_hash, expires_at) VALUES ($1, $2, $3, $4, $5) RETURNING id`
	hash := invitation.TokenHash
	err := pool.QueryRow(context.Background(), query, teamID, email, string(role), hash[:], invitation.ExpiresAt).Scan(&invitation.ID)
	if err != nil {
		t.Fatalf("insert invitation = %v", err)
	}
	return invitation
}

func teamOf(t *testing.T, pool *pgxpool.Pool, userID string) string {
	t.Helper()
	var teamID string
	if err := pool.QueryRow(context.Background(), `SELECT team_id FROM memberships WHERE user_id = $1`, userID).Scan(&teamID); err != nil {
		t.Fatal(err)
	}
	return teamID
}

func TestCreateInvited_JoinsAndConsumesInvitation(t *testing.T) {
	pool := newTestPool(t)
	teamID := teamOf(t, pool, createUser(t, pool, "ana@example.com"))
	invitation := insertInvitation(t, pool, teamID, "bia@example.com", team.Viewer)

	id, err := NewUserRepository(pool).CreateInvited(context.Background(), newUser("bia@example.com"), invitation)

	if err != nil {
		t.Fatalf("CreateInvited = %v", err)
	}
	if got := countRows(t, pool, `SELECT count(*) FROM memberships WHERE user_id = $1 AND team_id = $2 AND role = 'viewer'`, id, teamID); got != 1 {
		t.Errorf("viewer memberships = %d, want 1", got)
	}
	if got := countRows(t, pool, `SELECT count(*) FROM invitations`); got != 0 {
		t.Errorf("invitations = %d, want 0", got)
	}
}

func TestCreateInvited_InvitationGone_RollsBack(t *testing.T) {
	pool := newTestPool(t)
	teamID := teamOf(t, pool, createUser(t, pool, "ana@example.com"))
	invitation := insertInvitation(t, pool, teamID, "bia@example.com", team.Viewer)
	if _, err := pool.Exec(context.Background(), `DELETE FROM invitations`); err != nil {
		t.Fatal(err)
	}

	_, err := NewUserRepository(pool).CreateInvited(context.Background(), newUser("bia@example.com"), invitation)

	if err != team.ErrInvitationNotFound || countRows(t, pool, `SELECT count(*) FROM users`) != 1 {
		t.Errorf("CreateInvited = %v; want ErrInvitationNotFound and no new user", err)
	}
}

func TestCreateInvited_EmailTaken(t *testing.T) {
	pool := newTestPool(t)
	teamID := teamOf(t, pool, createUser(t, pool, "ana@example.com"))
	invitation := insertInvitation(t, pool, teamID, "ana@example.com", team.Viewer)

	_, err := NewUserRepository(pool).CreateInvited(context.Background(), newUser("ana@example.com"), invitation)

	if err != account.ErrEmailTaken || countRows(t, pool, `SELECT count(*) FROM invitations`) != 1 {
		t.Errorf("CreateInvited = %v; want ErrEmailTaken and the invitation kept", err)
	}
}

func TestCountUsers(t *testing.T) {
	pool := newTestPool(t)
	users := NewUserRepository(pool)
	empty, emptyErr := users.CountUsers(context.Background())
	createUser(t, pool, "ana@example.com")
	createUser(t, pool, "bia@example.com")

	two, err := users.CountUsers(context.Background())

	if empty != 0 || emptyErr != nil || two != 2 || err != nil {
		t.Errorf("CountUsers = %d (%v) then %d (%v); want 0 then 2", empty, emptyErr, two, err)
	}
}

func TestFindByEmail_Missing(t *testing.T) {
	_, err := NewUserRepository(newTestPool(t)).FindByEmail(context.Background(), "nobody@example.com")

	if err != account.ErrUserNotFound {
		t.Errorf("FindByEmail = %v, want ErrUserNotFound", err)
	}
}

func TestFindByID_Missing(t *testing.T) {
	_, err := NewUserRepository(newTestPool(t)).FindByID(context.Background(), unknownUUID)

	if err != account.ErrUserNotFound {
		t.Errorf("FindByID = %v, want ErrUserNotFound", err)
	}
}

func TestFindByID_Found(t *testing.T) {
	pool := newTestPool(t)
	id := createUser(t, pool, "ana@example.com")

	found, err := NewUserRepository(pool).FindByID(context.Background(), id)

	if err != nil || found.ID != id || found.Email != "ana@example.com" {
		t.Errorf("FindByID = %+v, %v; want ana", found, err)
	}
}

func TestUpdatePassword_RevokesSessions(t *testing.T) {
	pool := newTestPool(t)
	id := createUser(t, pool, "ana@example.com")
	createSessions(t, pool, id, 2)

	err := NewUserRepository(pool).UpdatePassword(context.Background(), id, "new-hash")

	found, findErr := NewUserRepository(pool).FindByID(context.Background(), id)
	if err != nil || findErr != nil || found.PasswordHash != "new-hash" {
		t.Errorf("UpdatePassword = %v, stored %q (%v); want new-hash", err, found.PasswordHash, findErr)
	}
	if got := countRows(t, pool, `SELECT count(*) FROM user_sessions`); got != 0 {
		t.Errorf("sessions = %d, want 0", got)
	}
}

func TestUpdatePassword_UnknownUser(t *testing.T) {
	err := NewUserRepository(newTestPool(t)).UpdatePassword(context.Background(), unknownUUID, "new-hash")

	if err != account.ErrUserNotFound {
		t.Errorf("UpdatePassword = %v, want ErrUserNotFound", err)
	}
}

func saveReset(t *testing.T, pool *pgxpool.Pool, userID string, expiresAt time.Time) token.Hash {
	t.Helper()
	hash := token.NewToken([token.Size]byte{7}).Hash()
	if err := NewUserRepository(pool).SaveResetToken(context.Background(), account.ResetToken{UserID: userID, Hash: hash, ExpiresAt: expiresAt}); err != nil {
		t.Fatalf("SaveResetToken = %v", err)
	}
	return hash
}

func TestRedeemReset_ValidOnce(t *testing.T) {
	pool := newTestPool(t)
	users := NewUserRepository(pool)
	id := createUser(t, pool, "ana@example.com")
	createSessions(t, pool, id, 2)
	now := time.Now()
	hash := saveReset(t, pool, id, now.Add(time.Hour))

	first := users.RedeemReset(context.Background(), hash, now, "reset-hash")
	second := users.RedeemReset(context.Background(), hash, now, "other-hash")

	found, _ := users.FindByID(context.Background(), id)
	if first != nil || second != account.ErrResetTokenNotFound || found.PasswordHash != "reset-hash" {
		t.Errorf("RedeemReset = %v then %v, stored %q; want nil, ErrResetTokenNotFound, reset-hash", first, second, found.PasswordHash)
	}
	if got := countRows(t, pool, `SELECT count(*) FROM user_sessions`); got != 0 {
		t.Errorf("sessions = %d, want 0", got)
	}
}

func TestRedeemReset_Expired(t *testing.T) {
	pool := newTestPool(t)
	id := createUser(t, pool, "ana@example.com")
	now := time.Now()
	hash := saveReset(t, pool, id, now.Add(-time.Second))

	err := NewUserRepository(pool).RedeemReset(context.Background(), hash, now, "reset-hash")

	if err != account.ErrResetTokenNotFound {
		t.Errorf("RedeemReset = %v, want ErrResetTokenNotFound", err)
	}
}

func TestSession_CreateFindDelete(t *testing.T) {
	pool := newTestPool(t)
	sessions := NewSessionRepository(pool)
	id := createUser(t, pool, "ana@example.com")
	secret := token.NewToken([token.Size]byte{3})
	csrf := token.NewToken([token.Size]byte{4})
	expiresAt := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	created := account.Session{UserID: id, TokenHash: secret.Hash(), CSRF: csrf, ExpiresAt: expiresAt}
	if err := sessions.Create(context.Background(), created); err != nil {
		t.Fatalf("Create = %v", err)
	}

	found, err := sessions.FindByHash(context.Background(), secret.Hash())

	want := account.Session{UserID: id, Email: "ana@example.com", TokenHash: secret.Hash(), CSRF: csrf, ExpiresAt: expiresAt}
	if err != nil || found != want {
		t.Fatalf("FindByHash = %+v, %v; want %+v", found, err, want)
	}
	deleteErr := sessions.Delete(context.Background(), secret.Hash())
	_, missingErr := sessions.FindByHash(context.Background(), secret.Hash())
	secondDeleteErr := sessions.Delete(context.Background(), secret.Hash())
	if deleteErr != nil || missingErr != account.ErrSessionNotFound || secondDeleteErr != nil {
		t.Errorf("Delete = %v, then FindByHash = %v, then Delete = %v; want nil, ErrSessionNotFound, nil", deleteErr, missingErr, secondDeleteErr)
	}
}

func TestRepositories_ClosedPool_WrapErrors(t *testing.T) {
	pool := closedPool(t)
	users := NewUserRepository(pool)
	sessions := NewSessionRepository(pool)
	ctx := context.Background()
	hash := token.NewToken([token.Size]byte{1}).Hash()
	calls := map[string]func() error{
		"count users: ":           func() error { _, err := users.CountUsers(ctx); return err },
		"create user with team: ": func() error { _, err := users.CreateOwner(ctx, newUser("a@example.com"), "a"); return err },
		"create invited user: ": func() error {
			_, err := users.CreateInvited(ctx, newUser("a@example.com"), team.Invitation{ID: unknownUUID})
			return err
		},
		"find user: ":          func() error { _, err := users.FindByEmail(ctx, "a@example.com"); return err },
		"update password: ":    func() error { return users.UpdatePassword(ctx, unknownUUID, "x") },
		"save reset token: ":   func() error { return users.SaveResetToken(ctx, account.ResetToken{UserID: unknownUUID, Hash: hash}) },
		"redeem reset token: ": func() error { return users.RedeemReset(ctx, hash, time.Now(), "x") },
		"create session: ":     func() error { return sessions.Create(ctx, account.Session{UserID: unknownUUID, TokenHash: hash}) },
		"find session: ":       func() error { _, err := sessions.FindByHash(ctx, hash); return err },
		"delete session: ":     func() error { return sessions.Delete(ctx, hash) },
	}
	for prefix, call := range calls {
		err := call()

		if err == nil || !strings.HasPrefix(err.Error(), prefix) || isDomainSentinel(err) {
			t.Errorf("%s error = %v, want it wrapped with the operation name", prefix, err)
		}
	}
}

func isDomainSentinel(err error) bool {
	sentinels := []error{account.ErrUserNotFound, account.ErrEmailTaken, account.ErrSessionNotFound, account.ErrResetTokenNotFound, team.ErrInvitationNotFound}
	for _, sentinel := range sentinels {
		if errors.Is(err, sentinel) {
			return true
		}
	}
	return false
}
