//go:build integration

package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
	siteservice "github.com/UrielJaloto/quiet-analytics/internal/services/site"
)

var (
	_ siteservice.SiteRepository = (*SiteRepository)(nil)
	_ interface {
		All(ctx context.Context) ([]site.Site, error)
	} = (*SiteRepository)(nil)
)

func createSite(t *testing.T, pool *pgxpool.Pool, teamID, domain string) site.Site {
	t.Helper()
	timezone, err := site.ParseTimezone("America/Sao_Paulo")
	if err != nil {
		t.Fatal(err)
	}
	created, err := NewSiteRepository(pool).Create(context.Background(), site.NewSite(teamID, site.Domain(domain), timezone))
	if err != nil {
		t.Fatalf("Create(%s) = %v", domain, err)
	}
	return created
}

func siteDomains(sites []site.Site) string {
	domains := make([]string, 0, len(sites))
	for _, found := range sites {
		domains = append(domains, string(found.Domain))
	}
	return strings.Join(domains, ",")
}

func TestSite_CreateFindDelete(t *testing.T) {
	pool := newTestPool(t)
	sites := NewSiteRepository(pool)
	ctx := context.Background()
	created := createSite(t, pool, teamOf(t, pool, createUser(t, pool, "ana@example.com")), "example.com")

	found, err := sites.FindByDomain(ctx, "example.com")
	if err != nil || found.ID != created.ID || found.Timezone.Name() != "America/Sao_Paulo" || !found.CreatedAt.Equal(created.CreatedAt) {
		t.Fatalf("FindByDomain = %+v, %v; want %+v", found, err, created)
	}
	if err := sites.Delete(ctx, created.ID); err != nil {
		t.Fatalf("Delete = %v", err)
	}
	if _, err := sites.FindByDomain(ctx, "example.com"); !errors.Is(err, site.ErrSiteNotFound) {
		t.Errorf("FindByDomain(deleted) = %v, want ErrSiteNotFound", err)
	}
	if err := sites.Delete(ctx, created.ID); !errors.Is(err, site.ErrSiteNotFound) {
		t.Errorf("second Delete = %v, want ErrSiteNotFound", err)
	}
}

func TestSite_DomainTaken(t *testing.T) {
	pool := newTestPool(t)
	createSite(t, pool, teamOf(t, pool, createUser(t, pool, "ana@example.com")), "example.com")
	timezone, _ := site.ParseTimezone("UTC")
	other := site.NewSite(teamOf(t, pool, createUser(t, pool, "bob@example.com")), "example.com", timezone)

	_, err := NewSiteRepository(pool).Create(context.Background(), other)

	if !errors.Is(err, site.ErrDomainTaken) {
		t.Errorf("Create = %v, want ErrDomainTaken", err)
	}
}

func TestSite_CountAndList(t *testing.T) {
	pool := newTestPool(t)
	sites := NewSiteRepository(pool)
	ctx := context.Background()
	teamA := teamOf(t, pool, createUser(t, pool, "ana@example.com"))
	teamB := teamOf(t, pool, createUser(t, pool, "bob@example.com"))
	for _, domain := range []string{"c.example.com", "a.example.com", "d.example.com"} {
		createSite(t, pool, teamA, domain)
	}
	createSite(t, pool, teamB, "b.example.com")

	if count, err := sites.CountTeamSites(ctx, teamA); count != 3 || err != nil {
		t.Errorf("CountForTeam = %d, %v; want 3, nil", count, err)
	}
	listed, err := sites.ListTeamSites(ctx, []string{teamA, teamB})
	if want := "a.example.com,b.example.com,c.example.com,d.example.com"; err != nil || siteDomains(listed) != want {
		t.Errorf("ListForTeams = %s, %v; want %s", siteDomains(listed), err, want)
	}
	empty, err := sites.ListTeamSites(ctx, []string{})
	if empty == nil || len(empty) != 0 || err != nil {
		t.Errorf("ListTeamSites(none) = %#v, %v; want an empty non-nil slice", empty, err)
	}
}

func TestSite_All(t *testing.T) {
	pool := newTestPool(t)
	teamID := teamOf(t, pool, createUser(t, pool, "ana@example.com"))
	for _, domain := range []string{"a.example.com", "b.example.com", "c.example.com", "d.example.com"} {
		createSite(t, pool, teamID, domain)
	}

	all, err := NewSiteRepository(pool).All(context.Background())

	if err != nil || len(all) != 4 {
		t.Errorf("All = %d sites, %v; want 4", len(all), err)
	}
}

func TestSite_InvalidStoredTimezone(t *testing.T) {
	pool := newTestPool(t)
	created := createSite(t, pool, teamOf(t, pool, createUser(t, pool, "ana@example.com")), "example.com")
	if _, err := pool.Exec(context.Background(), `UPDATE sites SET timezone = 'Mars/Base' WHERE id = $1`, created.ID); err != nil {
		t.Fatal(err)
	}

	_, err := NewSiteRepository(pool).FindByDomain(context.Background(), "example.com")

	if err == nil || !strings.Contains(err.Error(), "read site timezone") || !errors.Is(err, site.ErrInvalidTimezone) {
		t.Errorf("FindByDomain = %v, want a read site timezone error", err)
	}
}
