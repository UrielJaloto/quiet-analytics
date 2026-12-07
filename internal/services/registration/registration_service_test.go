package registration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
)

const stubHash = "$argon2id$stub"

var (
	registeredAt    = time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC)
	invitationToken = token.NewToken([token.Size]byte{7})
	invitation      = team.Invitation{
		ID:        "i1",
		TeamID:    "t1",
		TeamName:  "Acme",
		Email:     "bia@example.com",
		Role:      team.Viewer,
		TokenHash: invitationToken.Hash(),
		ExpiresAt: time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC),
	}
)

type fixture struct {
	registry *registryStub
	finder   *finderStub
	hasher   *hasherStub
	clock    clockStub
}

func newFixture(count int64) *fixture {
	return &fixture{
		registry: &registryStub{count: count, id: "u1"},
		finder:   &finderStub{inv: invitation},
		hasher:   &hasherStub{encoded: stubHash},
		clock:    clockStub{now: registeredAt},
	}
}

func (f *fixture) register(policy account.Registration, in SignUp) (Account, error) {
	service := NewRegistrationService(f.registry, f.finder, f.hasher, f.clock, policy)
	return service.Register(context.Background(), in)
}

func openSignUp() SignUp {
	return SignUp{Email: " Ana@Example.com ", Password: "correct horse"}
}

func invitedSignUp() SignUp {
	return SignUp{Email: "bia@example.com", Password: "correct horse", InvitationToken: invitationToken.String()}
}

func TestRegister_Open_CreatesUserWithPersonalTeam(t *testing.T) {
	fixture := newFixture(3)

	got, err := fixture.register(account.OpenRegistration, openSignUp())

	if err != nil || got != (Account{UserID: "u1", Email: "ana@example.com"}) {
		t.Fatalf("Register = %+v, %v; want {u1 ana@example.com}, nil", got, err)
	}
	want := createdWithTeam{user: NewUser{Email: "ana@example.com", PasswordHash: stubHash}, name: "ana's team"}
	if len(fixture.registry.withTeam) != 1 || fixture.registry.withTeam[0] != want || len(fixture.registry.invited) != 0 {
		t.Errorf("creates = %+v / %+v, want one %+v", fixture.registry.withTeam, fixture.registry.invited, want)
	}
}

func TestRegister_InviteOnly_FirstUser_Allowed(t *testing.T) {
	fixture := newFixture(0)

	_, err := fixture.register(account.InviteOnlyRegistration, openSignUp())

	if err != nil || len(fixture.registry.withTeam) != 1 {
		t.Errorf("Register = %v with %d creates; want nil and 1", err, len(fixture.registry.withTeam))
	}
}

func TestRegister_InviteOnly_WithoutInvitation_ReturnsClosed(t *testing.T) {
	fixture := newFixture(1)

	got, err := fixture.register(account.InviteOnlyRegistration, openSignUp())

	if !errors.Is(err, account.ErrRegistrationClosed) || got != (Account{}) {
		t.Errorf("Register = %+v, %v; want ErrRegistrationClosed", got, err)
	}
	if fixture.hasher.calls != 0 || fixture.registry.creates() != 0 {
		t.Errorf("hasher calls %d, creates %d; want 0, 0", fixture.hasher.calls, fixture.registry.creates())
	}
}

func TestRegister_InvalidInput_FailsFast(t *testing.T) {
	cases := []struct {
		name    string
		in      SignUp
		wantErr error
	}{
		{name: "invalid email", in: SignUp{Email: "ana", Password: "correct horse"}, wantErr: account.ErrInvalidEmail},
		{name: "short password", in: SignUp{Email: "ana@example.com", Password: "123456789"}, wantErr: account.ErrPasswordLength},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newFixture(3)

			_, err := fixture.register(account.OpenRegistration, testCase.in)

			if !errors.Is(err, testCase.wantErr) || fixture.registry.countCalls != 0 {
				t.Errorf("Register = %v after %d counts; want %v without counting", err, fixture.registry.countCalls, testCase.wantErr)
			}
		})
	}
}

func TestRegister_EmailTaken_ReturnsErrEmailTaken(t *testing.T) {
	fixture := newFixture(3)
	fixture.registry.createErr = account.ErrEmailTaken

	_, err := fixture.register(account.OpenRegistration, openSignUp())

	if !errors.Is(err, account.ErrEmailTaken) || err.Error() != "create user: email already registered" {
		t.Errorf("Register = %v, want create user: email already registered", err)
	}
}

