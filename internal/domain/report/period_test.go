package report

import (
	"errors"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
)

func timezone(t *testing.T, name string) site.Timezone {
	t.Helper()
	timezone, err := site.ParseTimezone(name)
	if err != nil {
		t.Fatalf("parsing time zone %s: %v", name, err)
	}
	return timezone
}

func saoPaulo(t *testing.T) site.Timezone {
	return timezone(t, "America/Sao_Paulo")
}

func paulistaNow(t *testing.T) time.Time {
	return time.Date(2026, 11, 3, 14, 30, 0, 0, saoPaulo(t).Location())
}

func localDay(t *testing.T, timezone site.Timezone, value string) time.Time {
	t.Helper()
	parsed, err := time.ParseInLocation("2006-01-02", value, timezone.Location())
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func assertPeriod(t *testing.T, got Period, kind PeriodKind, from, to time.Time) {
	t.Helper()
	if got.Kind != kind || !got.From.Equal(from) || !got.To.Equal(to) {
		t.Errorf("Period = %s [%s, %s), want %s [%s, %s)", got.Kind, got.From, got.To, kind, from, to)
	}
}

func TestParsePeriod_ValidRanges(t *testing.T) {
	timezone := saoPaulo(t)
	cases := []struct {
		name     string
		query    PeriodQuery
		wantKind PeriodKind
		from, to string
	}{
		{name: "day today", query: PeriodQuery{Kind: "day"}, wantKind: Day, from: "2026-11-03", to: "2026-11-04"},
		{name: "day with date", query: PeriodQuery{Kind: "day", Date: "2026-10-15"}, wantKind: Day, from: "2026-10-15", to: "2026-10-16"},
		{name: "7d", query: PeriodQuery{Kind: "7d"}, wantKind: Days7, from: "2026-10-28", to: "2026-11-04"},
		{name: "30d", query: PeriodQuery{Kind: "30d"}, wantKind: Days30, from: "2026-10-05", to: "2026-11-04"},
		{name: "default is 30d", query: PeriodQuery{}, wantKind: Days30, from: "2026-10-05", to: "2026-11-04"},
		{name: "current month", query: PeriodQuery{Kind: "month"}, wantKind: Month, from: "2026-11-01", to: "2026-12-01"},
		{name: "given month", query: PeriodQuery{Kind: "month", Date: "2026-02-01"}, wantKind: Month, from: "2026-02-01", to: "2026-03-01"},
		{name: "custom one day", query: PeriodQuery{Kind: "custom", From: "2026-01-01", To: "2026-01-01"}, wantKind: Custom, from: "2026-01-01", to: "2026-01-02"},
		{name: "custom 730 days", query: PeriodQuery{Kind: "custom", From: "2025-01-01", To: "2027-01-01"}, wantKind: Custom, from: "2025-01-01", to: "2027-01-02"},
		{name: "custom 731 days", query: PeriodQuery{Kind: "custom", From: "2025-01-01", To: "2027-01-02"}, wantKind: Custom, from: "2025-01-01", to: "2027-01-03"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := ParsePeriod(testCase.query, timezone, paulistaNow(t))
			if err != nil {
				t.Fatalf("ParsePeriod error = %v", err)
			}

			assertPeriod(t, got, testCase.wantKind, localDay(t, timezone, testCase.from), localDay(t, timezone, testCase.to))
		})
	}
}

func TestParsePeriod_Invalid(t *testing.T) {
	cases := map[string]PeriodQuery{
		"month not on first day": {Kind: "month", Date: "2026-02-15"},
		"month bad date":         {Kind: "month", Date: "2026-02"},
		"custom 732 days":        {Kind: "custom", From: "2025-01-01", To: "2027-01-03"},
		"custom reversed":        {Kind: "custom", From: "2026-02-02", To: "2026-02-01"},
		"custom from only":       {Kind: "custom", From: "2026-02-02"},
		"custom to only":         {Kind: "custom", To: "2026-02-02"},
		"unknown kind":           {Kind: "week"},
		"realtime":               {Kind: "realtime"},
		"day bad month":          {Kind: "day", Date: "2026-13-01"},
		"day other layout":       {Kind: "day", Date: "03/11/2026"},
	}
	for name, query := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := ParsePeriod(query, saoPaulo(t), paulistaNow(t))

			if !errors.Is(err, ErrInvalidPeriod) || got != (Period{}) {
				t.Errorf("ParsePeriod = %+v, %v; want ErrInvalidPeriod", got, err)
			}
		})
	}
}

