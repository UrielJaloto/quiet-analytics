package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
)

const (
	siteColumns          = `SELECT id, team_id, domain, timezone, created_at FROM sites`
	countSitesSQL        = `SELECT count(*) FROM sites WHERE team_id = $1`
	createSiteSQL        = `INSERT INTO sites (team_id, domain, timezone) VALUES ($1, $2, $3) RETURNING id, created_at`
	listSitesForTeamsSQL = siteColumns + ` WHERE team_id = ANY($1) ORDER BY domain`
	findSiteByDomainSQL  = siteColumns + ` WHERE domain = $1`
	listAllSitesSQL      = siteColumns + ` ORDER BY domain`
	deleteSiteSQL        = `DELETE FROM sites WHERE id = $1`
)

type SiteRepository struct {
	pool *pgxpool.Pool
}

func NewSiteRepository(pool *pgxpool.Pool) *SiteRepository {
	return &SiteRepository{pool: pool}
}

func (r *SiteRepository) CountTeamSites(ctx context.Context, teamID string) (int64, error) {
	var count int64
	if err := r.pool.QueryRow(ctx, countSitesSQL, teamID).Scan(&count); err != nil {
		return 0, fmt.Errorf("count sites: %w", err)
	}
	return count, nil
}

func (r *SiteRepository) Create(ctx context.Context, saved site.Site) (site.Site, error) {
	err := r.pool.QueryRow(ctx, createSiteSQL, saved.TeamID, string(saved.Domain), saved.Timezone.Name()).Scan(&saved.ID, &saved.CreatedAt)
	if isUniqueViolation(err) {
		return site.Site{}, site.ErrDomainTaken
	}
	if err != nil {
		return site.Site{}, fmt.Errorf("create site: %w", err)
	}
	saved.CreatedAt = saved.CreatedAt.UTC()
	return saved, nil
}

func (r *SiteRepository) ListTeamSites(ctx context.Context, teamIDs []string) ([]site.Site, error) {
	if len(teamIDs) == 0 {
		return []site.Site{}, nil
	}
	return r.listSites(ctx, listSitesForTeamsSQL, teamIDs)
}

func (r *SiteRepository) All(ctx context.Context) ([]site.Site, error) {
	return r.listSites(ctx, listAllSitesSQL)
}

func (r *SiteRepository) FindByDomain(ctx context.Context, domain site.Domain) (site.Site, error) {
	rows, _ := r.pool.Query(ctx, findSiteByDomainSQL, string(domain))
	found, err := pgx.CollectExactlyOneRow(rows, scanSite)
	if errors.Is(err, pgx.ErrNoRows) {
		return site.Site{}, site.ErrSiteNotFound
	}
	if err != nil {
		return site.Site{}, fmt.Errorf("find site: %w", err)
	}
	return found, nil
}

func (r *SiteRepository) Delete(ctx context.Context, id string) error {
	deleted, err := r.pool.Exec(ctx, deleteSiteSQL, id)
	if err != nil {
		return fmt.Errorf("delete site: %w", err)
	}
	if deleted.RowsAffected() == 0 {
		return site.ErrSiteNotFound
	}
	return nil
}

func (r *SiteRepository) listSites(ctx context.Context, query string, arguments ...any) ([]site.Site, error) {
	rows, _ := r.pool.Query(ctx, query, arguments...)
	sites, err := pgx.CollectRows(rows, scanSite)
	if err != nil {
		return nil, fmt.Errorf("list sites: %w", err)
	}
	return append([]site.Site{}, sites...), nil
}

func scanSite(row pgx.CollectableRow) (site.Site, error) {
	var found site.Site
	var domain, timezone string
	err := row.Scan(&found.ID, &found.TeamID, &domain, &timezone, &found.CreatedAt)
	if err == nil {
		found.Timezone, err = readTimezone(timezone)
	}
	found.Domain = site.Domain(domain)
	found.CreatedAt = found.CreatedAt.UTC()
	return found, err
}

func readTimezone(name string) (site.Timezone, error) {
	timezone, err := site.ParseTimezone(name)
	if err != nil {
		return site.Timezone{}, fmt.Errorf("read site timezone: %w", err)
	}
	return timezone, nil
}
