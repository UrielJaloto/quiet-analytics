package team

import (
	"errors"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
)

const (
	Admin  Role = "admin"
	Viewer Role = "viewer"
)

var (
	ErrInvalidRole    = errors.New("invalid role")
	ErrMemberNotFound = errors.New("member not found")
	ErrTeamNeedsAdmin = errors.New("team needs an admin")
	ErrAlreadyMember  = errors.New("already a member")
	ErrAdminRequired  = errors.New("admin role required")
)

type Role string

func ParseRole(text string) (Role, error) {
	switch Role(text) {
	case Admin, Viewer:
		return Role(text), nil
	}
	return "", ErrInvalidRole
}

func (r Role) Manages() bool {
	return r == Admin
}

type Membership struct {
	TeamID   string
	TeamName TeamName
	UserID   string
	Email    account.Email
	Role     Role
}

func EnsureAdminRemains(members []Membership, userID string, next Role) error {
	if next.Manages() {
		return nil
	}
	for _, member := range members {
		if member.UserID != userID && member.Role.Manages() {
			return nil
		}
	}
	return ErrTeamNeedsAdmin
}