func TestParsePeriod_TimeZoneDecidesToday(t *testing.T) {
	now := time.Date(2026, 11, 4, 1, 0, 0, 0, time.UTC)
	cases := map[string]string{
		"UTC":               "2026-11-04",
		"America/Sao_Paulo": "2026-11-03",
	}
	for name, today := range cases {
		t.Run(name, func(t *testing.T) {
			zone := timezone(t, name)

			got, err := ParsePeriod(PeriodQuery{Kind: "day"}, zone, now)

			if err != nil || !got.From.Equal(localDay(t, zone, today)) {
				t.Errorf("From = %s, %v; want %s", got.From, err, today)
			}
		})
	}
}

func TestErrInvalidPeriod_Message(t *testing.T) {
	if got := ErrInvalidPeriod.Error(); got != "invalid period" {
		t.Errorf("message = %q", got)
	}
}

func TestRealtimePeriod(t *testing.T) {
	now := time.Date(2026, 11, 3, 14, 30, 0, 0, time.UTC)

	assertPeriod(t, RealtimePeriod(now), Realtime, now.Add(-5*time.Minute), now)
}

func TestPrevious_Cases(t *testing.T) {
	timezone := saoPaulo(t)
	cases := []struct {
		name     string
		query    PeriodQuery
		from, to string
	}{
		{name: "day", query: PeriodQuery{Kind: "day", Date: "2026-11-03"}, from: "2026-11-02", to: "2026-11-03"},
		{name: "7d", query: PeriodQuery{Kind: "7d"}, from: "2026-10-21", to: "2026-10-28"},
		{name: "31-day month", query: PeriodQuery{Kind: "month", Date: "2026-03-01"}, from: "2026-01-29", to: "2026-03-01"},
		{name: "custom", query: PeriodQuery{Kind: "custom", From: "2026-01-01", To: "2026-01-10"}, from: "2025-12-22", to: "2026-01-01"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			period, err := ParsePeriod(testCase.query, timezone, paulistaNow(t))
			if err != nil {
				t.Fatal(err)
			}

			assertPeriod(t, period.Previous(), period.Kind, localDay(t, timezone, testCase.from), localDay(t, timezone, testCase.to))
		})
	}
}

func TestPrevious_Realtime(t *testing.T) {
	now := time.Date(2026, 11, 3, 14, 30, 0, 0, time.UTC)

	got := RealtimePeriod(now).Previous()

	assertPeriod(t, got, Realtime, now.Add(-10*time.Minute), now.Add(-5*time.Minute))
}

func TestInterval_ByKind(t *testing.T) {
	cases := map[PeriodKind]Interval{Day: Hour, Days7: IntervalDay, Days30: IntervalDay, Month: IntervalDay, Custom: IntervalDay}
	for kind, want := range cases {
		if got := (Period{Kind: kind}).Interval(); got != want {
			t.Errorf("Interval(%s) = %s, want %s", kind, got, want)
		}
	}
}

func TestBuckets_DayHasHours(t *testing.T) {
	timezone := saoPaulo(t)
	period, err := ParsePeriod(PeriodQuery{Kind: "day"}, timezone, paulistaNow(t))
	if err != nil {
		t.Fatal(err)
	}

	got := period.Buckets()

	midnight := localDay(t, timezone, "2026-11-03")
	if len(got) != 24 || !got[0].Equal(midnight) || !got[23].Equal(midnight.Add(23*time.Hour)) {
		t.Errorf("Buckets = %d starts from %s to %s", len(got), got[0], got[len(got)-1])
	}
}

func TestBuckets_DSTDay(t *testing.T) {
	zone := timezone(t, "America/New_York")
	period, err := ParsePeriod(PeriodQuery{Kind: "day", Date: "2026-11-01"}, zone, paulistaNow(t))
	if err != nil {
		t.Fatal(err)
	}

	if got := len(period.Buckets()); got != 25 {
		t.Errorf("Buckets = %d starts, want 25", got)
	}
}

func TestBuckets_30d(t *testing.T) {
	timezone := saoPaulo(t)
	period, err := ParsePeriod(PeriodQuery{Kind: "30d"}, timezone, paulistaNow(t))
	if err != nil {
		t.Fatal(err)
	}

	got := period.Buckets()

	if len(got) != 30 {
		t.Fatalf("Buckets = %d starts, want 30", len(got))
	}
	for item, start := range got {
		if want := localDay(t, timezone, "2026-10-05").AddDate(0, 0, item); !start.Equal(want) {
			t.Errorf("bucket %d = %s, want %s", item, start, want)
		}
	}
}
