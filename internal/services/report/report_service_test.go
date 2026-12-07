package report

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/report"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
)

var (
	saoPaulo    = mustTimezone("America/Sao_Paulo")
	paulistaNow = time.Date(2026, 11, 3, 14, 30, 0, 0, saoPaulo.Location())
	exampleSite = site.Site{ID: "s1", TeamID: "t1", Domain: "example.com", Timezone: saoPaulo}
	firstReader = site.UserPrincipal("u1")
)

func mustTimezone(name string) site.Timezone {
	timezone, err := site.ParseTimezone(name)
	if err != nil {
		panic(err)
	}
	return timezone
}

func localDate(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, saoPaulo.Location())
}

type fixture struct {
	sites   *authorizerStub
	stats   *statsFake
	service *ReportService
}

func newFixture() fixture {
	setup := fixture{sites: &authorizerStub{site: exampleSite}, stats: &statsFake{}}
	setup.service = NewReportService(setup.sites, setup.stats, clockStub{now: paulistaNow})
	return setup
}

func scope(period string, filters ...string) Scope {
	return Scope{Principal: firstReader, Domain: "example.com", Period: report.PeriodQuery{Kind: period}, Filters: filters}
}

func TestAggregate_DefaultMetrics_WithChange(t *testing.T) {
	fixture := newFixture()
	fixture.stats.totals = []report.Totals{
		{Visitors: 150, Pageviews: 400, Visits: 200, Bounces: 50, DurationMilliseconds: 12000000},
		{Visitors: 100, Pageviews: 400, Visits: 0},
	}

	got, err := fixture.service.Aggregate(context.Background(), AggregateRequest{Scope: scope("7d")})

	want := []MetricResult{
		{Name: "visitors", Value: 150, Change: 50, HasChange: true},
		{Name: "pageviews", Value: 400, Change: 0, HasChange: true},
		{Name: "visits", Value: 200},
		{Name: "bounce_rate", Value: 25},
		{Name: "visit_duration", Value: 60},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Aggregate = %+v, %v; want %+v", got, err, want)
	}
}

func TestAggregate_QueriesCurrentThenPrevious(t *testing.T) {
	fixture := newFixture()

	_, err := fixture.service.Aggregate(context.Background(), AggregateRequest{Scope: scope("7d")})

	if err != nil || len(fixture.stats.queries) != 2 {
		t.Fatalf("Aggregate = %v, queries %d; want nil, 2", err, len(fixture.stats.queries))
	}
	wantRanges := [][2]time.Time{
		{localDate(2026, 10, 28), localDate(2026, 11, 4)},
		{localDate(2026, 10, 21), localDate(2026, 10, 28)},
	}
	for index, item := range fixture.stats.queries {
		isRange := item.Period.From.Equal(wantRanges[index][0]) && item.Period.To.Equal(wantRanges[index][1])
		if !isRange || item.SiteID != "s1" || item.Timezone.Name() != "America/Sao_Paulo" {
			t.Errorf("query %d = %+v, want s1 in America/Sao_Paulo over %v", index, item, wantRanges[index])
		}
	}
}

func TestAggregate_PassesFilters(t *testing.T) {
	fixture := newFixture()

	_, err := fixture.service.Aggregate(context.Background(), AggregateRequest{Scope: scope("7d", "source:Google", "page:/blog")})

	want := []report.Filter{{Dimension: report.SourceDimension, Value: "Google"}, {Dimension: report.Page, Value: "/blog"}}
	if err != nil || !slices.Equal(fixture.stats.queries[0].Filters, want) {
		t.Errorf("Aggregate = %v, filters %+v; want %+v", err, fixture.stats.queries[0].Filters, want)
	}
}

func TestAggregate_RequestedOrder(t *testing.T) {
	fixture := newFixture()

	got, err := fixture.service.Aggregate(context.Background(), AggregateRequest{Scope: scope("7d"), Metrics: "events,visitors"})

	if err != nil || len(got) != 2 || got[0].Name != "events" || got[1].Name != "visitors" {
		t.Errorf("Aggregate = %+v, %v; want names [events visitors]", got, err)
	}
}

