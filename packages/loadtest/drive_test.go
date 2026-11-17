package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestVisitorIP(t *testing.T) {
	for visitor, want := range map[int]string{0: "10.0.0.0", 255: "10.0.0.255", 256: "10.0.1.0", 70000: "10.1.17.112"} {
		if got := visitorIP(visitor); got != want {
			t.Errorf("visitorIP(%d) = %s, want %s", visitor, got, want)
		}
	}
}

func TestDrive_CountsAcceptedPerVisitor(t *testing.T) {
	var calls atomic.Int64
	collector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Forwarded-For") == "" || r.URL.Path != "/api/event" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if calls.Add(1)%2 == 0 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer collector.Close()

	got := drive(context.Background(), collector.Client(), driveConfig{collector: collector.URL, domain: "load.example.com", visitors: 3, duration: 100 * time.Millisecond, concurrency: 4})

	rejected := 0
	for _, s := range got.samples {
		if s.status == http.StatusTooManyRequests {
			rejected++
		}
	}
	if len(got.samples) == 0 || got.acceptedTotal()+rejected != len(got.samples) || len(got.accepted) > 3 {
		t.Errorf("samples %d, accepted %d, rejected %d, visitors %d", len(got.samples), got.acceptedTotal(), rejected, len(got.accepted))
	}
}

func TestDrive_UnreachableCollector_RecordsTransportErrors(t *testing.T) {
	got := drive(context.Background(), http.DefaultClient, driveConfig{collector: "http://127.0.0.1:1", domain: "load.example.com", visitors: 1, duration: 50 * time.Millisecond, concurrency: 1})

	if got.acceptedTotal() != 0 {
		t.Errorf("accepted %d from an unreachable collector", got.acceptedTotal())
	}
	for _, s := range got.samples {
		if s.status != 0 {
			t.Errorf("status %d, want transport error", s.status)
		}
	}
}
