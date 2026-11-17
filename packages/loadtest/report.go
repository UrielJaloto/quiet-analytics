package main

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

func percentile(sorted []time.Duration, rank int) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	index := (rank*len(sorted)+99)/100 - 1
	return sorted[max(index, 0)]
}

func report(r results) string {
	latencies := make([]time.Duration, 0, len(r.samples))
	failures := map[int]int{}
	for _, s := range r.samples {
		latencies = append(latencies, s.latency)
		if s.status != http.StatusAccepted {
			failures[s.status]++
		}
	}
	slices.Sort(latencies)
	var out strings.Builder
	out.WriteString("| Metric | Value |\n|---|---|\n")
	fmt.Fprintf(&out, "| Requests | %d |\n", len(r.samples))
	fmt.Fprintf(&out, "| Accepted events | %d |\n", r.acceptedTotal())
	fmt.Fprintf(&out, "| Accepted events per second | %.0f |\n", float64(r.acceptedTotal())/r.elapsed.Seconds())
	for _, rank := range []int{50, 95, 99} {
		fmt.Fprintf(&out, "| p%d latency | %s |\n", rank, percentile(latencies, rank).Round(10*time.Microsecond))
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
