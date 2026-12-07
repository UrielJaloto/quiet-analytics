package team

import (
	"context"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
)

type createdTeam struct {
	name    team.TeamName
	adminID string
}

type teamsStub struct {
	count     int64
	team      team.Team
	countErr  error
	createErr error
	renameErr error
	counted   []string
	created   []createdTeam
	renamed   []team.TeamName
}

func (s *teamsStub) CountAdministered(_ context.Context, userID string) (int64, error) {
	s.counted = append(s.counted, userID)
	return s.count, s.countErr
}

func (s *teamsStub) Create(_ context.Context, name team.TeamName, adminID string) (team.Team, error) {
	s.created = append(s.created, createdTeam{name: name, adminID: adminID})
	if s.createErr != nil {
		return team.Team{}, s.createErr
	}
	return team.Team{ID: s.team.ID, Name: name}, nil
}

func (s *teamsStub) Rename(_ context.Context, _ string, name team.TeamName) error {
	s.renamed = append(s.renamed, name)
	return s.renameErr
}

type roleUpdate struct {
	teamID string
	userID string
	role   team.Role
}

type membersFake struct {
	members     []team.Membership
	memberships []team.Membership
	listErr     error
	updateErr   error
	removeErr   error
	listed      int
	updates     []roleUpdate
	removed     []string
}

func (f *membersFake) Memberships(_ context.Context, _ string) ([]team.Membership, error) {
	return f.memberships, f.listErr
}

func (f *membersFake) Members(_ context.Context, _ string) ([]team.Membership, error) {
	f.listed++
	return f.members, f.listErr
}

func (f *membersFake) UpdateRole(_ context.Context, teamID string, userID string, role team.Role) error {
	f.updates = append(f.updates, roleUpdate{teamID: teamID, userID: userID, role: role})
	return f.updateErr
}

func (f *membersFake) DeleteMember(_ context.Context, _ string, userID string) error {
	f.removed = append(f.removed, userID)
	return f.removeErr
}