func TestAggregate_InvalidMetric_ReturnsErr(t *testing.T) {
	fixture := newFixture()

	_, err := fixture.service.Aggregate(context.Background(), AggregateRequest{Scope: scope("7d"), Metrics: "cost"})

	if !errors.Is(err, report.ErrInvalidMetric) || len(fixture.sites.got) != 0 {
		t.Errorf("Aggregate = %v, authorized %d; want ErrInvalidMetric, 0", err, len(fixture.sites.got))
	}
}

func TestAggregate_InvalidDomain_ReturnsSiteNotFound(t *testing.T) {
	fixture := newFixture()
	request := AggregateRequest{Scope: scope("7d")}
	request.Scope.Domain = "x"

	_, err := fixture.service.Aggregate(context.Background(), request)

	if err != site.ErrSiteNotFound || len(fixture.sites.got) != 0 {
		t.Errorf("Aggregate = %v, authorized %d; want ErrSiteNotFound, 0", err, len(fixture.sites.got))
	}
}

func TestAggregate_NotAuthorized_ReturnsSiteNotFound(t *testing.T) {
	fixture := newFixture()
	fixture.sites.err = site.ErrSiteNotFound

	_, err := fixture.service.Aggregate(context.Background(), AggregateRequest{Scope: scope("7d")})

	if err != site.ErrSiteNotFound || len(fixture.stats.queries) != 0 {
		t.Errorf("Aggregate = %v, queries %d; want ErrSiteNotFound, 0", err, len(fixture.stats.queries))
	}
}

func TestAggregate_InvalidPeriod_ReturnsErr(t *testing.T) {
	fixture := newFixture()

	_, err := fixture.service.Aggregate(context.Background(), AggregateRequest{Scope: scope("week")})

	if !errors.Is(err, report.ErrInvalidPeriod) || len(fixture.stats.queries) != 0 {
		t.Errorf("Aggregate = %v, queries %d; want ErrInvalidPeriod, 0", err, len(fixture.stats.queries))
	}
}

func TestAggregate_InvalidFilter_ReturnsErr(t *testing.T) {
	fixture := newFixture()

	_, err := fixture.service.Aggregate(context.Background(), AggregateRequest{Scope: scope("7d", "city:Lisbon")})

	if !errors.Is(err, report.ErrInvalidFilter) || len(fixture.stats.queries) != 0 {
		t.Errorf("Aggregate = %v, queries %d; want ErrInvalidFilter, 0", err, len(fixture.stats.queries))
	}
}

func TestRealtime_ReturnsVisitors(t *testing.T) {
	fixture := newFixture()
	fixture.stats.visitors = 7

	got, err := fixture.service.Realtime(context.Background(), RealtimeRequest{Principal: firstReader, Domain: "example.com"})

	want := report.Period{Kind: report.Realtime, From: paulistaNow.Add(-5 * time.Minute), To: paulistaNow}
	if err != nil || got != 7 {
		t.Fatalf("Realtime = %d, %v; want 7, nil", got, err)
	}
	if !slices.Equal(fixture.stats.siteIDs, []string{"s1"}) || len(fixture.stats.periods) != 1 || fixture.stats.periods[0] != want {
		t.Errorf("read %v over %+v, want s1 over %+v", fixture.stats.siteIDs, fixture.stats.periods, want)
	}
}

func TestRealtime_TeamPrincipal_IsPassedThrough(t *testing.T) {
	fixture := newFixture()

	_, err := fixture.service.Realtime(context.Background(), RealtimeRequest{Principal: site.TeamPrincipal("t1"), Domain: "example.com"})

	want := []authCall{{principal: site.TeamPrincipal("t1"), domain: "example.com"}}
	if err != nil || !slices.Equal(fixture.sites.got, want) {
		t.Errorf("Realtime = %v, authorized %+v; want %+v", err, fixture.sites.got, want)
	}
}

func TestRealtime_NotAuthorized_ReturnsSiteNotFound(t *testing.T) {
	fixture := newFixture()
	fixture.sites.err = site.ErrSiteNotFound

	got, err := fixture.service.Realtime(context.Background(), RealtimeRequest{Principal: firstReader, Domain: "example.com"})

	if err != site.ErrSiteNotFound || got != 0 || len(fixture.stats.periods) != 0 {
		t.Errorf("Realtime = %d, %v, reads %d; want 0, ErrSiteNotFound, 0", got, err, len(fixture.stats.periods))
	}
}

