//go:build integration

package clickhouse

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/report"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/traffic"
	reportservice "github.com/UrielJaloto/quiet-analytics/internal/services/report"
)

var _ reportservice.StatsReader = (*StatsReader)(nil)

var day = time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)

func at(hour, minute int) time.Time {
	return day.Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute)
}

func dayQuery(filters ...report.Filter) report.Query {
	timezone, _ := site.ParseTimezone("UTC")
	return report.Query{SiteID: siteOne, Timezone: timezone, Period: report.Period{From: day, To: day.Add(24 * time.Hour)}, Filters: filters}
}

func statsConn(t *testing.T, fixtures ...fixture) driver.Conn {
	t.Helper()
	connection := newTestConn(t)
	noise := []fixture{
		{id: 900, site: siteTwo, visitor: "n", session: 900, pathname: "/blog", source: "Google", at: at(10, 0)},
		{id: 901, site: siteTwo, visitor: "o", session: 901, pathname: "/", source: "Google", at: at(11, 0)},
	}
	writeFixtures(t, connection, append(fixtures, noise...)...)
	return connection
}

func readTotals(t *testing.T, connection driver.Conn, query report.Query) report.Totals {
	t.Helper()
	totals, err := NewStatsReader(connection, testTracer).Totals(context.Background(), query)
	if err != nil {
		t.Fatalf("Totals = %v", err)
	}
	return totals
}

func TestTotals_Metrics(t *testing.T) {
	connection := statsConn(t,
		fixture{id: 1, visitor: "a", session: 1, pathname: "/", at: at(10, 0)},
		fixture{id: 2, visitor: "a", session: 1, pathname: "/pricing", at: at(10, 5)},
		fixture{id: 3, visitor: "a", session: 1, name: "signup", pathname: "/pricing", at: at(10, 6)},
		fixture{id: 4, visitor: "b", session: 2, pathname: "/", at: at(11, 0)},
		fixture{id: 5, visitor: "a", session: 3, pathname: "/", at: at(12, 0)},
	)

	got := readTotals(t, connection, dayQuery())

	want := report.Totals{Visitors: 2, Pageviews: 4, Visits: 3, Events: 1, Bounces: 2, DurationMilliseconds: 360000}
	if got != want {
		t.Errorf("Totals = %+v, want %+v", got, want)
	}
}

func TestTotals_PeriodIsHalfOpen(t *testing.T) {
	connection := statsConn(t,
		fixture{id: 1, visitor: "a", session: 1, at: day},
		fixture{id: 2, visitor: "b", session: 2, at: day.Add(24 * time.Hour)},
	)

	if got := readTotals(t, connection, dayQuery()); got.Pageviews != 1 || got.Visitors != 1 {
		t.Errorf("Totals = %+v, want only the event at From", got)
	}
}

func TestTotals_Filter_Page(t *testing.T) {
	connection := statsConn(t,
		fixture{id: 1, visitor: "a", session: 1, pathname: "/blog", at: at(10, 0)},
		fixture{id: 2, visitor: "a", session: 1, pathname: "/", at: at(10, 1)},
		fixture{id: 3, visitor: "b", session: 2, pathname: "/blog", at: at(11, 0)},
	)

	if got := readTotals(t, connection, dayQuery(report.Filter{Dimension: report.Page, Value: "/blog"})); got.Pageviews != 2 || got.Visitors != 2 {
		t.Errorf("Totals = %+v, want the two /blog pageviews", got)
	}
}

func TestTotals_Filter_SourceSelectsSessions(t *testing.T) {
	connection := statsConn(t,
		fixture{id: 1, visitor: "a", session: 1, source: "Google", at: at(10, 0)},
		fixture{id: 2, visitor: "a", session: 1, source: "Google", at: at(10, 1)},
		fixture{id: 3, visitor: "a", session: 1, source: "Google", at: at(10, 2)},
		fixture{id: 4, visitor: "b", session: 2, source: "Bing", at: at(11, 0)},
	)

	got := readTotals(t, connection, dayQuery(report.Filter{Dimension: report.SourceDimension, Value: "Google"}))

	if got.Visits != 1 || got.Pageviews != 3 {
		t.Errorf("Totals = %+v, want one visit with 3 pageviews", got)
	}
}

