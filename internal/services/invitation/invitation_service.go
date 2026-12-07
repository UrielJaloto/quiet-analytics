package invitation

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
)

const invitePath = "/invite/"

type InvitationRepository interface {
	Replace(ctx context.Context, inv team.Invitation) (team.Invitation, error)
	Pending(ctx context.Context, teamID string) ([]team.Invitation, error)
	Revoke(ctx context.Context, teamID string, id string) error
	FindPending(ctx context.Context, hash token.Hash) (team.Invitation, error)
	Accept(ctx context.Context, inv team.Invitation, userID string) error
}

type MembershipReader interface {
	Members(ctx context.Context, teamID string) ([]team.Membership, error)
}

type InvitationMailer interface {
	CanSend() bool
	SendInvitation(ctx context.Context, inv team.Invitation, secret token.Token) error
}

type TokenGenerator interface {
	NewToken() token.Token
}

type Clock interface {
	Now() time.Time
}

type InviteRequest struct {
	ActorID string
	TeamID  string
	Email   string
	Role    string
}

type Revocation struct {
	ActorID      string
	TeamID       string
	InvitationID string
}

type Acceptance struct {
	UserID string
	Email  string
	Token  string
}

type InvitationView struct {
	ID        string
	TeamID    string
	TeamName  string
	Email     string
	Role      string
	ExpiresAt time.Time
}

type InviteResult struct {
	Invitation InvitationView
	Link       string
	IsMailed   bool
}

type InvitationService struct {
	invitations InvitationRepository
	members     MembershipReader
	tokens      TokenGenerator
	mailer      InvitationMailer
	clock       Clock
}

func NewInvitationService(invitations InvitationRepository, members MembershipReader, tokens TokenGenerator, mailer InvitationMailer, clock Clock) *InvitationService {
	return &InvitationService{invitations: invitations, members: members, tokens: tokens, mailer: mailer, clock: clock}
}

func (s *InvitationService) Invite(ctx context.Context, in InviteRequest) (InviteResult, error) {
	invitee, err := parseInvitee(in.Email, in.Role)
	if err != nil {
		return InviteResult{}, err
	}
	actor, err := s.memberToInvite(ctx, in.TeamID, in.ActorID, invitee.Email)
	if err != nil {
		return InviteResult{}, err
	}
	secret := s.tokens.NewToken()
	draft, err := actor.Invite(invitee, secret, s.clock.Now())
	if err != nil {
		return InviteResult{}, err
	}
	saved, err := s.invitations.Replace(ctx, draft)
	if err != nil {
		return InviteResult{}, fmt.Errorf("save invitation: %w", err)
	}
	isMailed, err := s.mailInvitation(ctx, saved, secret)
	if err != nil {
		return InviteResult{}, err
	}
	return InviteResult{Invitation: toView(saved), Link: invitePath + secret.String(), IsMailed: isMailed}, nil
}

func (s *InvitationService) Pending(ctx context.Context, actorID, teamID string) ([]InvitationView, error) {
	if err := s.requireAdmin(ctx, teamID, actorID); err != nil {
		return nil, err
	}
	pending, err := s.invitations.Pending(ctx, teamID)
	if err != nil {
		return nil, fmt.Errorf("list invitations: %w", err)
	}
	now := s.clock.Now()
	views := make([]InvitationView, 0, len(pending))
	for _, invitation := range pending {
		if !invitation.Active(now) {
			continue
		}
		views = append(views, toView(invitation))
	}
	return views, nil
}

func (s *InvitationService) Revoke(ctx context.Context, in Revocation) error {
	if err := s.requireAdmin(ctx, in.TeamID, in.ActorID); err != nil {
		return err
	}
	return wrapUnexpected(s.invitations.Revoke(ctx, in.TeamID, in.InvitationID), team.ErrInvitationNotFound, "revoke invitation")
}

func (s *InvitationService) Find(ctx context.Context, secret string) (InvitationView, error) {
	invitation, err := s.findActive(ctx, secret)
	if err != nil {
		return InvitationView{}, err
	}
	return toView(invitation), nil
}

