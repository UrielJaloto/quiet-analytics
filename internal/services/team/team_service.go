package team

import (
	"context"
	"fmt"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
)

type TeamRepository interface {
	CountAdministered(ctx context.Context, userID string) (int64, error)
	Create(ctx context.Context, name team.TeamName, adminID string) (team.Team, error)
	Rename(ctx context.Context, teamID string, name team.TeamName) error
}

type MembershipRepository interface {
	Memberships(ctx context.Context, userID string) ([]team.Membership, error)
	Members(ctx context.Context, teamID string) ([]team.Membership, error)
	UpdateRole(ctx context.Context, teamID string, userID string, role team.Role) error
	DeleteMember(ctx context.Context, teamID string, userID string) error
}

type NewTeam struct {
	ActorID string
	Name    string
}

type TeamRename struct {
	ActorID string
	TeamID  string
	Name    string
}

type RoleChange struct {
	ActorID string
	TeamID  string
	UserID  string
	Role    string
}

type MemberRemoval struct {
	ActorID string
	TeamID  string
	UserID  string
}

type TeamView struct {
	ID   string
	Name string
	Role string
}

type MemberView struct {
	UserID string
	Email  string
	Role   string
}

type TeamService struct {
	teams   TeamRepository
	members MembershipRepository
}

func NewTeamService(teams TeamRepository, members MembershipRepository) *TeamService {
	return &TeamService{teams: teams, members: members}
}

func (s *TeamService) Create(ctx context.Context, in NewTeam) (TeamView, error) {
	name, err := team.ParseTeamName(in.Name)
	if err != nil {
		return TeamView{}, err
	}
	count, err := s.teams.CountAdministered(ctx, in.ActorID)
	if err != nil {
		return TeamView{}, fmt.Errorf("count teams: %w", err)
	}
	if count >= team.MaximumTeamsPerUser {
		return TeamView{}, team.ErrTeamLimit
	}
	created, err := s.teams.Create(ctx, name, in.ActorID)
	if err != nil {
		return TeamView{}, fmt.Errorf("create team: %w", err)
	}
	return TeamView{ID: created.ID, Name: string(created.Name), Role: string(team.Admin)}, nil
}

func (s *TeamService) List(ctx context.Context, actorID string) ([]TeamView, error) {
	memberships, err := s.members.Memberships(ctx, actorID)
	if err != nil {
		return nil, fmt.Errorf("list teams: %w", err)
	}
	views := make([]TeamView, 0, len(memberships))
	for _, membership := range memberships {
		views = append(views, TeamView{ID: membership.TeamID, Name: string(membership.TeamName), Role: string(membership.Role)})
	}
	return views, nil
}

func (s *TeamService) Members(ctx context.Context, actorID, teamID string) ([]MemberView, error) {
	members, err := s.listMembers(ctx, teamID)
	if err != nil {
		return nil, err
	}
	if _, isMember := findMembership(members, actorID); !isMember {
		return nil, team.ErrTeamNotFound
	}
	views := make([]MemberView, 0, len(members))
	for _, member := range members {
		views = append(views, MemberView{UserID: member.UserID, Email: string(member.Email), Role: string(member.Role)})
	}
	return views, nil
}

func (s *TeamService) Rename(ctx context.Context, in TeamRename) error {
	name, err := team.ParseTeamName(in.Name)
	if err != nil {
		return err
	}
	members, err := s.listMembers(ctx, in.TeamID)
	if err != nil {
		return err
	}
	if err := requireAdmin(members, in.ActorID); err != nil {
		return err
	}
	if err := s.teams.Rename(ctx, in.TeamID, name); err != nil {
		return fmt.Errorf("rename team: %w", err)
	}
	return nil
}

func (s *TeamService) ChangeRole(ctx context.Context, in RoleChange) error {
	role, err := team.ParseRole(in.Role)
	if err != nil {
		return err
	}
	members, err := s.listMembers(ctx, in.TeamID)
	if err != nil {
		return err
	}
	if err := requireAdmin(members, in.ActorID); err != nil {
		return err
	}
	if _, isMember := findMembership(members, in.UserID); !isMember {
		return team.ErrMemberNotFound
	}
	if err := team.EnsureAdminRemains(members, in.UserID, role); err != nil {
		return err
	}
	if err := s.members.UpdateRole(ctx, in.TeamID, in.UserID, role); err != nil {
		return fmt.Errorf("update role: %w", err)
	}
	return nil
}

func (s *TeamService) RemoveMember(ctx context.Context, in MemberRemoval) error {
	members, err := s.listMembers(ctx, in.TeamID)
	if err != nil {
		return err
	}
	actor, isMember := findMembership(members, in.ActorID)
	if !isMember {
		return team.ErrTeamNotFound
	}
	if !canRemove(actor, in.UserID) {
		return team.ErrAdminRequired
	}
	if _, isMember := findMembership(members, in.UserID); !isMember {
		return team.ErrMemberNotFound
	}
	if err := team.EnsureAdminRemains(members, in.UserID, ""); err != nil {
		return err
	}
	if err := s.members.DeleteMember(ctx, in.TeamID, in.UserID); err != nil {
		return fmt.Errorf("remove member: %w", err)
	}
	return nil
}

func (s *TeamService) listMembers(ctx context.Context, teamID string) ([]team.Membership, error) {
	members, err := s.members.Members(ctx, teamID)
	if err != nil {
		return nil, fmt.Errorf("list members: %w", err)
	}
	return members, nil
}

func requireAdmin(members []team.Membership, userID string) error {
	actor, isMember := findMembership(members, userID)
	if !isMember {
		return team.ErrTeamNotFound
	}
	if !actor.Role.Manages() {
		return team.ErrAdminRequired
	}
	return nil
}

func findMembership(members []team.Membership, userID string) (team.Membership, bool) {
	for _, member := range members {
		if member.UserID == userID {
			return member, true
		}
	}
	return team.Membership{}, false
}

func canRemove(actor team.Membership, targetID string) bool {
	return actor.Role.Manages() || actor.UserID == targetID
}
