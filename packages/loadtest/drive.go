package main

import (
	"context"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"strings"
	"sync"
	"time"
)

const octetValues = 256

const (
	pathCount = 50
	userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Safari/537.36"
)

type driveConfig struct {
	collector   string
	domain      string
	visitors    int
	duration    time.Duration
	concurrency int
}

type sample struct {
	visitor int
	status  int
	latency time.Duration
}

type results struct {
	elapsed  time.Duration
	samples  []sample
	accepted map[int]int
}

func (r results) acceptedTotal() int {
	total := 0
	for _, count := range r.accepted {
		total += count
	}
	return total
}

func visitorIP(visitor int) string {
	return fmt.Sprintf("10.%d.%d.%d", visitor/(octetValues*octetValues), visitor/octetValues%octetValues, visitor%octetValues)
}

func drive(ctx context.Context, client *http.Client, drive driveConfig) results {
	deadline := time.Now().Add(drive.duration)
	perWorker := make([][]sample, drive.concurrency)
	started := time.Now()
	var workers sync.WaitGroup
	for worker := range drive.concurrency {
		workers.Go(func() {
			perWorker[worker] = sendUntil(ctx, deadline, client, drive)
		})
	}
	workers.Wait()
	return merge(perWorker, time.Since(started))
}

func sendUntil(ctx context.Context, deadline time.Time, client *http.Client, drive driveConfig) []sample {
	var samples []sample
	for ctx.Err() == nil && time.Now().Before(deadline) {
		visitor := rand.IntN(drive.visitors)
		status, latency := sendPageview(ctx, client, drive, visitor)
		samples = append(samples, sample{visitor: visitor, status: status, latency: latency})
	}
	return samples
}

func sendPageview(ctx context.Context, client *http.Client, drive driveConfig, visitor int) (int, time.Duration) {
	page := fmt.Sprintf("https://%s/page-%d", drive.domain, rand.IntN(pathCount))
	body := fmt.Sprintf(`{"n":"pageview","d":%q,"u":%q,"w":1440}`, drive.domain, page)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, drive.collector+"/api/event", strings.NewReader(body))
	if err != nil {
		return 0, 0
	}
	request.Header.Set("Content-Type", "text/plain")
	request.Header.Set("User-Agent", userAgent)
	request.Header.Set("X-Forwarded-For", visitorIP(visitor))
	started := time.Now()
	response, err := client.Do(request)
	latency := time.Since(started)
	if err != nil {
		return 0, latency
	}
	io.Copy(io.Discard, response.Body)
	response.Body.Close()
	return response.StatusCode, latency
}

func merge(perWorker [][]sample, elapsed time.Duration) results {
	merged := results{elapsed: elapsed, accepted: map[int]int{}}
	for _, samples := range perWorker {
		merged.samples = append(merged.samples, samples...)
		countAccepted(merged.accepted, samples)
	}
	return merged
}

func countAccepted(accepted map[int]int, samples []sample) {
	for _, measured := range samples {
		if measured.status == http.StatusAccepted {
			accepted[measured.visitor]++
		}
	}
}
