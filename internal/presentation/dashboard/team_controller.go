package dashboard

import (
	"context"
	"net/http"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/apikey"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
	apikeyservice "github.com/UrielJaloto/quiet-analytics/internal/services/apikey"
	"github.com/UrielJaloto/quiet-analytics/internal/services/invitation"
	teamservice "github.com/UrielJaloto/quiet-analytics/internal/services/team"
)

const (
	teamNewPage = "team_new.html"
	teamPage    = "team.html"
)

type TeamManager interface {
	Create(ctx context.Context, in teamservice.NewTeam) (teamservice.TeamView, error)
	List(ctx context.Context, actorID string) ([]teamservice.TeamView, error)
	Members(ctx context.Context, actorID, teamID string) ([]teamservice.MemberView, error)
	Rename(ctx context.Context, in teamservice.TeamRename) error
	ChangeRole(ctx context.Context, in teamservice.RoleChange) error
	RemoveMember(ctx context.Context, in teamservice.MemberRemoval) error
}

type Inviter interface {
	Invite(ctx context.Context, in invitation.InviteRequest) (invitation.InviteResult, error)
	Pending(ctx context.Context, actorID, teamID string) ([]invitation.InvitationView, error)
	Revoke(ctx context.Context, in invitation.Revocation) error
}

type KeyManager interface {
	Create(ctx context.Context, in apikeyservice.NewKey) (apikeyservice.CreatedKey, error)
	List(ctx context.Context, actorID, teamID string) ([]apikeyservice.KeyView, error)
	Revoke(ctx context.Context, in apikeyservice.KeyRevocation) error
}

var teamMessages = formMessages{
	{team.ErrInvalidTeamName, team.ErrInvalidTeamName.Error()},
	{team.ErrTeamLimit, "team limit reached"},
	{team.ErrAlreadyMember, "already a member"},
	{team.ErrTeamNeedsAdmin, "team needs an admin"},
	{team.ErrInvalidRole, "invalid role"},
	{account.ErrInvalidEmail, "enter a valid email"},
	{apikey.ErrKeyLimit, "api key limit reached"},
}

var teamMissing = formMessages{
	{team.ErrMemberNotFound, "member not found"},
	{team.ErrInvitationNotFound, "invitation not found"},
	{apikey.ErrKeyNotFound, "api key not found"},
}

type teamView struct {
	Team        teamservice.TeamView
	ViewerID    string
	IsAdmin     bool
	Members     []teamservice.MemberView
	Invitations []invitation.InvitationView
	Keys        []apikeyservice.KeyView
	InviteLink  string
	Secret      string
}

type teamOutcome struct {
	flash      string
	inviteLink string
	secret     string
	failure    error
}

type TeamController struct {
	*Dashboard
}

func (c *TeamController) NewForm(writer http.ResponseWriter, request *http.Request) {
	c.render(writer, request, http.StatusOK, teamNewPage, formView{})
}

func (c *TeamController) Create(writer http.ResponseWriter, request *http.Request) {
	viewer, _ := viewerFrom(request.Context())
	created, err := c.dependencies.TeamManager.Create(request.Context(), teamservice.NewTeam{ActorID: viewer.UserID, Name: request.PostFormValue("name")})
	if err != nil {
		c.presentFormError(writer, request, teamNewPage, formView{}, teamMessages, err)
		return
	}
	http.Redirect(writer, request, "/teams/"+created.ID, http.StatusSeeOther)
}

func (c *TeamController) Show(writer http.ResponseWriter, request *http.Request) {
	c.renderTeam(writer, request, teamOutcome{})
}

func (c *TeamController) Rename(writer http.ResponseWriter, request *http.Request) {
	viewer, _ := viewerFrom(request.Context())
	c.finish(writer, request, c.dependencies.TeamManager.Rename(request.Context(), teamservice.TeamRename{ActorID: viewer.UserID, TeamID: request.PathValue("id"), Name: request.PostFormValue("name")}))
}

func (c *TeamController) ChangeRole(writer http.ResponseWriter, request *http.Request) {
	viewer, _ := viewerFrom(request.Context())
	change := teamservice.RoleChange{ActorID: viewer.UserID, TeamID: request.PathValue("id"), UserID: request.PathValue("user"), Role: request.PostFormValue("role")}
	c.finish(writer, request, c.dependencies.TeamManager.ChangeRole(request.Context(), change))
}

