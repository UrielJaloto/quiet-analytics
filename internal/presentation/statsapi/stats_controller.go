package statsapi

import (
	"context"
	"log/slog"
	"net/http"

	domainreport "github.com/UrielJaloto/quiet-analytics/internal/domain/report"
	"github.com/UrielJaloto/quiet-analytics/internal/services/report"
)

const defaultPeriod = "30d"

type Reports interface {
	Aggregate(ctx context.Context, in report.AggregateRequest) ([]report.MetricResult, error)
	Timeseries(ctx context.Context, sc report.Scope) ([]report.Point, error)
	Breakdown(ctx context.Context, in report.BreakdownRequest) ([]report.BreakdownRow, error)
	Realtime(ctx context.Context, in report.RealtimeRequest) (int64, error)
}

type StatsController struct {
	reports Reports
	log     *slog.Logger
}

func NewStatsController(reader Reports, log *slog.Logger) *StatsController {
	return &StatsController{reports: reader, log: log}
}

func (c *StatsController) Aggregate(writer http.ResponseWriter, request *http.Request) {
	metrics, err := c.reports.Aggregate(request.Context(), report.AggregateRequest{Scope: parseScope(request), Metrics: request.URL.Query().Get("metrics")})
	c.respond(writer, err, func() []byte { return aggregateBody(metrics) })
}

func (c *StatsController) Timeseries(writer http.ResponseWriter, request *http.Request) {
	points, err := c.reports.Timeseries(request.Context(), parseScope(request))
	c.respond(writer, err, func() []byte { return timeseriesBody(points) })
}

func (c *StatsController) Breakdown(writer http.ResponseWriter, request *http.Request) {
	query := request.URL.Query()
	in := report.BreakdownRequest{Scope: parseScope(request), Property: query.Get("property"), Limit: query.Get("limit"), Page: query.Get("page")}
	rows, err := c.reports.Breakdown(request.Context(), in)
	c.respond(writer, err, func() []byte { return breakdownBody(in.Property, rows) })
}

func (c *StatsController) Realtime(writer http.ResponseWriter, request *http.Request) {
	in := report.RealtimeRequest{Principal: teamPrincipal(request), Domain: request.URL.Query().Get("site_id")}
	visitors, err := c.reports.Realtime(request.Context(), in)
	c.respond(writer, err, func() []byte { return number(visitors) })
}

func (c *StatsController) respond(writer http.ResponseWriter, err error, body func() []byte) {
	if err != nil {
		presentError(writer, c.log, err)
		return
	}
	writeJSON(writer, http.StatusOK, body())
}

func parseScope(request *http.Request) report.Scope {
	query := request.URL.Query()
	period := domainreport.PeriodQuery{Kind: query.Get("period"), Date: query.Get("date"), From: query.Get("from"), To: query.Get("to")}
	if period.Kind == "" {
		period.Kind = defaultPeriod
	}
	return report.Scope{Principal: teamPrincipal(request), Domain: query.Get("site_id"), Period: period, Filters: query["filter"]}
}
