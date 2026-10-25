package dashboard

import (
	"log/slog"
	"net/http"
	"net/url"
	"slices"

	"github.com/UrielJaloto/quiet-analytics/internal/presentation/middleware"
)

type Dependencies struct {
	Auth    Authenticator
	Pingers []Pinger
	Stats   http.Handler
}

type Options struct {
	SecureCookies bool
	BaseURL       string
	CollectorURL  string
}

type RouterMiddleware struct {
	Outer []middleware.Middleware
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
	app := middleware.Chain(mux, dashboard.session, dashboard.csrf)
	root := http.NewServeMux()
	root.Handle("/api/v1/", dependencies.Stats)
	root.Handle("/", app)
	return middleware.Chain(root, slices.Concat(wrap.Outer, []middleware.Middleware{middleware.SecurityHeaders()})...)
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
}

func (d *Dashboard) home(writer http.ResponseWriter, request *http.Request) {
	if _, signedIn := viewerFrom(request.Context()); signedIn {
		http.Redirect(writer, request, "/sites", http.StatusSeeOther)
		return
	}
	http.Redirect(writer, request, "/login", http.StatusSeeOther)
}
