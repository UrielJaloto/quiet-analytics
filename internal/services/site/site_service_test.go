package site

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
)

var _ interface {
	Authorize(ctx context.Context, p site.Principal, d site.Domain) (site.Site, error)
} = (*SiteService)(nil)

var (
	utc          = mustTimezone("UTC")
	adminOfAcme  = team.Membership{TeamID: "t1", TeamName: "Acme", UserID: "u1", Role: team.Admin}
	viewerOfAcme = team.Membership{TeamID: "t1", TeamName: "Acme", UserID: "u1", Role: team.Viewer}
	viewerOfBeta = team.Membership{TeamID: "t2", TeamName: "Beta", UserID: "u1", Role: team.Viewer}
	exampleSite  = site.Site{ID: "s1", TeamID: "t1", Domain: "example.com", Timezone: utc}
	exampleView  = SiteView{ID: "s1", TeamID: "t1", TeamName: "Acme", Domain: "example.com", Timezone: "UTC", Role: "admin", CanManage: true}
)

func mustTimezone(name string) site.Timezone {
	timezone, err := site.ParseTimezone(name)
	if err != nil {
		panic(err)
	}
	return timezone
}

type fixture struct {
	sites   *sitesFake
	members *membersStub
	eraser  *eraserSpy
	order   *[]string
	service *SiteService
}

func newFixture() fixture {
	order := &[]string{}
	setup := fixture{
		sites:   &sitesFake{byDomain: map[site.Domain]site.Site{"example.com": exampleSite}, order: order},
		members: &membersStub{byTeam: map[string]team.Membership{"t1": adminOfAcme}},
		eraser:  &eraserSpy{order: order},
		order:   order,
	}
	setup.service = NewSiteService(setup.sites, setup.members, setup.eraser)
	return setup
}

func (f fixture) asViewer() fixture {
	f.members.byTeam["t1"] = viewerOfAcme
	return f
}

func (f fixture) asOutsider() fixture {
	delete(f.members.byTeam, "t1")
	return f
}

func addExample(service *SiteService) (SiteView, error) {
	return service.Add(context.Background(), NewSite{ActorID: "u1", TeamID: "t1", Domain: "example.com"})
}

func TestAdd_ByAdmin_CreatesSite(t *testing.T) {
	fixture := newFixture()
	fixture.sites.count = 49

	got, err := fixture.service.Add(context.Background(), NewSite{ActorID: "u1", TeamID: "t1", Domain: " WWW.Example.com ", Timezone: ""})

	if err != nil || got != exampleView {
		t.Fatalf("Add = %+v, %v; want %+v", got, err, exampleView)
	}
	want := []site.Site{{TeamID: "t1", Domain: "example.com", Timezone: utc}}
	if !slices.Equal(fixture.sites.created, want) {
		t.Errorf("created %+v, want %+v", fixture.sites.created, want)
	}
}

func TestAdd_FiftiethSite_ReturnsLimit(t *testing.T) {
	fixture := newFixture()
	fixture.sites.count = 50

	_, err := addExample(fixture.service)

	if !errors.Is(err, site.ErrSiteLimit) || len(fixture.sites.created) != 0 {
		t.Errorf("Add = %v, created %d; want ErrSiteLimit, 0", err, len(fixture.sites.created))
	}
}

func TestAdd_DomainTaken_ReturnsErrDomainTaken(t *testing.T) {
	fixture := newFixture()
	fixture.sites.createErr = site.ErrDomainTaken

	_, err := addExample(fixture.service)

	if !errors.Is(err, site.ErrDomainTaken) {
		t.Errorf("Add = %v, want ErrDomainTaken", err)
	}
}

func TestAdd_ByViewer_ReturnsAdminRequired(t *testing.T) {
	fixture := newFixture().asViewer()

	_, err := addExample(fixture.service)

	if !errors.Is(err, team.ErrAdminRequired) || len(fixture.sites.created) != 0 {
		t.Errorf("Add = %v, created %d; want ErrAdminRequired, 0", err, len(fixture.sites.created))
	}
}

func TestAdd_Outsider_ReturnsTeamNotFound(t *testing.T) {
	fixture := newFixture().asOutsider()

	_, err := addExample(fixture.service)

	if err != team.ErrTeamNotFound {
		t.Errorf("Add = %v, want ErrTeamNotFound as is", err)
	}
}

func TestAdd_InvalidInput(t *testing.T) {
	cases := []struct {
		domain   string
		timezone string
		wantErr  error
	}{
		{domain: "localhost", wantErr: site.ErrInvalidDomain},
		{domain: "example.com", timezone: "Mars/Olympus", wantErr: site.ErrInvalidTimezone},
	}
	for _, testCase := range cases {
		fixture := newFixture()

		_, err := fixture.service.Add(context.Background(), NewSite{ActorID: "u1", TeamID: "t1", Domain: testCase.domain, Timezone: testCase.timezone})

		if !errors.Is(err, testCase.wantErr) || fixture.members.reads != 0 {
			t.Errorf("Add(%q, %q) = %v, reads %d; want %v, 0", testCase.domain, testCase.timezone, err, fixture.members.reads, testCase.wantErr)
		}
	}
}

