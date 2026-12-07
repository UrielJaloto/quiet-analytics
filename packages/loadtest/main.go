package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"time"
)

const (
	defaultVisitors    = 2000
	defaultDuration    = 60 * time.Second
	defaultConcurrency = 64
	defaultSettle      = 60 * time.Second
	defaultWarmup      = 35 * time.Second
	requestTimeout     = 10 * time.Second
)

type options struct {
	collector   string
	api         string
	visitors    int
	duration    time.Duration
	concurrency int
	settle      time.Duration
	warmup      time.Duration
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(parameters []string, stdout, stderr io.Writer) int {
	choices, err := parseOptions(parameters, stderr)
	if err != nil {
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := loadTest(ctx, choices, stdout); err != nil {
		fmt.Fprintln(stderr, "loadtest:", err)
		return 1
	}
	return 0
}

func parseOptions(parameters []string, stderr io.Writer) (options, error) {
	var choices options
	flags := flag.NewFlagSet("loadtest", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&choices.collector, "collector", "http://localhost:8081", "collector base URL")
	flags.StringVar(&choices.api, "api", "http://localhost:8080", "dashboard and Stats API base URL")
	flags.IntVar(&choices.visitors, "visitors", defaultVisitors, "distinct simulated visitors")
	flags.DurationVar(&choices.duration, "duration", defaultDuration, "how long to send events")
	flags.IntVar(&choices.concurrency, "concurrency", defaultConcurrency, "concurrent senders")
	flags.DurationVar(&choices.settle, "settle", defaultSettle, "longest wait for the enricher to catch up")
	flags.DurationVar(&choices.warmup, "warmup", defaultWarmup, "wait after creating the site so every collector knows it")
	err := flags.Parse(parameters)
	return choices, err
}

func loadTest(ctx context.Context, choices options, stdout io.Writer) error {
	client := &http.Client{Timeout: requestTimeout}
	target, err := setup(ctx, client, choices.api)
	if err != nil {
		return fmt.Errorf("setup: %w", err)
	}
	fmt.Fprintf(stdout, "site %s ready, waiting %s for the collectors\n", target.domain, choices.warmup)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(choices.warmup):
	}
	results := drive(ctx, client, driveConfig{
		collector:   choices.collector,
		domain:      target.domain,
		visitors:    choices.visitors,
		duration:    choices.duration,
		concurrency: choices.concurrency,
	})
	fmt.Fprint(stdout, report(results))
	stats := statsClient{http: client, base: choices.api, key: target.key, domain: target.domain, interval: 2 * time.Second}
	return verify(ctx, stats, results, choices.settle)
}
