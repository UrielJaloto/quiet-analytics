package team

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
)

var (
	ana  = team.Membership{TeamID: "t1", TeamName: "Acme", UserID: "u1", Email: "ana@example.com", Role: team.Admin}
	bia  = team.Membership{TeamID: "t1", TeamName: "Acme", UserID: "u2", Email: "bia@example.com", Role: team.Viewer}
	caio = team.Membership{TeamID: "t1", TeamName: "Acme", UserID: "u3", Email: "caio@example.com", Role: team.Admin}
)

type fixture struct {
	teams   *teamsStub
	members *membersFake
	service *TeamService
}

func newFixture() fixture {
	setup := fixture{
		teams:   &teamsStub{team: team.Team{ID: "t9"}},
		members: &membersFake{members: []team.Membership{ana, bia, caio}},
	}
	setup.service = NewTeamService(setup.teams, setup.members)
	return setup
}

func (f fixture) withoutCaio() fixture {
	f.members.members = []team.Membership{ana, bia}
	return f
}

func TestCreate_Valid_ReturnsAdminView(t *testing.T) {
	fixture := newFixture()
	fixture.teams.count = 2

	got, err := fixture.service.Create(context.Background(), NewTeam{ActorID: "u1", Name: "  Growth  "})

	want := TeamView{ID: "t9", Name: "Growth", Role: "admin"}
	if err != nil || got != want {
		t.Fatalf("Create = %+v, %v; want %+v", got, err, want)
	}
	wantCreated := []createdTeam{{name: "Growth", adminID: "u1"}}
	if !slices.Equal(fixture.teams.created, wantCreated) || !slices.Equal(fixture.teams.counted, []string{"u1"}) {
		t.Errorf("created %+v, counted %v; want %+v, [u1]", fixture.teams.created, fixture.teams.counted, wantCreated)
	}
}

func TestCreate_TenthTeam_Allowed_EleventhRejected(t *testing.T) {
	cases := []struct {
		count       int64
		wantErr     error
		wantCreated int
	}{
		{count: 9, wantCreated: 1},
		{count: 10, wantErr: team.ErrTeamLimit},
	}
	for _, testCase := range cases {
		fixture := newFixture()
		fixture.teams.count = testCase.count

		_, err := fixture.service.Create(context.Background(), NewTeam{ActorID: "u1", Name: "Growth"})

		if !errors.Is(err, testCase.wantErr) || len(fixture.teams.created) != testCase.wantCreated {
			t.Errorf("count %d: Create = %v, created %d; want %v, %d", testCase.count, err, len(fixture.teams.created), testCase.wantErr, testCase.wantCreated)
		}
	}
}

func TestCreate_InvalidName_ReturnsErrInvalidTeamName(t *testing.T) {
	fixture := newFixture()

	_, err := fixture.service.Create(context.Background(), NewTeam{ActorID: "u1", Name: strings.Repeat("a", 61)})

	if !errors.Is(err, team.ErrInvalidTeamName) || len(fixture.teams.counted) != 0 {
		t.Errorf("Create = %v, counted %d; want ErrInvalidTeamName, 0", err, len(fixture.teams.counted))
	}
}

func TestList_MapsMemberships(t *testing.T) {
	fixture := newFixture()
	fixture.members.memberships = []team.Membership{ana, {TeamID: "t2", TeamName: "Beta", UserID: "u1", Role: team.Viewer}}

	got, err := fixture.service.List(context.Background(), "u1")

	want := []TeamView{{ID: "t1", Name: "Acme", Role: "admin"}, {ID: "t2", Name: "Beta", Role: "viewer"}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("List = %+v, %v; want %+v", got, err, want)
	}
}

func TestList_None_ReturnsEmpty(t *testing.T) {
	fixture := newFixture()

	got, err := fixture.service.List(context.Background(), "u1")

	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("List = %#v, %v; want empty non-nil slice", got, err)
	}
}

