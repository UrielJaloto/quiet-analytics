package dashboard

import (
	"context"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	domainreport "github.com/UrielJaloto/quiet-analytics/internal/domain/report"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
	"github.com/UrielJaloto/quiet-analytics/internal/services/report"
)

const (
	reportPage      = "report.html"
	defaultPeriod   = "7d"
	breakdownLimit  = "10"
	filterParameter = "filter"
	periodParameter = "period"
	noChange        = "-"
)

type Reports interface {
	Aggregate(ctx context.Context, in report.AggregateRequest) ([]report.MetricResult, error)
	Timeseries(ctx context.Context, sc report.Scope) ([]report.Point, error)
	Breakdown(ctx context.Context, in report.BreakdownRequest) ([]report.BreakdownRow, error)
	Realtime(ctx context.Context, in report.RealtimeRequest) (int64, error)
}

var reportMessages = formMessages{
	{domainreport.ErrInvalidPeriod, "invalid period"},
	{domainreport.ErrInvalidFilter, "invalid filter"},
}

const secondsPerMinute = 60

type tableSource struct {
	dimension domainreport.Dimension
	title     string
}

var reportTables = []tableSource{
	{domainreport.Page, "Top pages"},
	{domainreport.EntryPage, "Entry pages"},
	{domainreport.SourceDimension, "Sources"},
	{domainreport.Country, "Countries"},
	{domainreport.Browser, "Browsers"},
	{domainreport.OS, "Operating systems"},
	{domainreport.DeviceDimension, "Devices"},
	{domainreport.EventDimension, "Events"},
}

var metricLabels = map[string]string{
	string(domainreport.Visitors):      "Unique visitors",
	string(domainreport.Pageviews):     "Pageviews",
	string(domainreport.Visits):        "Visits",
	string(domainreport.BounceRate):    "Bounce rate",
	string(domainreport.VisitDuration): "Visit duration",
	string(domainreport.Events):        "Events",
}

var periodChoices = []struct{ kind, label string }{
	{"day", "Today"},
	{"7d", "Last 7 days"},
	{"30d", "Last 30 days"},
	{"month", "This month"},
}

type card struct {
	Label  string
	Value  string
	Change string
}

type tableRow struct {
	Value    string
	Visitors int64
	Link     string
}

type table struct {
	Title string
	Rows  []tableRow
}

type link struct {
	Label  string
	Link   string
	Active bool
}

type reportView struct {
	Domain   string
	Realtime int64
	Cards    []card
	Chart    template.HTML
	Tables   []table
	Chips    []link
	Periods  []link
	From     string
	To       string
	HasData  bool
}

type ReportController struct {
	*Dashboard
}

func (c *ReportController) Show(writer http.ResponseWriter, request *http.Request) {
	query := request.URL.Query()
	scope := c.parseScope(request)
	view := reportView{Domain: scope.Domain, Chips: filterChips(query), Periods: periodLinks(query, scope.Period.Kind), From: query.Get("from"), To: query.Get("to")}
	if err := c.loadReport(request.Context(), scope, query, &view); err != nil {
		c.presentFormError(writer, request, formFailure{page: reportPage, data: view, messages: reportMessages, err: err})
		return
	}
	view.HasData = true
	c.render(writer, request, page{name: reportPage, status: http.StatusOK, data: view})
}

func (c *ReportController) parseScope(request *http.Request) report.Scope {
	viewer, _ := viewerFrom(request.Context())
	query := request.URL.Query()
	period := domainreport.PeriodQuery{Kind: query.Get(periodParameter), Date: query.Get("date"), From: query.Get("from"), To: query.Get("to")}
	if period.Kind == "" {
		period.Kind = defaultPeriod
	}
	return report.Scope{Principal: site.UserPrincipal(viewer.UserID), Domain: request.PathValue("domain"), Period: period, Filters: query[filterParameter]}
}

