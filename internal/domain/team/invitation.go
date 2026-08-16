package team

import (
	"errors"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
)

const InvitationDuration = 7 * 24 * time.Hour

var ErrInvitationNotFound = errors.New("invitation not found")

type Invitation struct {
	ID        string
	TeamID    string
	TeamName  TeamName
	Email     account.Email
	Role      Role
	TokenHash token.Hash
	ExpiresAt time.Time
}

type Invitee struct {
	Email account.Email
	Role  Role
}

func (m Membership) Invite(to Invitee, secret token.Token, now time.Time) (Invitation, error) {
	if !m.Role.Manages() {
		return Invitation{}, ErrAdminRequired
	}
	return Invitation{
		TeamID:    m.TeamID,
		TeamName:  m.TeamName,
		Email:     to.Email,
		Role:      to.Role,
		TokenHash: secret.Hash(),
		ExpiresAt: now.Add(InvitationDuration),
	}, nil
}

func (i Invitation) Active(now time.Time) bool {
	return now.Before(i.ExpiresAt)
}