func TestMembers_Outsider_ReturnsTeamNotFound(t *testing.T) {
	fixture := newFixture()

	got, err := fixture.service.Members(context.Background(), "u9", "t1")

	if !errors.Is(err, team.ErrTeamNotFound) || got != nil {
		t.Errorf("Members = %+v, %v; want nil, ErrTeamNotFound", got, err)
	}
}

func TestMembers_Member_ReturnsAll(t *testing.T) {
	fixture := newFixture()

	got, err := fixture.service.Members(context.Background(), "u2", "t1")

	want := []MemberView{
		{UserID: "u1", Email: "ana@example.com", Role: "admin"},
		{UserID: "u2", Email: "bia@example.com", Role: "viewer"},
		{UserID: "u3", Email: "caio@example.com", Role: "admin"},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Members = %+v, %v; want %+v", got, err, want)
	}
}

func TestRename_ByViewer_ReturnsAdminRequired(t *testing.T) {
	fixture := newFixture()

	err := fixture.service.Rename(context.Background(), TeamRename{ActorID: "u2", TeamID: "t1", Name: "Acme Inc"})

	if !errors.Is(err, team.ErrAdminRequired) || len(fixture.teams.renamed) != 0 {
		t.Errorf("Rename = %v, renamed %v; want ErrAdminRequired, none", err, fixture.teams.renamed)
	}
}

func TestRename_ByAdmin_Renames(t *testing.T) {
	fixture := newFixture()

	err := fixture.service.Rename(context.Background(), TeamRename{ActorID: "u1", TeamID: "t1", Name: "Acme Inc"})

	if err != nil || !slices.Equal(fixture.teams.renamed, []team.TeamName{"Acme Inc"}) {
		t.Errorf("Rename = %v, renamed %v; want nil, [Acme Inc]", err, fixture.teams.renamed)
	}
}

func TestRename_Outsider_ReturnsTeamNotFound(t *testing.T) {
	fixture := newFixture()

	err := fixture.service.Rename(context.Background(), TeamRename{ActorID: "u9", TeamID: "t1", Name: "Acme Inc"})

	if !errors.Is(err, team.ErrTeamNotFound) || len(fixture.teams.renamed) != 0 {
		t.Errorf("Rename = %v, renamed %v; want ErrTeamNotFound, none", err, fixture.teams.renamed)
	}
}

func TestRename_InvalidName_ReturnsErrInvalidTeamName(t *testing.T) {
	fixture := newFixture()

	err := fixture.service.Rename(context.Background(), TeamRename{ActorID: "u1", TeamID: "t1", Name: " "})

	if !errors.Is(err, team.ErrInvalidTeamName) || fixture.members.listed != 0 {
		t.Errorf("Rename = %v, members read %d; want ErrInvalidTeamName, 0", err, fixture.members.listed)
	}
}

func TestChangeRole_DemoteOneOfTwoAdmins_Updates(t *testing.T) {
	fixture := newFixture()

	err := fixture.service.ChangeRole(context.Background(), RoleChange{ActorID: "u1", TeamID: "t1", UserID: "u3", Role: "viewer"})

	want := []roleUpdate{{teamID: "t1", userID: "u3", role: team.Viewer}}
	if err != nil || !slices.Equal(fixture.members.updates, want) {
		t.Errorf("ChangeRole = %v, updates %+v; want nil, %+v", err, fixture.members.updates, want)
	}
}

func TestChangeRole_DemoteLastAdmin_ReturnsNeedsAdmin(t *testing.T) {
	fixture := newFixture().withoutCaio()

	err := fixture.service.ChangeRole(context.Background(), RoleChange{ActorID: "u1", TeamID: "t1", UserID: "u1", Role: "viewer"})

	if !errors.Is(err, team.ErrTeamNeedsAdmin) || len(fixture.members.updates) != 0 {
		t.Errorf("ChangeRole = %v, updates %+v; want ErrTeamNeedsAdmin, none", err, fixture.members.updates)
	}
}

