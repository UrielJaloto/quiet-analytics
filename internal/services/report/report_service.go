package report

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/report"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
)

type SiteAuthorizer interface {
	Authorize(ctx context.Context, p site.Principal, d site.Domain) (site.Site, error)
}

type StatsReader interface {
	Totals(ctx context.Context, q report.Query) (report.Totals, error)
	Timeseries(ctx context.Context, q report.Query) ([]report.Bucket, error)
	Breakdown(ctx context.Context, q report.Query, d report.Dimension, p report.Pagination) ([]report.Row, error)
	Visitors(ctx context.Context, siteID string, p report.Period) (int64, error)
}

type Clock interface {
	Now() time.Time
}

type Scope struct {
	Principal site.Principal
	Domain    string
	Period    report.PeriodQuery
	Filters   []string
}

type AggregateRequest struct {
	Scope   Scope
	Metrics string
}

type MetricResult struct {
	Name      string
	Value     int64
	Change    int64
	HasChange bool
}

type RealtimeRequest struct {
	Principal site.Principal
	Domain    string
}

type Point struct {
	Start     time.Time
	Visitors  int64
	Pageviews int64
}

type BreakdownRequest struct {
	Scope    Scope
	Property string
	Limit    string
	Page     string
}

type BreakdownRow struct {
	Value         string
	Visitors      int64
	Pageviews     int64
	BounceRate    int64
	HasBounceRate bool
}

type ReportService struct {
	sites SiteAuthorizer
	stats StatsReader
	clock Clock
}

func NewReportService(sites SiteAuthorizer, stats StatsReader, clock Clock) *ReportService {
	return &ReportService{sites: sites, stats: stats, clock: clock}
}

func (s *ReportService) Aggregate(ctx context.Context, in AggregateRequest) ([]MetricResult, error) {
	metrics, err := report.ParseMetrics(in.Metrics)
	if err != nil {
		return nil, err
	}
	query, err := s.prepare(ctx, in.Scope)
	if err != nil {
		return nil, err
	}
	current, err := s.stats.Totals(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("read totals: %w", err)
	}
	query.Period = query.Period.Previous()
	previous, err := s.stats.Totals(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("read previous totals: %w", err)
	}
	return compareTotals(metrics, current, previous), nil
}

func (s *ReportService) Realtime(ctx context.Context, in RealtimeRequest) (int64, error) {
	authorized, err := s.authorize(ctx, in.Principal, in.Domain)
	if err != nil {
		return 0, err
	}
	visitors, err := s.stats.Visitors(ctx, authorized.ID, report.RealtimePeriod(s.clock.Now()))
	if err != nil {
		return 0, fmt.Errorf("read realtime: %w", err)
	}
	return visitors, nil
}

func (s *ReportService) Timeseries(ctx context.Context, scope Scope) ([]Point, error) {
	query, err := s.prepare(ctx, scope)
	if err != nil {
		return nil, err
	}
	buckets, err := s.stats.Timeseries(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("read timeseries: %w", err)
	}
	filled := report.FillBuckets(query.Period, buckets)
	points := make([]Point, 0, len(filled))
	for _, bucket := range filled {
		points = append(points, Point{Start: bucket.Start, Visitors: bucket.Visitors, Pageviews: bucket.Pageviews})
	}
	return points, nil
}

func (s *ReportService) Breakdown(ctx context.Context, in BreakdownRequest) ([]BreakdownRow, error) {
	dimension, err := report.ParseDimension(in.Property)
	if err != nil {
		return nil, err
	}
	pagination, err := report.ParsePage(in.Limit, in.Page)
	if err != nil {
		return nil, err
	}
	query, err := s.prepare(ctx, in.Scope)
	if err != nil {
		return nil, err
	}
	rows, err := s.stats.Breakdown(ctx, query, dimension, pagination)
	if err != nil {
		return nil, fmt.Errorf("read breakdown: %w", err)
	}
	results := make([]BreakdownRow, 0, len(rows))
	for _, row := range rows {
		results = append(results, toBreakdownRow(row, dimension))
	}
	return results, nil
}

func (s *ReportService) prepare(ctx context.Context, scope Scope) (report.Query, error) {
	authorized, err := s.authorize(ctx, scope.Principal, scope.Domain)
	if err != nil {
		return report.Query{}, err
	}
	period, err := report.ParsePeriod(scope.Period, authorized.Timezone, s.clock.Now())
	if err != nil {
		return report.Query{}, err
	}
	filters, err := report.ParseFilters(scope.Filters)
	if err != nil {
		return report.Query{}, err
	}
	return report.Query{SiteID: authorized.ID, Timezone: authorized.Timezone, Period: period, Filters: filters}, nil
}

func (s *ReportService) authorize(ctx context.Context, principal site.Principal, domain string) (site.Site, error) {
	parsed, err := site.ParseDomain(domain)
	if err != nil {
		return site.Site{}, site.ErrSiteNotFound
	}
	authorized, err := s.sites.Authorize(ctx, principal, parsed)
	if errors.Is(err, site.ErrSiteNotFound) {
		return site.Site{}, err
	}
	if err != nil {
		return site.Site{}, fmt.Errorf("authorize: %w", err)
	}
	return authorized, nil
}

func toBreakdownRow(row report.Row, dimension report.Dimension) BreakdownRow {
	result := BreakdownRow{Value: row.Value, Visitors: row.Totals.Visitors, Pageviews: row.Totals.Pageviews}
	if dimension.HasBounceRate() {
		result.BounceRate = row.Totals.BounceRate()
		result.HasBounceRate = true
	}
	return result
}

func compareTotals(metrics []report.Metric, current, previous report.Totals) []MetricResult {
	results := make([]MetricResult, 0, len(metrics))
	for _, metric := range metrics {
		change, hasChange := report.Change(current.Value(metric), previous.Value(metric))
		results = append(results, MetricResult{Name: string(metric), Value: current.Value(metric), Change: change, HasChange: hasChange})
	}
	return results
}