func TestList_JoinsMemberships(t *testing.T) {
	fixture := newFixture()
	fixture.members.memberships = []team.Membership{adminOfAcme, viewerOfBeta}
	fixture.sites.listed = []site.Site{
		{ID: "s1", TeamID: "t1", Domain: "a.com", Timezone: utc},
		{ID: "s2", TeamID: "t2", Domain: "b.com", Timezone: utc},
	}

	got, err := fixture.service.List(context.Background(), "u1")

	want := []SiteView{
		{ID: "s1", TeamID: "t1", TeamName: "Acme", Domain: "a.com", Timezone: "UTC", Role: "admin", CanManage: true},
		{ID: "s2", TeamID: "t2", TeamName: "Beta", Domain: "b.com", Timezone: "UTC", Role: "viewer", CanManage: false},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("List = %+v, %v; want %+v", got, err, want)
	}
	if len(fixture.sites.listedFor) != 1 || !slices.Equal(fixture.sites.listedFor[0], []string{"t1", "t2"}) {
		t.Errorf("ListForTeams got %v, want [[t1 t2]]", fixture.sites.listedFor)
	}
}

func TestList_NoTeams_ReturnsEmpty(t *testing.T) {
	fixture := newFixture()

	got, err := fixture.service.List(context.Background(), "u1")

	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("List = %#v, %v; want empty non-nil slice", got, err)
	}
	if len(fixture.sites.listedFor) != 1 || fixture.sites.listedFor[0] == nil || len(fixture.sites.listedFor[0]) != 0 {
		t.Errorf("ListForTeams got %#v, want one empty slice", fixture.sites.listedFor)
	}
}

func TestFind_Member_ReturnsView(t *testing.T) {
	fixture := newFixture()

	got, err := fixture.service.Find(context.Background(), "u1", "Example.com")

	if err != nil || got != exampleView {
		t.Errorf("Find = %+v, %v; want %+v", got, err, exampleView)
	}
}

func TestFind_Outsider_ReturnsSiteNotFound(t *testing.T) {
	fixture := newFixture().asOutsider()

	got, err := fixture.service.Find(context.Background(), "u1", "example.com")

	if err != site.ErrSiteNotFound || got != (SiteView{}) {
		t.Errorf("Find = %+v, %v; want zero, ErrSiteNotFound", got, err)
	}
}

func TestFind_InvalidDomain_ReturnsSiteNotFound(t *testing.T) {
	fixture := newFixture()

	_, err := fixture.service.Find(context.Background(), "u1", "x")

	if err != site.ErrSiteNotFound || fixture.members.reads != 0 {
		t.Errorf("Find = %v, reads %d; want ErrSiteNotFound, 0", err, fixture.members.reads)
	}
}

func TestFind_UnknownDomain_ReturnsSiteNotFound(t *testing.T) {
	fixture := newFixture()

	_, err := fixture.service.Find(context.Background(), "u1", "unknown.com")

	if err != site.ErrSiteNotFound {
		t.Errorf("Find = %v, want ErrSiteNotFound as is", err)
	}
}

func TestDelete_ByAdmin_ErasesThenDeletes(t *testing.T) {
	fixture := newFixture()

	err := fixture.service.Delete(context.Background(), SiteRemoval{ActorID: "u1", Domain: "example.com"})

	if err != nil || !slices.Equal(*fixture.order, []string{"erase s1", "delete s1"}) {
		t.Errorf("Delete = %v, order %v; want nil, [erase s1 delete s1]", err, *fixture.order)
	}
}

func TestDelete_EraseFails_KeepsRow(t *testing.T) {
	fixture := newFixture()
	cause := errors.New("x")
	fixture.eraser.err = cause

	err := fixture.service.Delete(context.Background(), SiteRemoval{ActorID: "u1", Domain: "example.com"})

	if !errors.Is(err, cause) || err.Error() != "erase events: x" || len(fixture.sites.deleted) != 0 {
		t.Errorf("Delete = %v, deleted %v; want erase events: x, none", err, fixture.sites.deleted)
	}
}

func TestDelete_ByViewer_ReturnsAdminRequired(t *testing.T) {
	fixture := newFixture().asViewer()

	err := fixture.service.Delete(context.Background(), SiteRemoval{ActorID: "u1", Domain: "example.com"})

	if !errors.Is(err, team.ErrAdminRequired) || len(fixture.eraser.erased) != 0 || len(fixture.sites.deleted) != 0 {
		t.Errorf("Delete = %v, erased %v, deleted %v; want ErrAdminRequired, none", err, fixture.eraser.erased, fixture.sites.deleted)
	}
}