func TestTotals_FiltersAreAND(t *testing.T) {
	connection := statsConn(t,
		fixture{id: 1, visitor: "a", session: 1, source: "Google", country: "BR", at: at(10, 0)},
		fixture{id: 2, visitor: "b", session: 2, source: "Google", country: "PT", at: at(10, 0)},
		fixture{id: 3, visitor: "c", session: 3, source: "Bing", country: "BR", at: at(10, 0)},
	)

	got := readTotals(t, connection, dayQuery(report.Filter{Dimension: report.SourceDimension, Value: "Google"}, report.Filter{Dimension: report.Country, Value: "BR"}))

	if got.Visitors != 1 || got.Pageviews != 1 {
		t.Errorf("Totals = %+v, want only the Google BR row", got)
	}
}

func TestTotals_Redelivered_Exact(t *testing.T) {
	connection := statsConn(t, fixture{id: 1, visitor: "a", session: 1, at: at(10, 0)})
	writeFixtures(t, connection, fixture{id: 1, visitor: "a", session: 1, at: at(10, 0)})

	if got := readTotals(t, connection, dayQuery()); got.Pageviews != 1 {
		t.Errorf("Pageviews = %d, want 1 after redelivery", got.Pageviews)
	}
}

func TestTotals_OtherSiteIgnored(t *testing.T) {
	connection := statsConn(t, fixture{id: 1, visitor: "a", session: 1, at: at(10, 0)})

	if got := readTotals(t, connection, dayQuery()); got.Visitors != 1 || got.Pageviews != 1 {
		t.Errorf("Totals = %+v, want only the site's own row", got)
	}
}

func TestTotals_InjectionValue_IsLiteral(t *testing.T) {
	connection := statsConn(t, fixture{id: 1, visitor: "a", session: 1, pathname: "/x", at: at(10, 0)})

	got := readTotals(t, connection, dayQuery(report.Filter{Dimension: report.Page, Value: "/x' OR 1=1 --"}))

	if got != (report.Totals{}) {
		t.Errorf("Totals = %+v, want zero", got)
	}
}

func TestTotals_Empty_Zeros(t *testing.T) {
	if got := readTotals(t, newTestConn(t), dayQuery()); got != (report.Totals{}) {
		t.Errorf("Totals = %+v, want zero", got)
	}
}

func TestVisitors_LastFiveMinutes(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Millisecond)
	connection := statsConn(t,
		fixture{id: 1, visitor: "a", session: 1, at: now.Add(-6 * time.Minute)},
		fixture{id: 2, visitor: "b", session: 2, at: now.Add(-4 * time.Minute)},
		fixture{id: 3, visitor: "c", session: 3, at: now},
	)

	visitors, err := NewStatsReader(connection, testTracer).Visitors(context.Background(), siteOne, report.RealtimePeriod(now))

	if visitors != 2 || err != nil {
		t.Errorf("Visitors = %d, %v; want 2, nil", visitors, err)
	}
}

func TestStats_ClosedConn_WrapsErrors(t *testing.T) {
	reader := NewStatsReader(closedConn(t), testTracer)
	ctx := context.Background()
	calls := map[string]func() error{
		"read totals: ":   func() error { _, err := reader.Totals(ctx, dayQuery()); return err },
		"read visitors: ": func() error { _, err := reader.Visitors(ctx, siteOne, report.RealtimePeriod(time.Now())); return err },
	}
	for prefix, call := range calls {
		if err := call(); err == nil || !strings.HasPrefix(err.Error(), prefix) {
			t.Errorf("error = %v, want prefix %q", err, prefix)
		}
	}
}