func (c *ReportController) loadReport(ctx context.Context, scope report.Scope, query url.Values, view *reportView) error {
	metrics, err := c.dependencies.Workspace.Reports.Aggregate(ctx, report.AggregateRequest{Scope: scope})
	if err != nil {
		return err
	}
	realtime, err := c.dependencies.Workspace.Reports.Realtime(ctx, report.RealtimeRequest{Principal: scope.Principal, Domain: scope.Domain})
	if err != nil {
		return err
	}
	points, err := c.dependencies.Workspace.Reports.Timeseries(ctx, scope)
	if err != nil {
		return err
	}
	interval := string(domainreport.IntervalDay)
	if scope.Period.Kind == string(domainreport.Day) {
		interval = string(domainreport.Hour)
	}
	view.Realtime, view.Cards, view.Chart = realtime, buildCards(metrics), LineChart(points, interval)
	for _, specification := range reportTables {
		rows, err := c.dependencies.Workspace.Reports.Breakdown(ctx, report.BreakdownRequest{Scope: scope, Property: string(specification.dimension), Limit: breakdownLimit})
		if err != nil {
			return err
		}
		view.Tables = append(view.Tables, specification.buildTable(rows, query))
	}
	return nil
}

func buildCards(metrics []report.MetricResult) []card {
	cards := make([]card, len(metrics))
	for item, metric := range metrics {
		cards[item] = card{Label: metricLabels[metric.Name], Value: metricValue(metric), Change: formatChange(metric)}
	}
	return cards
}

func metricValue(metric report.MetricResult) string {
	switch metric.Name {
	case domainreport.BounceRate:
		return strconv.FormatInt(metric.Value, 10) + "%"
	case domainreport.VisitDuration:
		return formatDuration(metric.Value)
	default:
		return strconv.FormatInt(metric.Value, 10)
	}
}

func formatChange(metric report.MetricResult) string {
	if !metric.HasChange {
		return noChange
	}
	if metric.Change > 0 {
		return fmt.Sprintf("+%d%%", metric.Change)
	}
	return fmt.Sprintf("%d%%", metric.Change)
}

func formatDuration(seconds int64) string {
	if seconds < secondsPerMinute {
		return fmt.Sprintf("%ds", seconds)
	}
	return fmt.Sprintf("%dm %02ds", seconds/secondsPerMinute, seconds%secondsPerMinute)
}

func (s tableSource) buildTable(rows []report.BreakdownRow, query url.Values) table {
	built := table{Title: s.title, Rows: make([]tableRow, len(rows))}
	for index, row := range rows {
		built.Rows[index] = tableRow{Value: row.Value, Visitors: row.Visitors, Link: buildLink(query, string(s.dimension)+":"+row.Value)}
	}
	return built
}

func filterChips(query url.Values) []link {
	chips := make([]link, 0, len(query[filterParameter]))
	for _, filter := range query[filterParameter] {
		chips = append(chips, link{Label: filter, Link: linkWithout(query, filter)})
	}
	return chips
}

func periodLinks(query url.Values, active string) []link {
	links := make([]link, len(periodChoices))
	for index, choice := range periodChoices {
		next := url.Values{filterParameter: query[filterParameter], periodParameter: {choice.kind}}
		links[index] = link{Label: choice.label, Link: "?" + next.Encode(), Active: choice.kind == active}
	}
	return links
}

func buildLink(values url.Values, add ...string) string {
	next := cloneValues(values)
	next[filterParameter] = append(next[filterParameter], add...)
	return "?" + next.Encode()
}

func linkWithout(values url.Values, filter string) string {
	next := cloneValues(values)
	next[filterParameter] = slices.DeleteFunc(next[filterParameter], func(text string) bool { return text == filter })
	return "?" + next.Encode()
}

func cloneValues(form url.Values) url.Values {
	next := make(url.Values, len(form))
	for key, values := range form {
		next[key] = slices.Clone(values)
	}
	return next
}
