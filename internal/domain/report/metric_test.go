package report

import (
	"errors"
	"slices"
	"testing"
)

func TestParseMetrics_Cases(t *testing.T) {
	cases := []struct {
		input   string
		want    []string
		wantErr error
	}{
		{input: "", want: []string{Visitors, Pageviews, Visits, BounceRate, VisitDuration}},
		{input: "visitors", want: []string{Visitors}},
		{input: "pageviews, visitors ,pageviews", want: []string{Pageviews, Visitors}},
		{input: "events", want: []string{Events}},
		{input: "visitors,,pageviews", wantErr: ErrInvalidMetric},
		{input: "visitors,cost", wantErr: ErrInvalidMetric},
	}
	for _, testCase := range cases {
		t.Run(testCase.input, func(t *testing.T) {
			got, err := ParseMetrics(testCase.input)

			if !slices.Equal(got, testCase.want) || !errors.Is(err, testCase.wantErr) {
				t.Errorf("ParseMetrics = %v, %v; want %v, %v", got, err, testCase.want, testCase.wantErr)
			}
		})
	}
}

func TestTotals_BounceRate(t *testing.T) {
	cases := []struct {
		name    string
		bounces int64
		visits  int64
		want    int64
	}{
		{name: "no visits", bounces: 0, visits: 0, want: 0},
		{name: "3 of 4", bounces: 3, visits: 4, want: 75},
		{name: "1 of 8 rounds half up", bounces: 1, visits: 8, want: 13},
		{name: "1 of 3 rounds down", bounces: 1, visits: 3, want: 33},
		{name: "2 of 3 rounds up", bounces: 2, visits: 3, want: 67},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := (Totals{Bounces: testCase.bounces, Visits: testCase.visits}).BounceRate(); got != testCase.want {
				t.Errorf("BounceRate = %d, want %d", got, testCase.want)
			}
		})
	}
}

func TestTotals_VisitDuration(t *testing.T) {
	cases := []struct {
		name         string
		milliseconds int64
		visits       int64
		want         int64
	}{
		{name: "no visits", milliseconds: 0, visits: 0, want: 0},
		{name: "1.5 s rounds up", milliseconds: 3000, visits: 2, want: 2},
		{name: "1.4995 s rounds down", milliseconds: 2999, visits: 2, want: 1},
		{name: "1.499 s rounds down", milliseconds: 1499, visits: 1, want: 1},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := (Totals{DurationMilliseconds: testCase.milliseconds, Visits: testCase.visits}).VisitDuration(); got != testCase.want {
				t.Errorf("VisitDuration = %d, want %d", got, testCase.want)
			}
		})
	}
}

func TestTotals_Value_EveryMetric(t *testing.T) {
	totals := Totals{Visitors: 3, Pageviews: 7, Visits: 4, Events: 2, Bounces: 2, DurationMilliseconds: 10000}
	want := map[string]int64{Visitors: 3, Pageviews: 7, Visits: 4, Events: 2, BounceRate: 50, VisitDuration: 3}
	for metric, value := range want {
		if got := totals.Value(metric); got != value {
			t.Errorf("Value(%s) = %d, want %d", metric, got, value)
		}
	}
}

func TestChange_Cases(t *testing.T) {
	cases := []struct {
		current, previous int64
		want              int64
		wantKnown         bool
	}{
		{current: 150, previous: 100, want: 50, wantKnown: true},
		{current: 50, previous: 100, want: -50, wantKnown: true},
		{current: 100, previous: 100, want: 0, wantKnown: true},
		{current: 5, previous: 0, want: 0, wantKnown: false},
		{current: 1, previous: 3, want: -67, wantKnown: true},
	}
	for _, testCase := range cases {
		got, known := Change(testCase.current, testCase.previous)

		if got != testCase.want || known != testCase.wantKnown {
			t.Errorf("Change(%d, %d) = %d, %v; want %d, %v", testCase.current, testCase.previous, got, known, testCase.want, testCase.wantKnown)
		}
	}
}

func TestErrInvalidMetric_Message(t *testing.T) {
	if got := ErrInvalidMetric.Error(); got != "invalid metric" {
		t.Errorf("message = %q", got)
	}
}