func localQuery(t *testing.T, kind report.PeriodKind, from time.Time, days int, filters ...report.Filter) report.Query {
	t.Helper()
	timezone, err := site.ParseTimezone("America/Sao_Paulo")
	if err != nil {
		t.Fatal(err)
	}
	period := report.Period{Kind: kind, From: from, To: from.AddDate(0, 0, days)}
	return report.Query{SiteID: siteOne, Timezone: timezone, Period: period, Filters: filters}
}

func localMidnight(t *testing.T, year int, month time.Month, date int) time.Time {
	t.Helper()
	location, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		t.Fatal(err)
	}
	return time.Date(year, month, date, 0, 0, 0, 0, location)
}

func readBreakdown(t *testing.T, connection driver.Conn, query report.Query, dimension report.Dimension, pagination report.Pagination) []report.Row {
	t.Helper()
	rows, err := NewStatsReader(connection, testTracer).Breakdown(context.Background(), query, dimension, pagination)
	if err != nil {
		t.Fatalf("Breakdown = %v", err)
	}
	return rows
}

func rowValues(rows []report.Row) string {
	values := make([]string, 0, len(rows))
	for _, row := range rows {
		values = append(values, row.Value)
	}
	return strings.Join(values, ",")
}

func TestTimeseries_Hourly_LocalBuckets(t *testing.T) {
	connection := statsConn(t,
		fixture{id: 1, visitor: "a", session: 1, at: at(13, 10)},
		fixture{id: 2, visitor: "b", session: 2, at: at(13, 10)},
		fixture{id: 3, visitor: "a", session: 3, at: at(16, 30)},
	)
	query := localQuery(t, report.Day, localMidnight(t, 2026, 11, 3), 1)

	buckets, err := NewStatsReader(connection, testTracer).Timeseries(context.Background(), query)

	location := query.Timezone.Location()
	want := []report.Bucket{
		{Start: time.Date(2026, 11, 3, 10, 0, 0, 0, location), Visitors: 2, Pageviews: 2},
		{Start: time.Date(2026, 11, 3, 13, 0, 0, 0, location), Visitors: 1, Pageviews: 1},
	}
	if err != nil || len(buckets) != len(want) {
		t.Fatalf("Timeseries = %+v, %v; want %+v", buckets, err, want)
	}
	for index := range want {
		if !buckets[index].Start.Equal(want[index].Start) || buckets[index].Start.Location() != location || buckets[index].Visitors != want[index].Visitors || buckets[index].Pageviews != want[index].Pageviews {
			t.Errorf("bucket %d = %+v, want %+v", index, buckets[index], want[index])
		}
	}
}

func TestTimeseries_Daily_LocalMidnight(t *testing.T) {
	connection := statsConn(t, fixture{id: 1, visitor: "a", session: 1, at: time.Date(2026, 11, 3, 2, 0, 0, 0, time.UTC)})
	query := localQuery(t, "7d", localMidnight(t, 2026, 10, 28), 7)

	buckets, err := NewStatsReader(connection, testTracer).Timeseries(context.Background(), query)

	want := localMidnight(t, 2026, 11, 2)
	if err != nil || len(buckets) != 1 || !buckets[0].Start.Equal(want) {
		t.Errorf("Timeseries = %+v, %v; want one bucket at %s", buckets, err, want)
	}
}

func TestBreakdown_Source_OrderAndBounce(t *testing.T) {
	connection := statsConn(t,
		fixture{id: 1, visitor: "a", session: 1, source: "Google", at: at(10, 0)},
		fixture{id: 2, visitor: "a", session: 1, source: "Google", at: at(10, 1)},
		fixture{id: 3, visitor: "b", session: 2, source: "Google", at: at(10, 0)},
		fixture{id: 4, visitor: "b", session: 2, source: "Google", at: at(10, 2)},
		fixture{id: 5, visitor: "c", session: 3, source: "Google", at: at(10, 0)},
		fixture{id: 6, visitor: "d", session: 4, source: "X", at: at(10, 0)},
		fixture{id: 7, visitor: "d", session: 4, source: "X", at: at(10, 1)},
		fixture{id: 8, visitor: "e", session: 5, source: "X", at: at(10, 0)},
		fixture{id: 9, visitor: "e", session: 5, source: "X", at: at(10, 1)},
		fixture{id: 10, visitor: "f", session: 6, source: "X", at: at(10, 0)},
		fixture{id: 11, visitor: "f", session: 6, source: "X", at: at(10, 1)},
		fixture{id: 12, visitor: "g", session: 7, source: "Bing", at: at(10, 0)},
	)

	rows := readBreakdown(t, connection, dayQuery(), report.SourceDimension, report.Pagination{Limit: 10, Number: 1})

	if got := rowValues(rows); got != "Google,X,Bing" || rows[0].Totals.Bounces != 1 || rows[0].Totals.Visitors != 3 {
		t.Errorf("Breakdown = %s with %+v; want Google,X,Bing and one Google bounce", got, rows)
	}
}

