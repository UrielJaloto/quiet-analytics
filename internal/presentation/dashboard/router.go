package dashboard

import (
	"log/slog"
	"net/http"
	"net/url"
	"slices"

	"github.com/UrielJaloto/quiet-analytics/internal/presentation/middleware"
)

const appPattern = "/"

type Dependencies struct {
	Auth        Authenticator
	Registrar   Registrar
	SignIn      SignInService
	Recovery    Recovery
	Passwords   Passwords
	Invitations Invitations
	Sites       Sites
	Teams       Teams
	Reports     Reports
	TeamManager TeamManager
	Inviter     Inviter
	KeyManager  KeyManager
	LoginEmail  middleware.Limiter
	LoginIP     middleware.Limiter
	Pingers     []Pinger
	Stats       http.Handler
	StatsRoutes []string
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
	opts         Options
	baseHost     string
	log          *slog.Logger
}

func New(dependencies Dependencies, options Options, wrap RouterMiddleware) http.Handler {
	log := slog.Default()
	pages := mustParsePages(templateFiles, log)
	dashboard := &Dashboard{renderer: pages, dependencies: dependencies, opts: options, baseHost: parseHost(options.BaseURL), log: log}
	mux := http.NewServeMux()
	dashboard.routes(mux)
	app := middleware.Chain(mux, dashboard.formLimit, dashboard.session, dashboard.csrf)
	root := http.NewServeMux()
	for _, pattern := range dependencies.StatsRoutes {
		root.Handle(pattern, dependencies.Stats)
	}
	root.Handle(appPattern, app)
	route := func(request *http.Request) string { return matchRoute(root, mux, request) }
	return middleware.Chain(root, slices.Concat(middleware.Bind(route, wrap.Routed...), wrap.Outer, []middleware.Middleware{middleware.SecurityHeaders()})...)
}

func matchRoute(root, app *http.ServeMux, r *http.Request) string {
	if pattern := middleware.Route(root, r); pattern != appPattern {
		return pattern
	}
	return middleware.Route(app, r)
}

func parseHost(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return parsed.Host
}

func (d *Dashboard) routes(mux *http.ServeMux) {
	health := &HealthController{pingers: d.dependencies.Pingers}
	mux.HandleFunc("GET /healthz", health.Healthz)
	mux.HandleFunc("GET /readyz", health.Readyz)
	mux.HandleFunc("GET /static/app.css", serveStylesheet)
	mux.HandleFunc("GET /{$}", d.home)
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
	sites := &SiteController{Dashboard: d}
	mux.HandleFunc("GET /sites", requireViewer(sites.List))
	mux.HandleFunc("GET /sites/new", requireViewer(sites.NewForm))
	mux.HandleFunc("POST /sites/new", requireViewer(sites.Create))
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
			d.render(writer, request, http.StatusNotFound, errorPage, messageNotFound)
			return
		}
		handler(writer, request)
	}
}
