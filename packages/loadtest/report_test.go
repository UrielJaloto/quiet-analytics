package main

import (
	"testing"
	"time"
)

func TestPercentiles_NearestRank(t *testing.T) {
	sorted := make([]time.Duration, 100)
	for index := range sorted {
		sorted[index] = time.Duration(index+1) * time.Millisecond
	}

	for rank, want := range map[int]time.Duration{50: 50 * time.Millisecond, 95: 95 * time.Millisecond, 99: 99 * time.Millisecond} {
		if got := percentile(sorted, rank); got != want {
			t.Errorf("p%d = %s, want %s", rank, got, want)
		}
	}
}

func TestPercentiles_NoSamples_Zero(t *testing.T) {
	if got := percentile(nil, 99); got != 0 {
		t.Errorf("p99 of nothing = %s, want 0", got)
	}
}

func TestReport_Table(t *testing.T) {
	fixed := results{
		elapsed: 2 * time.Second,
		samples: []sample{
			{visitor: 1, status: 202, latency: time.Millisecond},
			{visitor: 2, status: 202, latency: 2 * time.Millisecond},
			{visitor: 1, status: 202, latency: 3 * time.Millisecond},
			{visitor: 3, status: 429, latency: 4 * time.Millisecond},
			{visitor: 4, status: 0, latency: 5 * time.Millisecond},
		},
		accepted: map[int]int{1: 2, 2: 1},
	}

	got := report(fixed)

	want := "| Metric | Value |\n|---|---|\n" +
		"| Requests | 5 |\n" +
		"| Accepted events | 3 |\n" +
		"| Accepted events per second | 2 |\n" +
		"| p50 latency | 3ms |\n" +
		"| p95 latency | 5ms |\n" +
		"| p99 latency | 5ms |\n" +
		"| Errors transport | 1 |\n" +
		"| Errors 429 | 1 |\n"
	if got != want {
		t.Errorf("report =\n%s\nwant\n%s", got, want)
	}
}
