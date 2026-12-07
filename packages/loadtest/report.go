package main

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

const (
	percent          = 100
	latencyPrecision = 10 * time.Microsecond
)

var reportedPercentiles = []int{50, 95, 99}

func percentile(sorted []time.Duration, rank int) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	index := (rank*len(sorted)+percent-1)/percent - 1
	return sorted[max(index, 0)]
}

func report(found results) string {
	latencies := make([]time.Duration, 0, len(found.samples))
	failures := map[int]int{}
	for _, measured := range found.samples {
		latencies = append(latencies, measured.latency)
		if measured.status != http.StatusAccepted {
			failures[measured.status]++
		}
	}
	slices.Sort(latencies)
	var out strings.Builder
	out.WriteString("| Metric | Value |\n|---|---|\n")
	fmt.Fprintf(&out, "| Requests | %d |\n", len(found.samples))
	fmt.Fprintf(&out, "| Accepted events | %d |\n", found.acceptedTotal())
	fmt.Fprintf(&out, "| Accepted events per second | %.0f |\n", float64(found.acceptedTotal())/found.elapsed.Seconds())
	for _, rank := range reportedPercentiles {
		fmt.Fprintf(&out, "| p%d latency | %s |\n", rank, percentile(latencies, rank).Round(latencyPrecision))
	}
	statuses := make([]int, 0, len(failures))
	for status := range failures {
		statuses = append(statuses, status)
	}
	slices.Sort(statuses)
	for _, status := range statuses {
		fmt.Fprintf(&out, "| Errors %s | %d |\n", statusLabel(status), failures[status])
	}
	return out.String()
}

func statusLabel(status int) string {
	if status == 0 {
		return "transport"
	}
	return fmt.Sprint(status)
}
