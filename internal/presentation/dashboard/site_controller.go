package dashboard

import (
	"context"
	"fmt"
	"net/http"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
	siteservice "github.com/UrielJaloto/quiet-analytics/internal/services/site"
	teamservice "github.com/UrielJaloto/quiet-analytics/internal/services/team"
)

const (
	sitesPage        = "sites.html"
	siteNewPage      = "site_new.html"
	siteSettingsPage = "site_settings.html"
	defaultTimezone  = "UTC"
)

type Sites interface {
	Add(ctx context.Context, in siteservice.NewSite) (siteservice.SiteView, error)
	List(ctx context.Context, actorID string) ([]siteservice.SiteView, error)
	Find(ctx context.Context, actorID, domain string) (siteservice.SiteView, error)
	Delete(ctx context.Context, in siteservice.SiteRemoval) error
}

type Teams interface {
	List(ctx context.Context, actorID string) ([]teamservice.TeamView, error)
}

var siteMessages = formMessages{
	{site.ErrInvalidDomain, "invalid domain"},
	{site.ErrInvalidTimezone, "invalid time zone"},
	{site.ErrDomainTaken, "domain already registered"},
	{site.ErrSiteLimit, "site limit reached"},
	{team.ErrAdminRequired, "admin role required"},
}

type siteFormView struct {
	Domain   string
	Timezone string
	TeamID   string
	Teams    []teamservice.TeamView
	failure  error
}

type siteSettingsView struct {
	Site    siteservice.SiteView
	Snippet string
}

type SiteController struct {
	*Dashboard
}

func (c *SiteController) List(writer http.ResponseWriter, request *http.Request) {
	viewer, _ := viewerFrom(request.Context())
	sites, err := c.dependencies.Workspace.Sites.List(request.Context(), viewer.UserID)
	if err != nil {
		c.presentError(writer, request, err)
		return
	}
	c.render(writer, request, page{name: sitesPage, status: http.StatusOK, data: sites})
}

func (c *SiteController) NewForm(writer http.ResponseWriter, request *http.Request) {
	c.renderNewForm(writer, request, siteFormView{Timezone: defaultTimezone})
}

func (c *SiteController) Create(writer http.ResponseWriter, request *http.Request) {
	viewer, _ := viewerFrom(request.Context())
	in := siteservice.NewSite{ActorID: viewer.UserID, TeamID: request.PostFormValue("team_id"), Domain: request.PostFormValue("domain"), Timezone: request.PostFormValue("timezone")}
	added, err := c.dependencies.Workspace.Sites.Add(request.Context(), in)
	if err != nil {
		c.renderNewForm(writer, request, siteFormView{Domain: in.Domain, Timezone: in.Timezone, TeamID: in.TeamID, failure: err})
		return
	}
	http.Redirect(writer, request, "/"+added.Domain+"/settings", http.StatusSeeOther)
}

func (c *SiteController) renderNewForm(writer http.ResponseWriter, request *http.Request, view siteFormView) {
	viewer, _ := viewerFrom(request.Context())
	teams, err := c.dependencies.Workspace.Teams.List(request.Context(), viewer.UserID)
	if err != nil {
		c.presentError(writer, request, err)
		return
	}
	for _, candidate := range teams {
		if candidate.Role == string(team.Admin) {
			view.Teams = append(view.Teams, candidate)
		}
	}
	if view.failure != nil {
		c.presentFormError(writer, request, formFailure{page: siteNewPage, data: view, messages: siteMessages, err: view.failure})
		return
	}
	c.render(writer, request, page{name: siteNewPage, status: http.StatusOK, data: view})
}

func (c *SiteController) Settings(writer http.ResponseWriter, request *http.Request) {
	viewer, _ := viewerFrom(request.Context())
	found, err := c.dependencies.Workspace.Sites.Find(request.Context(), viewer.UserID, request.PathValue("domain"))
	if err != nil {
		c.presentError(writer, request, err)
		return
	}
	snippet := fmt.Sprintf(`<script defer data-domain="%s" src="%s/script.js"></script>`, found.Domain, c.options.CollectorURL)
	c.render(writer, request, page{name: siteSettingsPage, status: http.StatusOK, data: siteSettingsView{Site: found, Snippet: snippet}})
}

func (c *SiteController) Delete(writer http.ResponseWriter, request *http.Request) {
	viewer, _ := viewerFrom(request.Context())
	if err := c.dependencies.Workspace.Sites.Delete(request.Context(), siteservice.SiteRemoval{ActorID: viewer.UserID, Domain: request.PathValue("domain")}); err != nil {
		c.presentError(writer, request, err)
		return
	}
	http.Redirect(writer, request, "/sites", http.StatusSeeOther)
}
