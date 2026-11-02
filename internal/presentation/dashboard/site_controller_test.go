package dashboard

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
	siteservice "github.com/UrielJaloto/quiet-analytics/internal/services/site"
	teamservice "github.com/UrielJaloto/quiet-analytics/internal/services/team"
)

type sitesStub struct {
	views     []siteservice.SiteView
	found     siteservice.SiteView
	addErr    error
	listErr   error
	findErr   error
	deleteErr error
	added     siteservice.NewSite
	removed   siteservice.SiteRemoval
}

func (s *sitesStub) Add(_ context.Context, in siteservice.NewSite) (siteservice.SiteView, error) {
	s.added = in
	return siteservice.SiteView{Domain: in.Domain}, s.addErr
}

func (s *sitesStub) List(context.Context, string) ([]siteservice.SiteView, error) {
	return s.views, s.listErr
}

func (s *sitesStub) Find(context.Context, string, string) (siteservice.SiteView, error) {
	return s.found, s.findErr
}

func (s *sitesStub) Delete(_ context.Context, in siteservice.SiteRemoval) error {
	s.removed = in
	return s.deleteErr
}

type teamsStub struct {
	views   []teamservice.TeamView
	listErr error
}

func (t teamsStub) List(context.Context, string) ([]teamservice.TeamView, error) {
	return t.views, t.listErr
}

func siteFixture() (*sitesStub, *Dependencies) {
	sites := &sitesStub{found: siteservice.SiteView{Domain: "example.com", TeamName: "Acme", Timezone: "UTC", Role: "admin", CanManage: true}}
	dependencies := newAccountFixture().dependencies
	dependencies.Sites = sites
	dependencies.Teams = teamsStub{views: []teamservice.TeamView{{ID: "t1", Name: "Acme", Role: "admin"}, {ID: "t2", Name: "Guest", Role: "viewer"}}}
	return sites, &dependencies
}

func TestSites_List(t *testing.T) {
	sites, dependencies := siteFixture()
	sites.views = []siteservice.SiteView{{Domain: "example.com", TeamName: "Acme"}, {Domain: "blog.example.org", TeamName: "Acme"}}

	body := getPage(newTestHandler(*dependencies), "/sites", true).Body.String()

	if !strings.Contains(body, `href="/example.com"`) || !strings.Contains(body, `href="/blog.example.org"`) {
		t.Errorf("sites page lacks the domains: %s", body)
	}
}

func TestSites_Empty(t *testing.T) {
	_, dependencies := siteFixture()

	if body := getPage(newTestHandler(*dependencies), "/sites", true).Body.String(); !strings.Contains(body, "No sites yet") {
		t.Errorf("empty sites page = %s", body)
	}
}

func TestSiteController_New_Form_ListsAdminTeams(t *testing.T) {
	_, dependencies := siteFixture()

	body := getPage(newTestHandler(*dependencies), "/sites/new", true).Body.String()

	if !strings.Contains(body, `value="t1"`) || strings.Contains(body, `value="t2"`) || !strings.Contains(body, `value="UTC"`) {
		t.Errorf("new site form = %s", body)
	}
}

func TestSiteController_New_Success(t *testing.T) {
	sites, dependencies := siteFixture()
	form := url.Values{"domain": {"example.com"}, "timezone": {"UTC"}, "team_id": {"t1"}}

	response := postForm(newTestHandler(*dependencies), "/sites/new", form, true)

	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/example.com/settings" {
		t.Errorf("POST /sites/new = %d %v", response.Code, response.Header())
	}
	if sites.added != (siteservice.NewSite{ActorID: testViewer.UserID, TeamID: "t1", Domain: "example.com", Timezone: "UTC"}) {
		t.Errorf("added = %+v", sites.added)
	}
}

