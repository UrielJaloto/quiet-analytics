package report

import (
	"context"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/report"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
)

type authCall struct {
	principal site.Principal
	domain    site.Domain
}

type authorizerStub struct {
	site site.Site
	err  error
	got  []authCall
}

func (a *authorizerStub) Authorize(_ context.Context, principal site.Principal, host site.Domain) (site.Site, error) {
	a.got = append(a.got, authCall{principal: principal, domain: host})
	if a.err != nil {
		return site.Site{}, a.err
	}
	return a.site, nil
}

type breakdownCall struct {
	dimension  report.Dimension
	pagination report.Pagination
}

type statsFake struct {
	totals        []report.Totals
	totalsErr     []error
	buckets       []report.Bucket
	timeseriesErr error
	rows          []report.Row
	breakdownErr  error
	visitors      int64
	visitorsErr   error
	queries       []report.Query
	breakdowns    []breakdownCall
	periods       []report.Period
	siteIDs       []string
}

func (f *statsFake) Totals(_ context.Context, query report.Query) (report.Totals, error) {
	call := len(f.queries)
	f.queries = append(f.queries, query)
	if call < len(f.totalsErr) && f.totalsErr[call] != nil {
		return report.Totals{}, f.totalsErr[call]
	}
	if call < len(f.totals) {
		return f.totals[call], nil
	}
	return report.Totals{}, nil
}

func (f *statsFake) Timeseries(_ context.Context, query report.Query) ([]report.Bucket, error) {
	f.queries = append(f.queries, query)
	return f.buckets, f.timeseriesErr
}

func (f *statsFake) Breakdown(_ context.Context, query report.Query, dimension report.Dimension, paging report.Pagination) ([]report.Row, error) {
	f.queries = append(f.queries, query)
	f.breakdowns = append(f.breakdowns, breakdownCall{dimension: dimension, pagination: paging})
	return f.rows, f.breakdownErr
}

func (f *statsFake) Visitors(_ context.Context, siteID string, period report.Period) (int64, error) {
	f.siteIDs = append(f.siteIDs, siteID)
	f.periods = append(f.periods, period)
	return f.visitors, f.visitorsErr
}

type clockStub struct {
	now time.Time
}

func (c clockStub) Now() time.Time {
	return c.now
}
