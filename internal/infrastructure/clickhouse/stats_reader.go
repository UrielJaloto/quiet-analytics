package clickhouse

import (
	"context"
	"fmt"
	"strings"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"go.opentelemetry.io/otel/trace"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/report"
)

const (
	periodClause = `site_id = ? AND timestamp >= fromUnixTimestamp64Milli(?, 'UTC') AND timestamp < fromUnixTimestamp64Milli(?, 'UTC')`
	totalsSQL    = `SELECT uniqExact(v), sum(pv), count(), sum(n - pv), countIf(pv = 1), sum(dateDiff('millisecond', f, l))
FROM (SELECT session_id, any(visitor_hash) AS v, countIf(name = 'pageview') AS pv, count() AS n, min(timestamp) AS f, max(timestamp) AS l
      FROM events FINAL WHERE %s GROUP BY session_id)`
	visitorsSQL = `SELECT uniqExact(visitor_hash) FROM events FINAL WHERE site_id = ? AND timestamp >= fromUnixTimestamp64Milli(?, 'UTC') AND timestamp <= fromUnixTimestamp64Milli(?, 'UTC')`
)

var dimensionColumns = map[report.Dimension]string{
	report.Page:            "pathname",
	report.EntryPage:       "entry_page",
	report.SourceDimension: "source",
	report.UTMMedium:       "utm_medium",
	report.UTMCampaign:     "utm_campaign",
	report.Country:         "country",
	report.Browser:         "browser",
	report.OS:              "os",
	report.DeviceDimension: "device",
	report.EventDimension:  "name",
}

type StatsReader struct {
	connection driver.Conn
	tracer     trace.Tracer
}

func NewStatsReader(connection driver.Conn, tracer trace.Tracer) *StatsReader {
	return &StatsReader{connection: connection, tracer: tracer}
}

func (r *StatsReader) Totals(ctx context.Context, query report.Query) (report.Totals, error) {
	ctx, span := r.tracer.Start(ctx, "clickhouse.stats.totals")
	defer span.End()
	clause, arguments := where(query)
	var visitors, pageviews, visits, bounces uint64
	var events, duration int64
	row := r.connection.QueryRow(ctx, fmt.Sprintf(totalsSQL, clause), arguments...)
	if err := row.Scan(&visitors, &pageviews, &visits, &events, &bounces, &duration); err != nil {
		return report.Totals{}, fmt.Errorf("read totals: %w", err)
	}
	return report.Totals{
		Visitors: int64(visitors), Pageviews: int64(pageviews), Visits: int64(visits),
		Events: events, Bounces: int64(bounces), DurationMilliseconds: duration,
	}, nil
}

func (r *StatsReader) Visitors(ctx context.Context, siteID string, period report.Period) (int64, error) {
	ctx, span := r.tracer.Start(ctx, "clickhouse.stats.visitors")
	defer span.End()
	var visitors uint64
	if err := r.connection.QueryRow(ctx, visitorsSQL, siteID, period.From.UnixMilli(), period.To.UnixMilli()).Scan(&visitors); err != nil {
		return 0, fmt.Errorf("read visitors: %w", err)
	}
	return int64(visitors), nil
}

func where(query report.Query) (string, []any) {
	var clause strings.Builder
	clause.WriteString(periodClause)
	arguments := []any{query.SiteID, query.Period.From.UnixMilli(), query.Period.To.UnixMilli()}
	for _, filter := range query.Filters {
		clause.WriteString(" AND " + dimensionColumns[filter.Dimension] + " = ?")
		arguments = append(arguments, filter.Value)
	}
	return clause.String(), arguments
}
