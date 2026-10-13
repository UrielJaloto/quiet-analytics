//go:build integration

package clickhouse

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/report"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
)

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
