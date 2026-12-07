package site

import (
	"context"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
)

type sitesFake struct {
	byDomain  map[site.Domain]site.Site
	listed    []site.Site
	count     int64
	countErr  error
	createErr error
	listErr   error
	findErr   error
	deleteErr error
	order     *[]string
	created   []site.Site
	deleted   []string
	listedFor [][]string
}

func (f *sitesFake) CountTeamSites(_ context.Context, _ string) (int64, error) {
	return f.count, f.countErr
}

func (f *sitesFake) Create(_ context.Context, saved site.Site) (site.Site, error) {
	f.created = append(f.created, saved)
	if f.createErr != nil {
		return site.Site{}, f.createErr
	}
	saved.ID = "s1"
	return saved, nil
}

func (f *sitesFake) ListTeamSites(_ context.Context, teamIDs []string) ([]site.Site, error) {
	f.listedFor = append(f.listedFor, teamIDs)
	return f.listed, f.listErr
}

func (f *sitesFake) FindByDomain(_ context.Context, domain site.Domain) (site.Site, error) {
	if f.findErr != nil {
		return site.Site{}, f.findErr
	}
	found, ok := f.byDomain[domain]
	if !ok {
		return site.Site{}, site.ErrSiteNotFound
	}
	return found, nil
}

func (f *sitesFake) Delete(_ context.Context, id string) error {
	*f.order = append(*f.order, "delete "+id)
	f.deleted = append(f.deleted, id)
	return f.deleteErr
}

type membersStub struct {
	byTeam      map[string]team.Membership
	memberships []team.Membership
	err         error
	reads       int
}

func (s *membersStub) Membership(_ context.Context, teamID string, _ string) (team.Membership, error) {
	s.reads++
	if s.err != nil {
		return team.Membership{}, s.err
	}
	membership, ok := s.byTeam[teamID]
	if !ok {
		return team.Membership{}, team.ErrTeamNotFound
	}
	return membership, nil
}

func (s *membersStub) Memberships(_ context.Context, _ string) ([]team.Membership, error) {
	return s.memberships, s.err
}

type eraserSpy struct {
	err    error
	erased []string
	order  *[]string
}

func (e *eraserSpy) EraseSite(_ context.Context, siteID string) error {
	*e.order = append(*e.order, "erase "+siteID)
	e.erased = append(e.erased, siteID)
	return e.err
}
