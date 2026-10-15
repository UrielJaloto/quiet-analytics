package statsapi

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	domainreport "github.com/UrielJaloto/quiet-analytics/internal/domain/report"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
	"github.com/UrielJaloto/quiet-analytics/internal/services/report"
)

var _ Reports = (*report.ReportService)(nil)

func TestAggregate_JSONOrder(t *testing.T) {
	spy := &reportsSpy{metrics: []report.MetricResult{{Name: "visits", Value: 4}, {Name: "visitors", Value: 3}}}

	response := authorized(spy, "/api/v1/stats/aggregate?site_id=example.com&metrics=visits,visitors")

	if body := response.Body.String(); response.Code != 200 || body != `{"results":{"visits":{"value":4},"visitors":{"value":3}}}` {
		t.Errorf("aggregate = %d %s", response.Code, body)
	}
	if spy.aggregate.Metrics != "visits,visitors" || spy.aggregate.Scope.Domain != "example.com" || spy.aggregate.Scope.Principal != site.TeamPrincipal("t1") {
		t.Errorf("request = %+v, want metrics, domain and the key's team", spy.aggregate)
	}
}

func TestAggregate_DefaultPeriod(t *testing.T) {
	spy := &reportsSpy{}

	authorized(spy, "/api/v1/stats/aggregate?site_id=example.com")

	if spy.aggregate.Scope.Period != (domainreport.PeriodQuery{Kind: "30d"}) {
		t.Errorf("period = %+v, want 30d", spy.aggregate.Scope.Period)
	}
}

func TestAggregate_PassesPeriodAndFilters(t *testing.T) {
	spy := &reportsSpy{}

	authorized(spy, "/api/v1/stats/aggregate?site_id=example.com&period=custom&date=2026-11-03&from=2026-11-01&to=2026-11-02&filter=source:Google&filter=page:/")

	scope := spy.aggregate.Scope
	if !slices.Equal(scope.Filters, []string{"source:Google", "page:/"}) {
		t.Errorf("filters = %v, want them in order", scope.Filters)
	}
	if scope.Period != (domainreport.PeriodQuery{Kind: "custom", Date: "2026-11-03", From: "2026-11-01", To: "2026-11-02"}) {
		t.Errorf("period = %+v", scope.Period)
	}
}

func TestTimeseries_DatesInZone(t *testing.T) {
	location, _ := time.LoadLocation("America/Sao_Paulo")
	spy := &reportsSpy{points: []report.Point{{Start: time.Date(2026, 11, 3, 14, 0, 0, 0, location), Visitors: 2, Pageviews: 5}}}

	response := authorized(spy, "/api/v1/stats/timeseries?site_id=example.com")

	if want := `{"results":[{"date":"2026-11-03T14:00:00-03:00","visitors":2,"pageviews":5}]}`; response.Body.String() != want {
		t.Errorf("timeseries = %s, want %s", response.Body.String(), want)
	}
}

func TestBreakdown_PropertyKeyAndBounce(t *testing.T) {
	spy := &reportsSpy{rows: []report.BreakdownRow{{Value: "Google", Visitors: 10, Pageviews: 30, BounceRate: 25, HasBounceRate: true}}}

	response := authorized(spy, "/api/v1/stats/breakdown?site_id=example.com&property=source&limit=5&page=2")

	if want := `{"results":[{"source":"Google","visitors":10,"pageviews":30,"bounce_rate":25}]}`; response.Body.String() != want {
		t.Errorf("breakdown = %s, want %s", response.Body.String(), want)
	}
	if spy.breakdown.Property != "source" || spy.breakdown.Limit != "5" || spy.breakdown.Page != "2" {
		t.Errorf("request = %+v", spy.breakdown)
	}
}

func TestBreakdown_PageNoBounce(t *testing.T) {
	spy := &reportsSpy{rows: []report.BreakdownRow{{Value: "/", Visitors: 1, Pageviews: 2}}}

	response := authorized(spy, "/api/v1/stats/breakdown?site_id=example.com&property=page")

	if strings.Contains(response.Body.String(), "bounce_rate") {
		t.Errorf("breakdown = %s, want no bounce_rate", response.Body.String())
	}
}

func TestBreakdown_Empty_Array(t *testing.T) {
	if body := authorized(&reportsSpy{}, "/api/v1/stats/breakdown?site_id=example.com&property=page").Body.String(); body != `{"results":[]}` {
		t.Errorf("breakdown = %s, want an empty array", body)
	}
}

func TestRealtime_Number(t *testing.T) {
	spy := &reportsSpy{visitors: 7}

	response := authorized(spy, "/api/v1/stats/realtime/visitors?site_id=example.com")

	if response.Body.String() != "7" || spy.realtime.Domain != "example.com" || spy.realtime.Principal != site.TeamPrincipal("t1") {
		t.Errorf("realtime = %s with %+v", response.Body.String(), spy.realtime)
	}
}

func TestErrors_Mapping(t *testing.T) {
	cases := []struct {
		err     error
		status  int
		message string
	}{
		{domainreport.ErrInvalidPeriod, 400, "invalid period"},
		{fmt.Errorf("parse: %w", domainreport.ErrInvalidFilter), 400, "invalid filter"},
		{domainreport.ErrInvalidMetric, 400, "invalid metric"},
		{domainreport.ErrInvalidProperty, 400, "invalid property"},
		{domainreport.ErrInvalidPagination, 400, "invalid limit or page"},
		{site.ErrSiteNotFound, 404, "site not found"},
		{errors.New("clickhouse secret detail"), 500, "internal error"},
	}
	for _, testCase := range cases {
		response := authorized(&reportsSpy{err: testCase.err}, "/api/v1/stats/aggregate?site_id=example.com")

		if response.Code != testCase.status || response.Body.String() != `{"error":"`+testCase.message+`"}` || response.Header().Get("Content-Type") != "application/json" {
			t.Errorf("%v: response = %d %s, want %d %s", testCase.err, response.Code, response.Body.String(), testCase.status, testCase.message)
		}
	}
}