func TestRegister_Open_DependencyFails_WrapsError(t *testing.T) {
	cases := []struct {
		name        string
		breakStep   func(f *fixture, cause error)
		wantMessage string
		wantCreates int
	}{
		{name: "count", breakStep: func(setup *fixture, cause error) { setup.registry.countErr = cause }, wantMessage: "count users: db down"},
		{name: "hash", breakStep: func(setup *fixture, cause error) { setup.hasher.err = cause }, wantMessage: "hash password: db down"},
		{name: "create", breakStep: func(setup *fixture, cause error) { setup.registry.createErr = cause }, wantMessage: "create user: db down", wantCreates: 1},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newFixture(3)
			cause := errors.New("db down")
			testCase.breakStep(fixture, cause)

			_, err := fixture.register(account.OpenRegistration, openSignUp())

			if !errors.Is(err, cause) || err.Error() != testCase.wantMessage || fixture.registry.creates() != testCase.wantCreates {
				t.Errorf("Register = %v after %d creates; want %q after %d", err, fixture.registry.creates(), testCase.wantMessage, testCase.wantCreates)
			}
		})
	}
}

func TestRegister_Invited_JoinsTeam(t *testing.T) {
	fixture := newFixture(9)

	got, err := fixture.register(account.InviteOnlyRegistration, invitedSignUp())

	if err != nil || got != (Account{UserID: "u1", Email: "bia@example.com"}) {
		t.Fatalf("Register = %+v, %v; want {u1 bia@example.com}, nil", got, err)
	}
	want := createdInvited{user: NewUser{Email: "bia@example.com", PasswordHash: stubHash}, invitation: invitation}
	if len(fixture.registry.invited) != 1 || fixture.registry.invited[0] != want || len(fixture.registry.withTeam) != 0 {
		t.Errorf("invited creates = %+v, want one %+v", fixture.registry.invited, want)
	}
	if len(fixture.finder.hashes) != 1 || fixture.finder.hashes[0] != invitation.TokenHash || fixture.registry.countCalls != 0 {
		t.Errorf("finder hashes %v, counts %d; want the token hash and no count", fixture.finder.hashes, fixture.registry.countCalls)
	}
}

func TestRegister_Invited_ReturnsNotFound(t *testing.T) {
	cases := []struct {
		name        string
		prepare     func(f *fixture, in *SignUp)
		wantLookups int
	}{
		{name: "other email", prepare: func(_ *fixture, in *SignUp) { in.Email = "ana@example.com" }, wantLookups: 1},
		{name: "expired", prepare: func(setup *fixture, _ *SignUp) { setup.clock.now = invitation.ExpiresAt }, wantLookups: 1},
		{name: "malformed token", prepare: func(_ *fixture, in *SignUp) { in.InvitationToken = "abc" }, wantLookups: 0},
		{name: "unknown", prepare: func(setup *fixture, _ *SignUp) { setup.finder.err = team.ErrInvitationNotFound }, wantLookups: 1},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newFixture(9)
			in := invitedSignUp()
			testCase.prepare(fixture, &in)

			got, err := fixture.register(account.InviteOnlyRegistration, in)

			if !errors.Is(err, team.ErrInvitationNotFound) || got != (Account{}) {
				t.Errorf("Register = %+v, %v; want ErrInvitationNotFound", got, err)
			}
			if fixture.registry.creates() != 0 || len(fixture.finder.hashes) != testCase.wantLookups {
				t.Errorf("creates %d, lookups %d; want 0, %d", fixture.registry.creates(), len(fixture.finder.hashes), testCase.wantLookups)
			}
		})
	}
}

func TestRegister_Invited_DependencyFails_WrapsError(t *testing.T) {
	cases := []struct {
		name        string
		breakStep   func(f *fixture, cause error)
		wantMessage string
	}{
		{name: "finder", breakStep: func(setup *fixture, cause error) { setup.finder.err = cause }, wantMessage: "find invitation: db down"},
		{name: "hash", breakStep: func(setup *fixture, cause error) { setup.hasher.err = cause }, wantMessage: "hash password: db down"},
		{name: "create", breakStep: func(setup *fixture, cause error) { setup.registry.createErr = cause }, wantMessage: "create user: db down"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newFixture(9)
			cause := errors.New("db down")
			testCase.breakStep(fixture, cause)

			_, err := fixture.register(account.InviteOnlyRegistration, invitedSignUp())

			if !errors.Is(err, cause) || err.Error() != testCase.wantMessage {
				t.Errorf("Register = %v, want %q", err, testCase.wantMessage)
			}
		})
	}
}
