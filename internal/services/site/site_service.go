package site

import (
	"context"
	"errors"
	"fmt"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
)

type SiteRepository interface {
	CountTeamSites(ctx context.Context, teamID string) (int64, error)
	Create(ctx context.Context, s site.Site) (site.Site, error)
	ListTeamSites(ctx context.Context, teamIDs []string) ([]site.Site, error)
	FindByDomain(ctx context.Context, d site.Domain) (site.Site, error)
	Delete(ctx context.Context, id string) error
}

type MembershipReader interface {
	Membership(ctx context.Context, teamID string, userID string) (team.Membership, error)
	Memberships(ctx context.Context, userID string) ([]team.Membership, error)
}

type EventEraser interface {
	EraseSite(ctx context.Context, siteID string) error
}

type NewSite struct {
	ActorID  string
	TeamID   string
	Domain   string
	Timezone string
}

type SiteRemoval struct {
	ActorID string
	Domain  string
}

type SiteView struct {
	ID        string
	TeamID    string
	TeamName  string
	Domain    string
	Timezone  string
	Role      string
	CanManage bool
}

type SiteService struct {
	sites   SiteRepository
	members MembershipReader
	events  EventEraser
}

func NewSiteService(sites SiteRepository, members MembershipReader, events EventEraser) *SiteService {
	return &SiteService{sites: sites, members: members, events: events}
}

func (s *SiteService) Add(ctx context.Context, in NewSite) (SiteView, error) {
	domain, err := site.ParseDomain(in.Domain)
	if err != nil {
		return SiteView{}, err
	}
	timezone, err := site.ParseTimezone(in.Timezone)
	if err != nil {
		return SiteView{}, err
	}
	membership, err := s.adminMembership(ctx, in.TeamID, in.ActorID)
	if err != nil {
		return SiteView{}, err
	}
	if err := s.ensureSiteCapacity(ctx, in.TeamID); err != nil {
		return SiteView{}, err
	}
	created, err := s.sites.Create(ctx, site.NewSite(in.TeamID, domain, timezone))
	if err != nil {
		return SiteView{}, fmt.Errorf("create site: %w", err)
	}
	return toView(created, membership), nil
}

func (s *SiteService) List(ctx context.Context, actorID string) ([]SiteView, error) {
	memberships, err := s.members.Memberships(ctx, actorID)
	if err != nil {
		return nil, fmt.Errorf("list memberships: %w", err)
	}
	byTeam := make(map[string]team.Membership, len(memberships))
	teamIDs := make([]string, 0, len(memberships))
	for _, membership := range memberships {
		byTeam[membership.TeamID] = membership
		teamIDs = append(teamIDs, membership.TeamID)
	}
	sites, err := s.sites.ListTeamSites(ctx, teamIDs)
	if err != nil {
		return nil, fmt.Errorf("list sites: %w", err)
	}
	views := make([]SiteView, 0, len(sites))
	for _, found := range sites {
		views = append(views, toView(found, byTeam[found.TeamID]))
	}
	return views, nil
}

func (s *SiteService) Find(ctx context.Context, actorID, domain string) (SiteView, error) {
	found, membership, err := s.findMemberSite(ctx, actorID, domain)
	if err != nil {
		return SiteView{}, err
	}
	return toView(found, membership), nil
}

func (s *SiteService) Delete(ctx context.Context, in SiteRemoval) error {
	found, membership, err := s.findMemberSite(ctx, in.ActorID, in.Domain)
	if err != nil {
		return err
	}
	if !membership.Role.Manages() {
		return team.ErrAdminRequired
	}
	if err := s.events.EraseSite(ctx, found.ID); err != nil {
		return fmt.Errorf("erase events: %w", err)
	}
	if err := s.sites.Delete(ctx, found.ID); err != nil {
		return fmt.Errorf("delete site: %w", err)
	}
	return nil
}

func (s *SiteService) Authorize(ctx context.Context, principal site.Principal, domain site.Domain) (site.Site, error) {
	found, err := s.findByDomain(ctx, domain)
	if err != nil {
		return site.Site{}, err
	}
	if principal.Team() {
		return findTeamSite(found, principal.TeamID)
	}
	if _, err := s.siteMembership(ctx, found.TeamID, principal.UserID); err != nil {
		return site.Site{}, err
	}
	return found, nil
}

func (s *SiteService) adminMembership(ctx context.Context, teamID, actorID string) (team.Membership, error) {
	membership, err := s.members.Membership(ctx, teamID, actorID)
	if errors.Is(err, team.ErrTeamNotFound) {
		return team.Membership{}, err
	}
	if err != nil {
		return team.Membership{}, fmt.Errorf("find membership: %w", err)
	}
	if !membership.Role.Manages() {
		return team.Membership{}, team.ErrAdminRequired
	}
	return membership, nil
}

func (s *SiteService) ensureSiteCapacity(ctx context.Context, teamID string) error {
	count, err := s.sites.CountTeamSites(ctx, teamID)
	if err != nil {
		return fmt.Errorf("count sites: %w", err)
	}
	if count >= site.MaximumSitesPerTeam {
		return site.ErrSiteLimit
	}
	return nil
}

func (s *SiteService) findMemberSite(ctx context.Context, actorID, domain string) (site.Site, team.Membership, error) {
	parsed, err := site.ParseDomain(domain)
	if err != nil {
		return site.Site{}, team.Membership{}, site.ErrSiteNotFound
	}
	found, err := s.findByDomain(ctx, parsed)
	if err != nil {
		return site.Site{}, team.Membership{}, err
	}
	membership, err := s.siteMembership(ctx, found.TeamID, actorID)
	if err != nil {
		return site.Site{}, team.Membership{}, err
	}
	return found, membership, nil
}

func (s *SiteService) findByDomain(ctx context.Context, domain site.Domain) (site.Site, error) {
	found, err := s.sites.FindByDomain(ctx, domain)
	if errors.Is(err, site.ErrSiteNotFound) {
		return site.Site{}, err
	}
	if err != nil {
		return site.Site{}, fmt.Errorf("find site: %w", err)
	}
	return found, nil
}

func (s *SiteService) siteMembership(ctx context.Context, teamID, userID string) (team.Membership, error) {
	membership, err := s.members.Membership(ctx, teamID, userID)
	if errors.Is(err, team.ErrTeamNotFound) {
		return team.Membership{}, site.ErrSiteNotFound
	}
	if err != nil {
		return team.Membership{}, fmt.Errorf("find membership: %w", err)
	}
	return membership, nil
}

func findTeamSite(found site.Site, teamID string) (site.Site, error) {
	if found.TeamID != teamID {
		return site.Site{}, site.ErrSiteNotFound
	}
	return found, nil
}

func toView(saved site.Site, membership team.Membership) SiteView {
	return SiteView{
		ID:        saved.ID,
		TeamID:    saved.TeamID,
		TeamName:  string(membership.TeamName),
		Domain:    string(saved.Domain),
		Timezone:  saved.Timezone.Name(),
		Role:      string(membership.Role),
		CanManage: membership.Role.Manages(),
	}
}