func TestDelete_Outsider_ReturnsSiteNotFound(t *testing.T) {
	fixture := newFixture().asOutsider()

	err := fixture.service.Delete(context.Background(), SiteRemoval{ActorID: "u1", Domain: "example.com"})

	if err != site.ErrSiteNotFound || len(fixture.eraser.erased) != 0 {
		t.Errorf("Delete = %v, erased %v; want ErrSiteNotFound, none", err, fixture.eraser.erased)
	}
}

func TestAuthorize_UserMember_ReturnsSite(t *testing.T) {
	fixture := newFixture()

	got, err := fixture.service.Authorize(context.Background(), site.UserPrincipal("u1"), "example.com")

	if err != nil || got != exampleSite {
		t.Errorf("Authorize = %+v, %v; want %+v", got, err, exampleSite)
	}
}

func TestAuthorize_UserOutsider_ReturnsSiteNotFound(t *testing.T) {
	fixture := newFixture().asOutsider()

	got, err := fixture.service.Authorize(context.Background(), site.UserPrincipal("u1"), "example.com")

	if err != site.ErrSiteNotFound || got != (site.Site{}) {
		t.Errorf("Authorize = %+v, %v; want zero, ErrSiteNotFound", got, err)
	}
}

func TestAuthorize_TeamKey_OwnTeam_ReturnsSite(t *testing.T) {
	fixture := newFixture()

	got, err := fixture.service.Authorize(context.Background(), site.TeamPrincipal("t1"), "example.com")

	if err != nil || got != exampleSite || fixture.members.reads != 0 {
		t.Errorf("Authorize = %+v, %v, reads %d; want %+v, 0", got, err, fixture.members.reads, exampleSite)
	}
}

func TestAuthorize_TeamKey_OtherTeam_ReturnsSiteNotFound(t *testing.T) {
	fixture := newFixture()

	got, err := fixture.service.Authorize(context.Background(), site.TeamPrincipal("t2"), "example.com")

	if err != site.ErrSiteNotFound || got != (site.Site{}) || fixture.members.reads != 0 {
		t.Errorf("Authorize = %+v, %v, reads %d; want zero, ErrSiteNotFound, 0", got, err, fixture.members.reads)
	}
}

func TestAuthorize_UnknownDomain_ReturnsSiteNotFound(t *testing.T) {
	fixture := newFixture()

	_, err := fixture.service.Authorize(context.Background(), site.TeamPrincipal("t1"), "unknown.com")

	if err != site.ErrSiteNotFound {
		t.Errorf("Authorize = %v, want ErrSiteNotFound as is", err)
	}
}

func TestSiteService_Errors_AreWrapped(t *testing.T) {
	cases := []struct {
		name        string
		breakStep   func(f fixture, cause error)
		call        func(s *SiteService) error
		wantMessage string
	}{
		{name: "add membership", breakStep: func(setup fixture, cause error) { setup.members.err = cause }, call: add, wantMessage: "find membership: x"},
		{name: "count", breakStep: func(setup fixture, cause error) { setup.sites.countErr = cause }, call: add, wantMessage: "count sites: x"},
		{name: "create", breakStep: func(setup fixture, cause error) { setup.sites.createErr = cause }, call: add, wantMessage: "create site: x"},
		{name: "memberships", breakStep: func(setup fixture, cause error) { setup.members.err = cause }, call: list, wantMessage: "list memberships: x"},
		{name: "list", breakStep: func(setup fixture, cause error) { setup.sites.listErr = cause }, call: list, wantMessage: "list sites: x"},
		{name: "find", breakStep: func(setup fixture, cause error) { setup.sites.findErr = cause }, call: find, wantMessage: "find site: x"},
		{name: "find membership", breakStep: func(setup fixture, cause error) { setup.members.err = cause }, call: find, wantMessage: "find membership: x"},
		{name: "delete", breakStep: func(setup fixture, cause error) { setup.sites.deleteErr = cause }, call: remove, wantMessage: "delete site: x"},
		{name: "authorize find", breakStep: func(setup fixture, cause error) { setup.sites.findErr = cause }, call: authorizeUser, wantMessage: "find site: x"},
		{name: "authorize membership", breakStep: func(setup fixture, cause error) { setup.members.err = cause }, call: authorizeUser, wantMessage: "find membership: x"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newFixture()
			cause := errors.New("x")
			testCase.breakStep(fixture, cause)

			err := testCase.call(fixture.service)

			if !errors.Is(err, cause) || err.Error() != testCase.wantMessage {
				t.Errorf("error = %v, want %q", err, testCase.wantMessage)
			}
		})
	}
}

func add(service *SiteService) error {
	_, err := addExample(service)
	return err
}

func list(service *SiteService) error {
	_, err := service.List(context.Background(), "u1")
	return err
}

func find(service *SiteService) error {
	_, err := service.Find(context.Background(), "u1", "example.com")
	return err
}

func remove(service *SiteService) error {
	return service.Delete(context.Background(), SiteRemoval{ActorID: "u1", Domain: "example.com"})
}

func authorizeUser(service *SiteService) error {
	_, err := service.Authorize(context.Background(), site.UserPrincipal("u1"), "example.com")
	return err
}