func TestChangeRole_InvalidRole_ReturnsErrInvalidRole(t *testing.T) {
	fixture := newFixture()

	err := fixture.service.ChangeRole(context.Background(), RoleChange{ActorID: "u1", TeamID: "t1", UserID: "u2", Role: "owner"})

	if !errors.Is(err, team.ErrInvalidRole) || fixture.members.listed != 0 {
		t.Errorf("ChangeRole = %v, members read %d; want ErrInvalidRole, 0", err, fixture.members.listed)
	}
}

func TestChangeRole_UnknownTarget_ReturnsMemberNotFound(t *testing.T) {
	fixture := newFixture()

	err := fixture.service.ChangeRole(context.Background(), RoleChange{ActorID: "u1", TeamID: "t1", UserID: "u9", Role: "viewer"})

	if !errors.Is(err, team.ErrMemberNotFound) || len(fixture.members.updates) != 0 {
		t.Errorf("ChangeRole = %v, updates %+v; want ErrMemberNotFound, none", err, fixture.members.updates)
	}
}

func TestChangeRole_ByViewer_ReturnsAdminRequired(t *testing.T) {
	fixture := newFixture()

	err := fixture.service.ChangeRole(context.Background(), RoleChange{ActorID: "u2", TeamID: "t1", UserID: "u3", Role: "viewer"})

	if !errors.Is(err, team.ErrAdminRequired) || len(fixture.members.updates) != 0 {
		t.Errorf("ChangeRole = %v, updates %+v; want ErrAdminRequired, none", err, fixture.members.updates)
	}
}

func TestRemoveMember_AdminRemovesViewer(t *testing.T) {
	fixture := newFixture()

	err := fixture.service.RemoveMember(context.Background(), MemberRemoval{ActorID: "u1", TeamID: "t1", UserID: "u2"})

	if err != nil || !slices.Equal(fixture.members.removed, []string{"u2"}) {
		t.Errorf("RemoveMember = %v, removed %v; want nil, [u2]", err, fixture.members.removed)
	}
}

func TestRemoveMember_ViewerLeaves(t *testing.T) {
	fixture := newFixture()

	err := fixture.service.RemoveMember(context.Background(), MemberRemoval{ActorID: "u2", TeamID: "t1", UserID: "u2"})

	if err != nil || !slices.Equal(fixture.members.removed, []string{"u2"}) {
		t.Errorf("RemoveMember = %v, removed %v; want nil, [u2]", err, fixture.members.removed)
	}
}

func TestRemoveMember_ViewerRemovesOther_ReturnsAdminRequired(t *testing.T) {
	fixture := newFixture()

	err := fixture.service.RemoveMember(context.Background(), MemberRemoval{ActorID: "u2", TeamID: "t1", UserID: "u3"})

	if !errors.Is(err, team.ErrAdminRequired) || len(fixture.members.removed) != 0 {
		t.Errorf("RemoveMember = %v, removed %v; want ErrAdminRequired, none", err, fixture.members.removed)
	}
}

func TestRemoveMember_LastAdminLeaves_ReturnsNeedsAdmin(t *testing.T) {
	fixture := newFixture().withoutCaio()

	err := fixture.service.RemoveMember(context.Background(), MemberRemoval{ActorID: "u1", TeamID: "t1", UserID: "u1"})

	if !errors.Is(err, team.ErrTeamNeedsAdmin) || len(fixture.members.removed) != 0 {
		t.Errorf("RemoveMember = %v, removed %v; want ErrTeamNeedsAdmin, none", err, fixture.members.removed)
	}
}