func TestBreakdown_Pagination(t *testing.T) {
	var fixtures []fixture
	for index := range 12 {
		for visit := 0; visit < 12-index; visit++ {
			id := index*20 + visit
			fixtures = append(fixtures, fixture{id: id, visitor: string(rune('a' + visit)), session: id, pathname: traffic.Pathname(fmt.Sprintf("/p%02d", index)), at: at(10, 0)})
		}
	}
	connection := statsConn(t, fixtures...)

	rows := readBreakdown(t, connection, dayQuery(), report.Page, report.Pagination{Limit: 5, Number: 3})

	if got := rowValues(rows); got != "/p10,/p11" {
		t.Errorf("Breakdown page 3 = %s, want /p10,/p11", got)
	}
}

func TestBreakdown_Event_ExcludesPageviews(t *testing.T) {
	connection := statsConn(t,
		fixture{id: 1, visitor: "a", session: 1, at: at(10, 0)},
		fixture{id: 2, visitor: "a", session: 1, name: "signup", at: at(10, 1)},
		fixture{id: 3, visitor: "b", session: 2, name: "signup", at: at(10, 1)},
	)

	rows := readBreakdown(t, connection, dayQuery(), report.EventDimension, report.Pagination{Limit: 10, Number: 1})

	if len(rows) != 1 || rows[0].Value != "signup" || rows[0].Totals.Events != 2 {
		t.Errorf("Breakdown = %+v, want one signup row with 2 events", rows)
	}
}

func TestBreakdown_WithFilter(t *testing.T) {
	connection := statsConn(t,
		fixture{id: 1, visitor: "a", session: 1, country: "BR", browser: "Firefox", at: at(10, 0)},
		fixture{id: 2, visitor: "b", session: 2, country: "PT", browser: "Chrome", at: at(10, 0)},
	)

	rows := readBreakdown(t, connection, dayQuery(report.Filter{Dimension: report.Country, Value: "BR"}), report.Browser, report.Pagination{Limit: 10, Number: 1})

	if got := rowValues(rows); got != "Firefox" {
		t.Errorf("Breakdown = %s, want Firefox only", got)
	}
}

func TestBreakdown_Empty_NonNil(t *testing.T) {
	rows := readBreakdown(t, newTestConn(t), dayQuery(), report.Country, report.Pagination{Limit: 10, Number: 1})

	if rows == nil || len(rows) != 0 {
		t.Errorf("Breakdown = %#v, want an empty non-nil slice", rows)
	}
}

func TestTimeseriesBreakdown_ClosedConn_WrapsErrors(t *testing.T) {
	reader := NewStatsReader(closedConn(t), testTracer)
	ctx := context.Background()
	calls := map[string]func() error{
		"read timeseries: ": func() error { _, err := reader.Timeseries(ctx, dayQuery()); return err },
		"read breakdown: ": func() error {
			_, err := reader.Breakdown(ctx, dayQuery(), report.Page, report.Pagination{Limit: 1, Number: 1})
			return err
		},
	}
	for prefix, call := range calls {
		if err := call(); err == nil || !strings.HasPrefix(err.Error(), prefix) {
			t.Errorf("error = %v, want prefix %q", err, prefix)
		}
	}
}
