package dashboard

import (
	"log/slog"
	"net/http"
	"net/url"
	"slices"

	"github.com/UrielJaloto/quiet-analytics/internal/presentation/middleware"
)

const appPattern = "/"

type Accounts struct {
	Authenticator Authenticator
	Registrar     Registrar
	SignIn        SignInService
	Recovery      Recovery
	Passwords     Passwords
	Invitations   Invitations
	LoginEmail    middleware.Limiter
	LoginIP       middleware.Limiter
}

type Workspace struct {
	Sites         Sites
	Teams         Teams
	Reports       Reports
	TeamManager   TeamManager
	MemberManager MemberManager
	Inviter       Inviter
	KeyManager    KeyManager
}

type Operations struct {
	Pingers     []Pinger
	Stats       http.Handler
	StatsRoutes []string
}

type Dependencies struct {
	Accounts   Accounts
	Workspace  Workspace
	Operations Operations
}

type Options struct {
	SecureCookies bool
	BaseURL       string
	CollectorURL  string
}

type RouterMiddleware struct {
	Routed []middleware.Routed
	Outer  []middleware.Middleware
}

type Dashboard struct {
	*renderer
	dependencies Dependencies
	options      Options
	baseHost     string
	log          *slog.Logger
}

func NewRouter(dependencies Dependencies, options Options, wrap RouterMiddleware) http.Handler {
	log := slog.Default()
	pages := mustParsePages(templateFiles, log)
	dashboard := &Dashboard{renderer: pages, dependencies: dependencies, options: options, baseHost: parseHost(options.BaseURL), log: log}
	mux := http.NewServeMux()
	dashboard.routes(mux)
	app := middleware.Chain(mux, dashboard.formLimit, dashboard.session, dashboard.csrf)
	root := http.NewServeMux()
	for _, pattern := range dependencies.Operations.StatsRoutes {
		root.Handle(pattern, dependencies.Operations.Stats)
	}
	root.Handle(appPattern, app)
	route := func(request *http.Request) string { return matchRoute(root, mux, request) }
	return middleware.Chain(root, slices.Concat(middleware.Bind(route, wrap.Routed...), wrap.Outer, []middleware.Middleware{middleware.SecurityHeaders()})...)
}

func matchRoute(root, app *http.ServeMux, request *http.Request) string {
	if pattern := middleware.Route(root, request); pattern != appPattern {
		return pattern
	}
	return middleware.Route(app, request)
}

func parseHost(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return parsed.Host
}

func (d *Dashboard) routes(mux *http.ServeMux) {
	health := &HealthController{pingers: d.dependencies.Operations.Pingers}
	mux.HandleFunc("GET /healthz", health.Healthz)
	mux.HandleFunc("GET /readyz", health.Readyz)
	mux.HandleFunc("GET /static/app.css", serveStylesheet)
	mux.HandleFunc("GET /{$}", d.home)
	d.accountRoutes(mux)
	d.teamRoutes(mux)
	d.siteRoutes(mux)
}

func (d *Dashboard) accountRoutes(mux *http.ServeMux) {
	accounts := &AccountController{Dashboard: d}
	mux.HandleFunc("GET /signup", accounts.SignupForm)
	mux.HandleFunc("POST /signup", accounts.Signup)
	mux.HandleFunc("GET /login", accounts.LoginForm)
	mux.HandleFunc("POST /login", accounts.Login)
	mux.HandleFunc("POST /logout", requireViewer(accounts.Logout))
	mux.HandleFunc("GET /forgot", accounts.ForgotForm)
	mux.HandleFunc("POST /forgot", accounts.Forgot)
	mux.HandleFunc("GET /reset/{token}", accounts.ResetForm)
	mux.HandleFunc("POST /reset/{token}", accounts.Reset)
	mux.HandleFunc("GET /account", requireViewer(accounts.Show))
	mux.HandleFunc("POST /account/password", requireViewer(accounts.ChangePassword))
	invitations := &InvitationPageController{Dashboard: d}
	mux.HandleFunc("GET /invite/{token}", invitations.Show)
	mux.HandleFunc("POST /invite/{token}", requireViewer(invitations.Accept))
}

func (d *Dashboard) teamRoutes(mux *http.ServeMux) {
	teams := &TeamController{Dashboard: d}
	mux.HandleFunc("GET /teams/new", requireViewer(teams.NewForm))
	mux.HandleFunc("POST /teams/new", requireViewer(teams.Create))
	mux.HandleFunc("GET /teams/{id}", requireViewer(teams.Show))
	mux.HandleFunc("POST /teams/{id}/rename", requireViewer(teams.Rename))
	mux.HandleFunc("POST /teams/{id}/members/{user}/role", requireViewer(teams.ChangeRole))
	mux.HandleFunc("POST /teams/{id}/members/{user}/remove", requireViewer(teams.RemoveMember))
	mux.HandleFunc("POST /teams/{id}/invitations", requireViewer(teams.Invite))
	mux.HandleFunc("POST /teams/{id}/invitations/{inv}/revoke", requireViewer(teams.RevokeInvitation))
	mux.HandleFunc("POST /teams/{id}/keys", requireViewer(teams.CreateKey))
	mux.HandleFunc("POST /teams/{id}/keys/{key}/revoke", requireViewer(teams.RevokeKey))
}

func (d *Dashboard) siteRoutes(mux *http.ServeMux) {
	sites := &SiteController{Dashboard: d}
	mux.HandleFunc("GET /sites", requireViewer(sites.List))
	mux.HandleFunc("GET /sites/new", requireViewer(sites.NewForm))
	mux.HandleFunc("POST /sites/new", requireViewer(sites.Create))
	reports := &ReportController{Dashboard: d}
	mux.HandleFunc("GET /{domain}", requireViewer(reports.Show))
	mux.HandleFunc("/{domain}/{section}", requireViewer(d.siteSection(map[string]http.HandlerFunc{
		"GET settings": sites.Settings,
		"POST delete":  sites.Delete,
	})))
}

func (d *Dashboard) home(writer http.ResponseWriter, request *http.Request) {
	if _, signedIn := viewerFrom(request.Context()); signedIn {
		http.Redirect(writer, request, "/sites", http.StatusSeeOther)
		return
	}
	http.Redirect(writer, request, "/login", http.StatusSeeOther)
}

func (d *Dashboard) siteSection(sections map[string]http.HandlerFunc) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		handler, found := sections[request.Method+" "+request.PathValue("section")]
		if !found {
			d.render(writer, request, page{name: errorPage, status: http.StatusNotFound, data: messageNotFound})
			return
		}
		handler(writer, request)
	}
}
