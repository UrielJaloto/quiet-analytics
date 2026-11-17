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

func run(args []string, stdout, stderr io.Writer) int {
	opts, err := parseOptions(args, stderr)
	if err != nil {
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := loadTest(ctx, opts, stdout); err != nil {
		fmt.Fprintln(stderr, "loadtest:", err)
		return 1
	}
	return 0
}

func parseOptions(args []string, stderr io.Writer) (options, error) {
	var opts options
	flags := flag.NewFlagSet("loadtest", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&opts.collector, "collector", "http://localhost:8081", "collector base URL")
	flags.StringVar(&opts.api, "api", "http://localhost:8080", "dashboard and Stats API base URL")
	flags.IntVar(&opts.visitors, "visitors", 2000, "distinct simulated visitors")
	flags.DurationVar(&opts.duration, "duration", 60*time.Second, "how long to send events")
	flags.IntVar(&opts.concurrency, "concurrency", 64, "concurrent senders")
	flags.DurationVar(&opts.settle, "settle", 60*time.Second, "longest wait for the enricher to catch up")
	flags.DurationVar(&opts.warmup, "warmup", 35*time.Second, "wait after creating the site so every collector knows it")
	err := flags.Parse(args)
	return opts, err
}

func loadTest(ctx context.Context, opts options, stdout io.Writer) error {
	client := &http.Client{Timeout: 10 * time.Second}
	target, err := setup(ctx, client, opts.api)
	if err != nil {
		return fmt.Errorf("setup: %w", err)
	}
	fmt.Fprintf(stdout, "site %s ready, waiting %s for the collectors\n", target.domain, opts.warmup)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(opts.warmup):
	}
	results := drive(ctx, client, driveConfig{
		collector:   opts.collector,
		domain:      target.domain,
		visitors:    opts.visitors,
		duration:    opts.duration,
		concurrency: opts.concurrency,
	})
	fmt.Fprint(stdout, report(results))
	stats := statsClient{http: client, base: opts.api, key: target.key, domain: target.domain, interval: 2 * time.Second}
	return verify(ctx, stats, results, opts.settle)
}
