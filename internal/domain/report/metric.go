package report

import (
	"errors"
	"math"
	"slices"
	"strings"
)

const (
	Visitors      = "visitors"
	Pageviews     = "pageviews"
	Visits        = "visits"
	BounceRate    = "bounce_rate"
	VisitDuration = "visit_duration"
	Events        = "events"
)

const (
	percent               = 100
	millisecondsPerSecond = 1000
	metricsSeparator      = ","
)

var ErrInvalidMetric = errors.New("invalid metric")

var metricValues = map[string]func(Totals) int64{
	Visitors:      func(totals Totals) int64 { return totals.Visitors },
	Pageviews:     func(totals Totals) int64 { return totals.Pageviews },
	Visits:        func(totals Totals) int64 { return totals.Visits },
	BounceRate:    Totals.BounceRate,
	VisitDuration: Totals.VisitDuration,
	Events:        func(totals Totals) int64 { return totals.Events },
}

func DefaultMetrics() []string {
	return []string{Visitors, Pageviews, Visits, BounceRate, VisitDuration}
}

func ParseMetrics(text string) ([]string, error) {
	if text == "" {
		return DefaultMetrics(), nil
	}
	var metrics []string
	for _, item := range strings.Split(text, metricsSeparator) {
		metric := strings.TrimSpace(item)
		if _, isKnown := metricValues[metric]; !isKnown {
			return nil, ErrInvalidMetric
		}
		if !slices.Contains(metrics, metric) {
			metrics = append(metrics, metric)
		}
	}
	return metrics, nil
}

type Totals struct {
	Visitors             int64
	Pageviews            int64
	Visits               int64
	Events               int64
	Bounces              int64
	DurationMilliseconds int64
}

func (t Totals) BounceRate() int64 {
	if t.Visits == 0 {
		return 0
	}
	return (t.Bounces*2*percent + t.Visits) / (2 * t.Visits)
}

func (t Totals) VisitDuration() int64 {
	if t.Visits == 0 {
		return 0
	}
	return (t.DurationMilliseconds*2 + t.Visits*millisecondsPerSecond) / (t.Visits * 2 * millisecondsPerSecond)
}

func (t Totals) Value(metric string) int64 {
	return metricValues[metric](t)
}

func Change(current, previous int64) (int64, bool) {
	if previous == 0 {
		return 0, false
	}
	return int64(math.Round(float64(current-previous) * percent / float64(previous))), true
}

type Row struct {
	Value  string
	Totals Totals
}