func TestRemoveMember_Outsider_ReturnsTeamNotFound(t *testing.T) {
	fixture := newFixture()

	err := fixture.service.RemoveMember(context.Background(), MemberRemoval{ActorID: "u9", TeamID: "t1", UserID: "u2"})

	if !errors.Is(err, team.ErrTeamNotFound) || len(fixture.members.removed) != 0 {
		t.Errorf("RemoveMember = %v, removed %v; want ErrTeamNotFound, none", err, fixture.members.removed)
	}
}

func TestRemoveMember_UnknownTarget_ReturnsMemberNotFound(t *testing.T) {
	fixture := newFixture()

	err := fixture.service.RemoveMember(context.Background(), MemberRemoval{ActorID: "u1", TeamID: "t1", UserID: "u9"})

	if !errors.Is(err, team.ErrMemberNotFound) || len(fixture.members.removed) != 0 {
		t.Errorf("RemoveMember = %v, removed %v; want ErrMemberNotFound, none", err, fixture.members.removed)
	}
}

func TestTeamService_RepositoryErrors_AreWrapped(t *testing.T) {
	cases := []struct {
		name        string
		breakStep   func(setup fixture, cause error)
		call        func(service *TeamService) error
		wantMessage string
	}{
		{name: "count", breakStep: func(setup fixture, cause error) { setup.teams.countErr = cause }, call: createGrowth, wantMessage: "count teams: x"},
		{name: "create", breakStep: func(setup fixture, cause error) { setup.teams.createErr = cause }, call: createGrowth, wantMessage: "create team: x"},
		{name: "list teams", breakStep: func(setup fixture, cause error) { setup.members.listErr = cause }, call: func(service *TeamService) error {
			_, err := service.List(context.Background(), "u1")
			return err
		}, wantMessage: "list teams: x"},
		{name: "members", breakStep: func(setup fixture, cause error) { setup.members.listErr = cause }, call: func(service *TeamService) error {
			_, err := service.Members(context.Background(), "u1", "t1")
			return err
		}, wantMessage: "list members: x"},
		{name: "rename members", breakStep: func(setup fixture, cause error) { setup.members.listErr = cause }, call: renameAcme, wantMessage: "list members: x"},
		{name: "rename", breakStep: func(setup fixture, cause error) { setup.teams.renameErr = cause }, call: renameAcme, wantMessage: "rename team: x"},
		{name: "change role members", breakStep: func(setup fixture, cause error) { setup.members.listErr = cause }, call: demoteCaio, wantMessage: "list members: x"},
		{name: "update role", breakStep: func(setup fixture, cause error) { setup.members.updateErr = cause }, call: demoteCaio, wantMessage: "update role: x"},
		{name: "remove members", breakStep: func(setup fixture, cause error) { setup.members.listErr = cause }, call: removeBia, wantMessage: "list members: x"},
		{name: "remove", breakStep: func(setup fixture, cause error) { setup.members.removeErr = cause }, call: removeBia, wantMessage: "remove member: x"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			setup := newFixture()
			cause := errors.New("x")
			testCase.breakStep(setup, cause)

			err := testCase.call(setup.service)

			if !errors.Is(err, cause) || err.Error() != testCase.wantMessage {
				t.Errorf("error = %v, want %q", err, testCase.wantMessage)
			}
		})
	}
}

func createGrowth(service *TeamService) error {
	_, err := service.Create(context.Background(), NewTeam{ActorID: "u1", Name: "Growth"})
	return err
}

func renameAcme(service *TeamService) error {
	return service.Rename(context.Background(), TeamRename{ActorID: "u1", TeamID: "t1", Name: "Acme Inc"})
}

func demoteCaio(service *TeamService) error {
	return service.ChangeRole(context.Background(), RoleChange{ActorID: "u1", TeamID: "t1", UserID: "u3", Role: "viewer"})
}

func removeBia(service *TeamService) error {
	return service.RemoveMember(context.Background(), MemberRemoval{ActorID: "u1", TeamID: "t1", UserID: "u2"})
}
