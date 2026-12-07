package clickhouse

import (
	"context"
	"fmt"
	"strings"
	"time"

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

const (
	timeseriesSQL = "SELECT %s AS bucket, uniqExact(visitor_hash) AS visitors, countIf(name = 'pageview') AS pageviews FROM events FINAL WHERE %s GROUP BY bucket ORDER BY bucket"
	breakdownSQL  = "SELECT value, uniqExact(v) AS visitors, sum(pv) AS pageviews, count() AS visits, sum(n - pv) AS events, countIf(pv = 1) AS bounces, sum(dateDiff('millisecond', f, l)) AS duration\n" +
		"FROM (SELECT session_id, %s AS value, any(visitor_hash) AS v, countIf(name = 'pageview') AS pv, count() AS n, min(timestamp) AS f, max(timestamp) AS l\n" +
		"      FROM events FINAL WHERE %s GROUP BY session_id, value)\n" +
		"GROUP BY value ORDER BY visitors DESC, value ASC LIMIT ? OFFSET ?"
	customEventsClause = " AND name != 'pageview'"
)

var bucketExpressions = map[string]string{
	report.Hour:        "toStartOfHour(timestamp, ?)",
	report.IntervalDay: "toStartOfDay(timestamp, ?)",
}

type bucketRow struct {
	Start     time.Time `ch:"bucket"`
	Visitors  uint64    `ch:"visitors"`
	Pageviews uint64    `ch:"pageviews"`
}

type breakdownRow struct {
	Value     string `ch:"value"`
	Visitors  uint64 `ch:"visitors"`
	Pageviews uint64 `ch:"pageviews"`
	Visits    uint64 `ch:"visits"`
	Events    int64  `ch:"events"`
	Bounces   uint64 `ch:"bounces"`
	Duration  int64  `ch:"duration"`
}

func (r *StatsReader) Timeseries(ctx context.Context, prepared report.Query) ([]report.Bucket, error) {
	ctx, span := r.tracer.Start(ctx, "clickhouse.stats.timeseries")
	defer span.End()
	clause, arguments := where(prepared)
	query := fmt.Sprintf(timeseriesSQL, bucketExpressions[prepared.Period.Interval()], clause)
	var rows []bucketRow
	if err := r.connection.Select(ctx, &rows, query, append([]any{prepared.Timezone.Name()}, arguments...)...); err != nil {
		return nil, fmt.Errorf("read timeseries: %w", err)
	}
	buckets := make([]report.Bucket, 0, len(rows))
	for _, row := range rows {
		buckets = append(buckets, report.Bucket{Start: row.Start.In(prepared.Timezone.Location()), Visitors: int64(row.Visitors), Pageviews: int64(row.Pageviews)})
	}
	return buckets, nil
}

func (r *StatsReader) Breakdown(ctx context.Context, prepared report.Query, dimension report.Dimension, pagination report.Pagination) ([]report.Row, error) {
	ctx, span := r.tracer.Start(ctx, "clickhouse.stats.breakdown")
	defer span.End()
	clause, arguments := where(prepared)
	if dimension == report.EventDimension {
		clause += customEventsClause
	}
	var rows []breakdownRow
	query := fmt.Sprintf(breakdownSQL, dimensionColumns[dimension], clause)
	if err := r.connection.Select(ctx, &rows, query, append(arguments, pagination.Limit, pagination.Offset())...); err != nil {
		return nil, fmt.Errorf("read breakdown: %w", err)
	}
	return breakdownRows(rows), nil
}

func breakdownRows(rows []breakdownRow) []report.Row {
	converted := make([]report.Row, 0, len(rows))
	for _, row := range rows {
		converted = append(converted, report.Row{Value: row.Value, Totals: report.Totals{
			Visitors: int64(row.Visitors), Pageviews: int64(row.Pageviews), Visits: int64(row.Visits),
			Events: row.Events, Bounces: int64(row.Bounces), DurationMilliseconds: row.Duration,
		}})
	}
	return converted
}
