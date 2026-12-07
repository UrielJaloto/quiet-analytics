package dashboard

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
	"github.com/UrielJaloto/quiet-analytics/internal/presentation/middleware"
	"github.com/UrielJaloto/quiet-analytics/internal/services/auth"
)

var _ Authenticator = (*auth.AuthService)(nil)

func TestRoot_Redirects(t *testing.T) {
	handler := newTestHandler(signedInDependencies())
	cases := map[bool]string{false: "/login", true: "/sites"}
	for signedIn, want := range cases {
		response := getPage(handler, "/", signedIn)

		if response.Code != http.StatusSeeOther || response.Header().Get("Location") != want {
			t.Errorf("signed in %v: %d %s, want 303 %s", signedIn, response.Code, response.Header().Get("Location"), want)
		}
	}
}

func TestRouter_DelegatesStatsAPI(t *testing.T) {
	dependencies := signedInDependencies()
	dependencies.Operations.Stats = http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) { writer.WriteHeader(http.StatusTeapot) })
	dependencies.Operations.StatsRoutes = []string{"GET /api/v1/stats/aggregate"}

	if response := getPage(newTestHandler(dependencies), "/api/v1/stats/aggregate", false); response.Code != http.StatusTeapot {
		t.Errorf("status = %d, want the stats handler", response.Code)
	}
	if response := getPage(newTestHandler(dependencies), "/api/v1/stats/unknown/x", false); response.Code != http.StatusNotFound {
		t.Errorf("unknown api path = %d, want 404", response.Code)
	}
}

func signedInErrorPage() string {
	dashboard, _ := probeDashboard(signedInDependencies())
	page := dashboard.session(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		dashboard.presentError(writer, request, site.ErrSiteNotFound)
	}))
	return getPage(page, "/", true).Body.String()
}

func TestFooter_Attribution(t *testing.T) {
	body := signedInErrorPage()

	if !strings.Contains(body, "IP geolocation by") || !strings.Contains(body, `href="https://db-ip.com"`) {
		t.Errorf("page lacks the DB-IP attribution: %s", body)
	}
}

func TestNav_SignedIn_HasSignOutForm(t *testing.T) {
	body := signedInErrorPage()

	if !strings.Contains(body, `action="/logout"`) || !strings.Contains(body, `value="`+csrfToken+`"`) {
		t.Errorf("nav lacks the sign out form with the token: %s", body)
	}
}

func TestSecurityHeaders_Dashboard(t *testing.T) {
	response := getPage(newTestHandler(signedInDependencies()), "/healthz", false)

	if response.Header().Get("X-Content-Type-Options") != "nosniff" || response.Header().Get("Referrer-Policy") != "same-origin" || response.Header().Get("Content-Security-Policy") == "" {
		t.Errorf("headers = %v, want the DASH-6 headers", response.Header())
	}
}

func TestSiteSection_Unknown_404(t *testing.T) {
	for _, path := range []string{"/example.com/unknown", "/reset/tok/extra"} {
		if response := getPage(newTestHandler(signedInDependencies()), path, true); response.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, response.Code)
		}
	}
	if response := postForm(newTestHandler(signedInDependencies()), "/example.com/settings", url.Values{}, true); response.Code != http.StatusNotFound {
		t.Errorf("POST settings = %d, want 404", response.Code)
	}
}

func TestRouted_SeesMatchedPattern(t *testing.T) {
	dependencies := signedInDependencies()
	dependencies.Operations.StatsRoutes = []string{"GET /api/v1/stats/aggregate"}
	var seen []string
	capture := func(route func(*http.Request) string) middleware.Middleware {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				seen = append(seen, route(request))
				next.ServeHTTP(writer, request)
			})
		}
	}
	handler := NewRouter(dependencies, Options{BaseURL: baseURL}, RouterMiddleware{Routed: []middleware.Routed{capture}})

	for _, path := range []string{"/api/v1/stats/aggregate", "/healthz", "/example.com/settings", "/a/b/c"} {
		getPage(handler, path, false)
	}

	want := []string{"/api/v1/stats/aggregate", "/healthz", "/{domain}/{section}", "unmatched"}
	if strings.Join(seen, " ") != strings.Join(want, " ") {
		t.Errorf("routes = %v, want %v", seen, want)
	}
}
