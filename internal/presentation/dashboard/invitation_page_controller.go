package dashboard

import (
	"context"
	"errors"
	"net/http"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
	"github.com/UrielJaloto/quiet-analytics/internal/services/invitation"
)

const (
	invitePage              = "invite.html"
	messageInvitationAbsent = "invitation not found"
)

type Invitations interface {
	Find(ctx context.Context, secret string) (invitation.InvitationView, error)
	Accept(ctx context.Context, in invitation.Acceptance) error
}

type inviteView struct {
	Invitation invitation.InvitationView
	Token      string
	SignedIn   bool
}

type InvitationPageController struct {
	*Dashboard
}

func (c *InvitationPageController) Show(writer http.ResponseWriter, request *http.Request) {
	token := request.PathValue("token")
	found, err := c.dependencies.Accounts.Invitations.Find(request.Context(), token)
	if errors.Is(err, team.ErrInvitationNotFound) {
		c.render(writer, request, page{name: errorPage, status: http.StatusNotFound, data: messageInvitationAbsent})
		return
	}
	if err != nil {
		c.presentError(writer, request, err)
		return
	}
	_, signedIn := viewerFrom(request.Context())
	c.render(writer, request, page{name: invitePage, status: http.StatusOK, data: inviteView{Invitation: found, Token: token, SignedIn: signedIn}})
}

func (c *InvitationPageController) Accept(writer http.ResponseWriter, request *http.Request) {
	viewer, _ := viewerFrom(request.Context())
	acceptance := invitation.Acceptance{UserID: viewer.UserID, Email: viewer.Email, Token: request.PathValue("token")}
	err := c.dependencies.Accounts.Invitations.Accept(request.Context(), acceptance)
	if errors.Is(err, team.ErrInvitationNotFound) {
		c.render(writer, request, page{name: errorPage, status: http.StatusNotFound, data: messageInvitationAbsent})
		return
	}
	if err != nil {
		c.presentError(writer, request, err)
		return
	}
	http.Redirect(writer, request, "/sites", http.StatusSeeOther)
}
