package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func stubStats(t *testing.T, answers ...string) statsClient {
	t.Helper()
	var call atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, incoming *http.Request) {
		if incoming.Header.Get("Authorization") != "Bearer qa_key" || incoming.URL.Query().Get("site_id") != "load.example.com" {
			response.WriteHeader(http.StatusUnauthorized)
			return
		}
		index := min(int(call.Add(1))-1, len(answers)-1)
		fmt.Fprint(response, answers[index])
	}))
	t.Cleanup(server.Close)
	return statsClient{http: server.Client(), base: server.URL, key: "qa_key", domain: "load.example.com", interval: time.Millisecond}
}

func aggregateBody(pageviews, visitors int) string {
	return fmt.Sprintf(`{"results":{"pageviews":{"value":%d},"visitors":{"value":%d}}}`, pageviews, visitors)
}

func acceptedFrom(visitors, events int) results {
	accepted := map[int]int{}
	for index := range events {
		accepted[index%visitors]++
	}
	return results{accepted: accepted}
}

func TestVerify_Match(t *testing.T) {
	stats := stubStats(t, aggregateBody(500, 100), aggregateBody(1000, 100))

	if err := verify(context.Background(), stats, acceptedFrom(100, 1000), time.Second); err != nil {
		t.Errorf("verify = %v, want nil", err)
	}
}

func TestVerify_Mismatch(t *testing.T) {
	stats := stubStats(t, aggregateBody(500, 100), aggregateBody(1000, 100))

	err := verify(context.Background(), stats, acceptedFrom(100, 999), 20*time.Millisecond)

	if err == nil || !strings.Contains(err.Error(), "1000") || !strings.Contains(err.Error(), "999") {
		t.Errorf("verify = %v, want an error naming 1000 and 999", err)
	}
}

func TestVerify_VisitorMismatch(t *testing.T) {
	stats := stubStats(t, aggregateBody(1000, 99))

	err := verify(context.Background(), stats, acceptedFrom(100, 1000), time.Second)

	if err == nil || !strings.Contains(err.Error(), "99 visitors") || !strings.Contains(err.Error(), "100") {
		t.Errorf("verify = %v, want an error naming 99 and 100", err)
	}
}

func TestVerify_APIError(t *testing.T) {
	stats := stubStats(t, aggregateBody(1, 1))
	stats.key = "qa_wrong"

	if err := verify(context.Background(), stats, acceptedFrom(1, 1), time.Second); err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("verify = %v, want the 401 reported", err)
	}
}
