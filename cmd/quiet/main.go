package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	_ "time/tzdata"

	"github.com/UrielJaloto/quiet-analytics/internal/infrastructure/clickhouse"
	"github.com/UrielJaloto/quiet-analytics/internal/infrastructure/config"
	"github.com/UrielJaloto/quiet-analytics/internal/infrastructure/kafka"
	"github.com/UrielJaloto/quiet-analytics/internal/infrastructure/postgres"
)

const (
	exitFailure = 1
	exitUsage   = 2
)

var version = "dev"

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Getenv, os.Stdout, os.Stderr))
}

func run(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	cfg, err := config.Load(args, getenv)
	if errors.Is(err, config.ErrUsage) {
		fmt.Fprintln(stderr, config.Usage)
		return exitUsage
	}
	if err != nil {
		fmt.Fprintf(stderr, "quiet: %v\n", err)
		return exitFailure
	}
	if cfg.Command == config.Version {
		fmt.Fprintln(stdout, version)
		return 0
	}
	log := slog.New(slog.NewJSONHandler(stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(log)
	if cfg.Command != config.Migrate {
		return 0
	}
	if err := migrate(ctx, cfg, log); err != nil {
		log.Error("error", slog.String("error", err.Error()))
		return exitFailure
	}
	return 0
}

func migrate(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	pool, err := postgres.Connect(ctx, cfg.DatabaseURL, nil)
	if err != nil {
		return err
	}
	defer pool.Close()
	applied, err := postgres.Migrate(ctx, pool)
	if err != nil {
		return err
	}
	connection, err := clickhouse.Open(ctx, cfg.ClickHouseURL)
	if err != nil {
		return err
	}
	defer connection.Close()
	created, err := clickhouse.Migrate(ctx, connection)
	if err != nil {
		return err
	}
	topicCreated, err := kafka.EnsureTopic(ctx, cfg.KafkaBrokers, cfg.KafkaTopic, cfg.KafkaPartitions)
	if err != nil {
		return err
	}
	log.Info("migrated", slog.Int("postgres", applied), slog.Int("clickhouse", created), slog.Bool("topic_created", topicCreated))
	return nil
}