func TestSiteController_New_Errors(t *testing.T) {
	cases := map[error]string{
		site.ErrInvalidDomain:   "invalid domain",
		site.ErrInvalidTimezone: "invalid time zone",
		site.ErrDomainTaken:     "domain already registered",
		site.ErrSiteLimit:       "site limit reached",
		team.ErrAdminRequired:   "admin role required",
	}
	for err, message := range cases {
		sites, dependencies := siteFixture()
		sites.addErr = err

		response := postForm(newTestHandler(*dependencies), "/sites/new", url.Values{"domain": {"bad domain"}, "team_id": {"t1"}}, true)

		body := response.Body.String()
		if response.Code != http.StatusUnprocessableEntity || !strings.Contains(body, message) || !strings.Contains(body, `value="t1" selected`) {
			t.Errorf("%v: %d %s", err, response.Code, body)
		}
	}
}

func TestSettings_Snippet(t *testing.T) {
	_, dependencies := siteFixture()

	body := getPage(newTestHandler(*dependencies), "/example.com/settings", true).Body.String()

	want := `&lt;script defer data-domain=&#34;example.com&#34; src=&#34;https://c.example/script.js&#34;&gt;&lt;/script&gt;`
	if !strings.Contains(body, want) || !strings.Contains(body, `action="/example.com/delete"`) {
		t.Errorf("settings page lacks the snippet or the delete form: %s", body)
	}
}

func TestSettings_ViewerHasNoDelete(t *testing.T) {
	sites, dependencies := siteFixture()
	sites.found.CanManage = false

	if body := getPage(newTestHandler(*dependencies), "/example.com/settings", true).Body.String(); strings.Contains(body, "/delete") {
		t.Error("a viewer must not see the delete form")
	}
}

func TestSettings_OtherTeam_404(t *testing.T) {
	sites, dependencies := siteFixture()
	sites.findErr = site.ErrSiteNotFound

	if response := getPage(newTestHandler(*dependencies), "/example.com/settings", true); response.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", response.Code)
	}
}

func TestDelete_Success(t *testing.T) {
	sites, dependencies := siteFixture()

	response := postForm(newTestHandler(*dependencies), "/example.com/delete", url.Values{}, true)

	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/sites" || sites.removed != (siteservice.SiteRemoval{ActorID: testViewer.UserID, Domain: "example.com"}) {
		t.Errorf("POST delete = %d %v, removed %+v", response.Code, response.Header(), sites.removed)
	}
}

func TestDelete_Viewer404(t *testing.T) {
	sites, dependencies := siteFixture()
	sites.deleteErr = team.ErrAdminRequired

	if response := postForm(newTestHandler(*dependencies), "/example.com/delete", url.Values{}, true); response.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", response.Code)
	}
}

func TestSitePages_UnexpectedError_500(t *testing.T) {
	cases := map[string]struct {
		breakIt func(*sitesStub, *Dependencies)
		method  string
		path    string
	}{
		"list":  {func(stub *sitesStub, _ *Dependencies) { stub.listErr = errUnexpected }, "GET", "/sites"},
		"teams": {func(_ *sitesStub, dependencies *Dependencies) { dependencies.Teams = teamsStub{listErr: errUnexpected} }, "GET", "/sites/new"},
		"add":   {func(stub *sitesStub, _ *Dependencies) { stub.addErr = errUnexpected }, "POST", "/sites/new"},
		"add, teams": {func(stub *sitesStub, dependencies *Dependencies) {
			stub.addErr = site.ErrInvalidDomain
			dependencies.Teams = teamsStub{listErr: errUnexpected}
		}, "POST", "/sites/new"},
		"settings":    {func(stub *sitesStub, _ *Dependencies) { stub.findErr = errUnexpected }, "GET", "/example.com/settings"},
		"delete site": {func(stub *sitesStub, _ *Dependencies) { stub.deleteErr = errUnexpected }, "POST", "/example.com/delete"},
	}
	for name, testCase := range cases {
		sites, dependencies := siteFixture()
		testCase.breakIt(sites, dependencies)

		response := getPage(newTestHandler(*dependencies), testCase.path, true)
		if testCase.method == "POST" {
			response = postForm(newTestHandler(*dependencies), testCase.path, url.Values{}, true)
		}

		if response.Code != http.StatusInternalServerError {
			t.Errorf("%s: %d", name, response.Code)
		}
	}
}