func TestReportService_Errors_AreWrapped(t *testing.T) {
	cases := []struct {
		name        string
		breakStep   func(f fixture, cause error)
		call        func(s *ReportService) error
		wantMessage string
	}{
		{name: "authorize", breakStep: func(setup fixture, cause error) { setup.sites.err = cause }, call: aggregate, wantMessage: "authorize: x"},
		{name: "totals", breakStep: func(setup fixture, cause error) { setup.stats.totalsErr = []error{cause} }, call: aggregate, wantMessage: "read totals: x"},
		{name: "previous totals", breakStep: func(setup fixture, cause error) { setup.stats.totalsErr = []error{nil, cause} }, call: aggregate, wantMessage: "read previous totals: x"},
		{name: "realtime", breakStep: func(setup fixture, cause error) { setup.stats.visitorsErr = cause }, call: realtime, wantMessage: "read realtime: x"},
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

func aggregate(service *ReportService) error {
	_, err := service.Aggregate(context.Background(), AggregateRequest{Scope: scope("7d")})
	return err
}

func realtime(service *ReportService) error {
	_, err := service.Realtime(context.Background(), RealtimeRequest{Principal: firstReader, Domain: "example.com"})
	return err
}

func TestTimeseries_Day_FillsTwentyFourHours(t *testing.T) {
	fixture := newFixture()
	midnight := localDate(2026, 11, 3)
	fixture.stats.buckets = []report.Bucket{
		{Start: midnight.Add(10 * time.Hour), Visitors: 3, Pageviews: 5},
		{Start: midnight.Add(13 * time.Hour), Visitors: 1, Pageviews: 1},
	}

	got, err := fixture.service.Timeseries(context.Background(), scope("day"))

	if err != nil || len(got) != 24 {
		t.Fatalf("Timeseries = %d points, %v; want 24", len(got), err)
	}
	counts := map[int][2]int64{10: {3, 5}, 13: {1, 1}}
	for hour, point := range got {
		want := Point{Start: midnight.Add(time.Duration(hour) * time.Hour), Visitors: counts[hour][0], Pageviews: counts[hour][1]}
		if !point.Start.Equal(want.Start) || point.Visitors != want.Visitors || point.Pageviews != want.Pageviews {
			t.Errorf("point %d = %+v, want %+v", hour, point, want)
		}
	}
}

func TestTimeseries_30d_ThirtyDays(t *testing.T) {
	fixture := newFixture()

	got, err := fixture.service.Timeseries(context.Background(), scope("30d"))

	if err != nil || len(got) != 30 {
		t.Fatalf("Timeseries = %d points, %v; want 30", len(got), err)
	}
	first := localDate(2026, 10, 5)
	for day, point := range got {
		want := first.AddDate(0, 0, day)
		if !point.Start.Equal(want) || point.Visitors != 0 || point.Pageviews != 0 {
			t.Errorf("point %d = %+v, want zero at %s", day, point, want)
		}
	}
}

func TestTimeseries_InvalidPeriod_ReturnsErr(t *testing.T) {
	fixture := newFixture()

	got, err := fixture.service.Timeseries(context.Background(), scope("custom"))

	if !errors.Is(err, report.ErrInvalidPeriod) || got != nil || len(fixture.stats.queries) != 0 {
		t.Errorf("Timeseries = %v, %v, reads %d; want nil, ErrInvalidPeriod, 0", got, err, len(fixture.stats.queries))
	}
}

func TestTimeseries_ReaderFails_WrapsError(t *testing.T) {
	fixture := newFixture()
	cause := errors.New("x")
	fixture.stats.timeseriesErr = cause

	_, err := fixture.service.Timeseries(context.Background(), scope("day"))

	if !errors.Is(err, cause) || err.Error() != "read timeseries: x" {
		t.Errorf("Timeseries = %v, want read timeseries: x", err)
	}
}

func breakdown(property, limit, page string) BreakdownRequest {
	return BreakdownRequest{Scope: scope("7d"), Property: property, Limit: limit, Page: page}
}

func TestBreakdown_Source_HasBounceRate(t *testing.T) {
	fixture := newFixture()
	fixture.stats.rows = []report.Row{{Value: "Google", Totals: report.Totals{Visitors: 10, Pageviews: 30, Visits: 8, Bounces: 2}}}

	got, err := fixture.service.Breakdown(context.Background(), breakdown("source", "", ""))

	want := []BreakdownRow{{Value: "Google", Visitors: 10, Pageviews: 30, BounceRate: 25, HasBounceRate: true}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Breakdown = %+v, %v; want %+v", got, err, want)
	}
}

func TestBreakdown_Page_NoBounceRate(t *testing.T) {
	fixture := newFixture()
	fixture.stats.rows = []report.Row{{Value: "/blog", Totals: report.Totals{Visitors: 5, Pageviews: 9, Visits: 4, Bounces: 4}}}

	got, err := fixture.service.Breakdown(context.Background(), breakdown("page", "", ""))

	want := []BreakdownRow{{Value: "/blog", Visitors: 5, Pageviews: 9}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Breakdown = %+v, %v; want %+v", got, err, want)
	}
}

func TestBreakdown_PassesDimensionAndPage(t *testing.T) {
	fixture := newFixture()

	_, err := fixture.service.Breakdown(context.Background(), breakdown("country", "25", "3"))

	want := []breakdownCall{{dimension: report.Country, pagination: report.Pagination{Limit: 25, Number: 3}}}
	if err != nil || !slices.Equal(fixture.stats.breakdowns, want) {
		t.Errorf("Breakdown = %v, reader got %+v; want %+v", err, fixture.stats.breakdowns, want)
	}
}

func TestBreakdown_Defaults(t *testing.T) {
	fixture := newFixture()

	_, err := fixture.service.Breakdown(context.Background(), breakdown("page", "", ""))

	want := []breakdownCall{{dimension: report.Page, pagination: report.Pagination{Limit: 10, Number: 1}}}
	if err != nil || !slices.Equal(fixture.stats.breakdowns, want) {
		t.Errorf("Breakdown = %v, reader got %+v; want %+v", err, fixture.stats.breakdowns, want)
	}
}

func TestBreakdown_InvalidProperty_ReturnsErr(t *testing.T) {
	fixture := newFixture()

	_, err := fixture.service.Breakdown(context.Background(), breakdown("city", "", ""))

	if !errors.Is(err, report.ErrInvalidProperty) || len(fixture.sites.got) != 0 {
		t.Errorf("Breakdown = %v, authorized %d; want ErrInvalidProperty, 0", err, len(fixture.sites.got))
	}
}

func TestBreakdown_InvalidPage_ReturnsErr(t *testing.T) {
	fixture := newFixture()

	_, err := fixture.service.Breakdown(context.Background(), breakdown("page", "101", ""))

	if !errors.Is(err, report.ErrInvalidPagination) || len(fixture.sites.got) != 0 {
		t.Errorf("Breakdown = %v, authorized %d; want ErrInvalidPagination, 0", err, len(fixture.sites.got))
	}
}

func TestBreakdown_NotAuthorized_ReturnsSiteNotFound(t *testing.T) {
	fixture := newFixture()
	fixture.sites.err = site.ErrSiteNotFound

	_, err := fixture.service.Breakdown(context.Background(), breakdown("page", "", ""))

	if err != site.ErrSiteNotFound || len(fixture.stats.breakdowns) != 0 {
		t.Errorf("Breakdown = %v, reads %d; want ErrSiteNotFound, 0", err, len(fixture.stats.breakdowns))
	}
}

func TestBreakdown_Empty_ReturnsEmptySlice(t *testing.T) {
	fixture := newFixture()

	got, err := fixture.service.Breakdown(context.Background(), breakdown("page", "", ""))

	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("Breakdown = %#v, %v; want empty non-nil slice", got, err)
	}
}

func TestBreakdown_ReaderFails_WrapsError(t *testing.T) {
	fixture := newFixture()
	cause := errors.New("x")
	fixture.stats.breakdownErr = cause

	_, err := fixture.service.Breakdown(context.Background(), breakdown("page", "", ""))

	if !errors.Is(err, cause) || err.Error() != "read breakdown: x" {
		t.Errorf("Breakdown = %v, want read breakdown: x", err)
	}
}