func (s *InvitationService) Accept(ctx context.Context, in Acceptance) error {
	invitation, err := s.findActive(ctx, in.Token)
	if err != nil {
		return err
	}
	email, err := account.ParseEmail(in.Email)
	if err != nil || email != invitation.Email {
		return team.ErrInvitationNotFound
	}
	return wrapUnexpected(s.invitations.Accept(ctx, invitation, in.UserID), team.ErrAlreadyMember, "accept invitation")
}

func (s *InvitationService) memberToInvite(ctx context.Context, teamID, actorID string, email account.Email) (team.Membership, error) {
	members, err := s.listMembers(ctx, teamID)
	if err != nil {
		return team.Membership{}, err
	}
	actor, isMember := findMember(members, func(membership team.Membership) bool { return membership.UserID == actorID })
	if !isMember {
		return team.Membership{}, team.ErrTeamNotFound
	}
	if _, isInvited := findMember(members, func(membership team.Membership) bool { return membership.Email == email }); isInvited {
		return team.Membership{}, team.ErrAlreadyMember
	}
	return actor, nil
}

func (s *InvitationService) requireAdmin(ctx context.Context, teamID, actorID string) error {
	members, err := s.listMembers(ctx, teamID)
	if err != nil {
		return err
	}
	actor, isMember := findMember(members, func(membership team.Membership) bool { return membership.UserID == actorID })
	if !isMember {
		return team.ErrTeamNotFound
	}
	if !actor.Role.Manages() {
		return team.ErrAdminRequired
	}
	return nil
}

func (s *InvitationService) listMembers(ctx context.Context, teamID string) ([]team.Membership, error) {
	members, err := s.members.Members(ctx, teamID)
	if err != nil {
		return nil, fmt.Errorf("list members: %w", err)
	}
	return members, nil
}

func (s *InvitationService) mailInvitation(ctx context.Context, invitation team.Invitation, secret token.Token) (bool, error) {
	if !s.mailer.CanSend() {
		return false, nil
	}
	if err := s.mailer.SendInvitation(ctx, invitation, secret); err != nil {
		return false, fmt.Errorf("send invitation: %w", err)
	}
	return true, nil
}

func (s *InvitationService) findActive(ctx context.Context, secret string) (team.Invitation, error) {
	parsed, err := token.Parse(secret)
	if err != nil {
		return team.Invitation{}, team.ErrInvitationNotFound
	}
	invitation, err := s.invitations.FindPending(ctx, parsed.Hash())
	if err != nil {
		return team.Invitation{}, wrapUnexpected(err, team.ErrInvitationNotFound, "find invitation")
	}
	if !invitation.Active(s.clock.Now()) {
		return team.Invitation{}, team.ErrInvitationNotFound
	}
	return invitation, nil
}

func wrapUnexpected(err, expected error, action string) error {
	if err == nil || errors.Is(err, expected) {
		return err
	}
	return fmt.Errorf("%s: %w", action, err)
}

func parseInvitee(email, role string) (team.Invitee, error) {
	address, err := account.ParseEmail(email)
	if err != nil {
		return team.Invitee{}, err
	}
	parsedRole, err := team.ParseRole(role)
	if err != nil {
		return team.Invitee{}, err
	}
	return team.Invitee{Email: address, Role: parsedRole}, nil
}

func findMember(members []team.Membership, matches func(team.Membership) bool) (team.Membership, bool) {
	for _, member := range members {
		if matches(member) {
			return member, true
		}
	}
	return team.Membership{}, false
}

func toView(invitation team.Invitation) InvitationView {
	return InvitationView{
		ID:        invitation.ID,
		TeamID:    invitation.TeamID,
		TeamName:  string(invitation.TeamName),
		Email:     string(invitation.Email),
		Role:      string(invitation.Role),
		ExpiresAt: invitation.ExpiresAt,
	}
}