func (c *TeamController) RemoveMember(writer http.ResponseWriter, request *http.Request) {
	viewer, _ := viewerFrom(request.Context())
	removal := teamservice.MemberRemoval{ActorID: viewer.UserID, TeamID: request.PathValue("id"), UserID: request.PathValue("user")}
	err := c.dependencies.TeamManager.RemoveMember(request.Context(), removal)
	if err == nil && removal.UserID == viewer.UserID {
		http.Redirect(writer, request, "/sites", http.StatusSeeOther)
		return
	}
	c.finish(writer, request, err)
}

func (c *TeamController) Invite(writer http.ResponseWriter, r *http.Request) {
	viewer, _ := viewerFrom(r.Context())
	request := invitation.InviteRequest{ActorID: viewer.UserID, TeamID: r.PathValue("id"), Email: r.PostFormValue("email"), Role: r.PostFormValue("role")}
	result, err := c.dependencies.Inviter.Invite(r.Context(), request)
	if err != nil {
		c.finish(writer, r, err)
		return
	}
	if result.IsMailed {
		c.renderTeam(writer, r, teamOutcome{flash: "Invitation sent to " + result.Invitation.Email})
		return
	}
	c.renderTeam(writer, r, teamOutcome{inviteLink: c.opts.BaseURL + result.Link})
}

func (c *TeamController) RevokeInvitation(writer http.ResponseWriter, request *http.Request) {
	viewer, _ := viewerFrom(request.Context())
	c.finish(writer, request, c.dependencies.Inviter.Revoke(request.Context(), invitation.Revocation{ActorID: viewer.UserID, TeamID: request.PathValue("id"), InvitationID: request.PathValue("inv")}))
}

func (c *TeamController) CreateKey(writer http.ResponseWriter, request *http.Request) {
	viewer, _ := viewerFrom(request.Context())
	created, err := c.dependencies.KeyManager.Create(request.Context(), apikeyservice.NewKey{ActorID: viewer.UserID, TeamID: request.PathValue("id"), Name: request.PostFormValue("name")})
	if err != nil {
		c.finish(writer, request, err)
		return
	}
	c.renderTeam(writer, request, teamOutcome{secret: created.Secret})
}

func (c *TeamController) RevokeKey(writer http.ResponseWriter, request *http.Request) {
	viewer, _ := viewerFrom(request.Context())
	c.finish(writer, request, c.dependencies.KeyManager.Revoke(request.Context(), apikeyservice.KeyRevocation{ActorID: viewer.UserID, TeamID: request.PathValue("id"), KeyID: request.PathValue("key")}))
}

func (c *TeamController) finish(writer http.ResponseWriter, request *http.Request, err error) {
	if err == nil {
		http.Redirect(writer, request, "/teams/"+request.PathValue("id"), http.StatusSeeOther)
		return
	}
	if message, missing := teamMissing.find(err); missing {
		c.render(writer, request, http.StatusNotFound, errorPage, message)
		return
	}
	if _, known := teamMessages.find(err); known {
		c.renderTeam(writer, request, teamOutcome{failure: err})
		return
	}
	c.presentError(writer, request, err)
}

func (c *TeamController) renderTeam(writer http.ResponseWriter, request *http.Request, outcome teamOutcome) {
	view, err := c.loadTeam(request.Context(), request.PathValue("id"))
	if err != nil {
		c.presentError(writer, request, err)
		return
	}
	view.InviteLink, view.Secret = outcome.inviteLink, outcome.secret
	if outcome.failure != nil {
		c.presentFormError(writer, request, teamPage, view, teamMessages, outcome.failure)
		return
	}
	c.renderFlash(writer, request, http.StatusOK, teamPage, view, outcome.flash)
}

func (c *TeamController) loadTeam(ctx context.Context, teamID string) (teamView, error) {
	viewer, _ := viewerFrom(ctx)
	view := teamView{ViewerID: viewer.UserID}
	teams, err := c.dependencies.TeamManager.List(ctx, viewer.UserID)
	if err != nil {
		return view, err
	}
	found := false
	for _, candidate := range teams {
		if candidate.ID == teamID {
			view.Team, found = candidate, true
		}
	}
	if !found {
		return view, team.ErrTeamNotFound
	}
	if view.Members, err = c.dependencies.TeamManager.Members(ctx, viewer.UserID, teamID); err != nil {
		return view, err
	}
	view.IsAdmin = view.Team.Role == string(team.Admin)
	if !view.IsAdmin {
		return view, nil
	}
	if view.Invitations, err = c.dependencies.Inviter.Pending(ctx, viewer.UserID, teamID); err != nil {
		return view, err
	}
	view.Keys, err = c.dependencies.KeyManager.List(ctx, viewer.UserID, teamID)
	return view, err
}
