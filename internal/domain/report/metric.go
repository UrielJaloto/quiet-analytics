package report

import (
	"errors"
	"math"
	"slices"
	"strings"
)

const (
	Visitors      Metric = "visitors"
	Pageviews     Metric = "pageviews"
	Visits        Metric = "visits"
	BounceRate    Metric = "bounce_rate"
	VisitDuration Metric = "visit_duration"
	Events        Metric = "events"
)

const (
	percent               = 100
	millisecondsPerSecond = 1000
	metricsSeparator      = ","
)

var ErrInvalidMetric = errors.New("invalid metric")

type Metric string

var metricValues = map[Metric]func(Totals) int64{
	Visitors:      func(t Totals) int64 { return t.Visitors },
	Pageviews:     func(t Totals) int64 { return t.Pageviews },
	Visits:        func(t Totals) int64 { return t.Visits },
	BounceRate:    Totals.BounceRate,
	VisitDuration: Totals.VisitDuration,
	Events:        func(t Totals) int64 { return t.Events },
}

func DefaultMetrics() []Metric {
	return []Metric{Visitors, Pageviews, Visits, BounceRate, VisitDuration}
}

func ParseMetrics(text string) ([]Metric, error) {
	if text == "" {
		return DefaultMetrics(), nil
	}
	var metrics []Metric
	for _, item := range strings.Split(text, metricsSeparator) {
		metric := Metric(strings.TrimSpace(item))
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

func (totals Totals) BounceRate() int64 {
	if totals.Visits == 0 {
		return 0
	}
	return (totals.Bounces*2*percent + totals.Visits) / (2 * totals.Visits)
}

func (totals Totals) VisitDuration() int64 {
	if totals.Visits == 0 {
		return 0
	}
	return (totals.DurationMilliseconds*2 + totals.Visits*millisecondsPerSecond) / (totals.Visits * 2 * millisecondsPerSecond)
}

func (totals Totals) Value(text Metric) int64 {
	return metricValues[text](totals)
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
