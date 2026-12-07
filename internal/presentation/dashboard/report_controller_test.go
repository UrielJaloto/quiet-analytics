package dashboard

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	domainreport "github.com/UrielJaloto/quiet-analytics/internal/domain/report"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
	"github.com/UrielJaloto/quiet-analytics/internal/services/report"
)

type reportsStub struct {
	failOn     string
	err        error
	scopes     []report.Scope
	properties []string
}

func (r *reportsStub) fail(call string) error {
	if r.failOn == call {
		return r.err
	}
	return nil
}

func (r *reportsStub) Aggregate(_ context.Context, in report.AggregateRequest) ([]report.MetricResult, error) {
	r.scopes = append(r.scopes, in.Scope)
	return []report.MetricResult{
		{Name: "visitors", Value: 1234, Change: 12, HasChange: true},
		{Name: "pageviews", Value: 5678, Change: -5, HasChange: true},
		{Name: "visits", Value: 2345, Change: 0, HasChange: true},
		{Name: "bounce_rate", Value: 25},
		{Name: "visit_duration", Value: 65},
	}, r.fail("aggregate")
}

func (r *reportsStub) Timeseries(_ context.Context, scope report.Scope) ([]report.Point, error) {
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	return []report.Point{{Start: start, Visitors: 3}, {Start: start.AddDate(0, 0, 1), Visitors: 7}}, r.fail("timeseries")
}

func (r *reportsStub) Breakdown(_ context.Context, in report.BreakdownRequest) ([]report.BreakdownRow, error) {
	r.properties = append(r.properties, in.Property)
	if in.Property == "country" {
		return []report.BreakdownRow{{Value: "BR", Visitors: 40}}, r.fail(in.Property)
	}
	return nil, r.fail(in.Property)
}

func (r *reportsStub) Realtime(context.Context, report.RealtimeRequest) (int64, error) {
	return 42, r.fail("realtime")
}

func reportHandler(reports *reportsStub) http.Handler {
	dependencies := signedInDependencies()
	dependencies.Workspace.Reports = reports
	return newTestHandler(dependencies)
}

func TestReport_RendersCardsAndTables(t *testing.T) {
	reports := &reportsStub{}

	response := getPage(reportHandler(reports), "/example.com", true)

	body := response.Body.String()
	for _, want := range []string{"1234", "5678", "2345", "25%", "1m 05s", "42 current visitors", "Top pages", "Entry pages", "Sources", "Countries", "Browsers", "Operating systems", "Devices", "Events", "<svg"} {
		if !strings.Contains(body, want) {
			t.Errorf("report page lacks %q", want)
		}
	}
	if response.Code != http.StatusOK || len(reports.properties) != 8 {
		t.Errorf("status %d, breakdowns %v", response.Code, reports.properties)
	}
}

func TestReport_Change_Formatting(t *testing.T) {
	cases := []struct {
		change    int64
		hasChange bool
		want      string
	}{{12, true, "+12%"}, {1, true, "+1%"}, {-5, true, "-5%"}, {0, true, "0%"}, {30, false, "-"}}
	for _, testCase := range cases {
		metric := report.MetricResult{Change: testCase.change, HasChange: testCase.hasChange}
		if got := formatChange(metric); got != testCase.want {
			t.Errorf("formatChange(%d, %v) = %q, want %q", testCase.change, testCase.hasChange, got, testCase.want)
		}
	}
}

func TestReport_Duration_Formatting(t *testing.T) {
	for seconds, want := range map[int64]string{45: "45s", 59: "59s", 60: "1m 00s", 65: "1m 05s", 3725: "62m 05s"} {
		if got := formatDuration(seconds); got != want {
			t.Errorf("formatDuration(%d) = %q, want %q", seconds, got, want)
		}
	}
}

func TestReport_FilterLinksAndChips(t *testing.T) {
	body := getPage(reportHandler(&reportsStub{}), "/example.com?filter=source:Google", true).Body.String()

	if !strings.Contains(body, `href="?filter=source%3AGoogle&amp;filter=country%3ABR"`) {
		t.Errorf("row link lacks both filters: %s", body)
	}
	if !strings.Contains(body, `class="chip" href="?"`) {
		t.Errorf("chip must link to the page without its filter: %s", body)
	}
}

func TestReport_PeriodLinksKeepFilters(t *testing.T) {
	body := getPage(reportHandler(&reportsStub{}), "/example.com?filter=source:Google&period=30d", true).Body.String()

	if !strings.Contains(body, `href="?filter=source%3AGoogle&amp;period=day"`) || !strings.Contains(body, `class="active">Last 30 days`) {
		t.Errorf("period links = %s", body)
	}
}

func TestReport_DefaultPeriod(t *testing.T) {
	reports := &reportsStub{}

	getPage(reportHandler(reports), "/example.com", true)

	want := report.Scope{Principal: site.UserPrincipal(testViewer.UserID), Domain: "example.com", Period: domainreport.PeriodQuery{Kind: "7d"}}
	if len(reports.scopes) != 1 || reports.scopes[0].Period != want.Period || reports.scopes[0].Principal != want.Principal || reports.scopes[0].Domain != want.Domain {
		t.Errorf("scopes = %+v, want %+v", reports.scopes, want)
	}
}

func TestReport_HourlyLabelsForToday(t *testing.T) {
	if body := getPage(reportHandler(&reportsStub{}), "/example.com?period=day", true).Body.String(); !strings.Contains(body, ">00:00</text>") {
		t.Errorf("today must label the chart by hour: %s", body)
	}
}

func TestReport_InvalidPeriod_422(t *testing.T) {
	for err, message := range map[error]string{domainreport.ErrInvalidPeriod: "invalid period", domainreport.ErrInvalidFilter: "invalid filter"} {
		response := getPage(reportHandler(&reportsStub{failOn: "aggregate", err: err}), "/example.com?period=week", true)

		body := response.Body.String()
		if response.Code != http.StatusUnprocessableEntity || !strings.Contains(body, message) || strings.Contains(body, "<svg") {
			t.Errorf("%v: %d %s", err, response.Code, body)
		}
	}
}

func TestReport_NotFound(t *testing.T) {
	if response := getPage(reportHandler(&reportsStub{failOn: "aggregate", err: site.ErrSiteNotFound}), "/example.com", true); response.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", response.Code)
	}
}

func TestReport_ServiceError_500(t *testing.T) {
	for _, call := range []string{"aggregate", "realtime", "timeseries", "page", "entry_page", "source", "country", "browser", "os", "device", "event"} {
		response := getPage(reportHandler(&reportsStub{failOn: call, err: errUnexpected}), "/example.com", true)

		if response.Code != http.StatusInternalServerError {
			t.Errorf("%s: status %d, want 500", call, response.Code)
		}
	}
}

func TestReport_Anonymous_RedirectsToLogin(t *testing.T) {
	response := getPage(reportHandler(&reportsStub{}), "/example.com?"+url.Values{"period": {"day"}}.Encode(), false)

	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/login" {
		t.Errorf("anonymous report = %d %v", response.Code, response.Header())
	}
}
