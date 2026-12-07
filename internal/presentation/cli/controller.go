package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"slices"
	"syscall"

	"github.com/UrielJaloto/quiet-analytics/internal/services/runtime"
)

const (
	Usage          = "usage: quiet [collector] [enricher] [api] | migrate | version"
	commandMigrate = "migrate"
	commandVersion = "version"
	exitSuccess    = 0
	exitFailure    = 1
	exitUsage      = 2
)

var (
	errUsage = errors.New(Usage)
	allRoles = []string{"collector", "enricher", "api"}
)

type Application interface {
	Serve(ctx context.Context, roles []string) error
	Migrate(ctx context.Context) (runtime.Migration, error)
}

type Output struct {
	Stdout io.Writer
	Stderr io.Writer
	Log    *slog.Logger
}

type Controller struct {
	application Application
	output      Output
	version     string
}

func NewController(application Application, output Output, version string) *Controller {
	return &Controller{application: application, output: output, version: version}
}

func (c *Controller) Run(ctx context.Context, arguments []string) int {
	if isCommand(arguments, commandVersion) {
		fmt.Fprintln(c.output.Stdout, c.version)
		return exitSuccess
	}
	if isCommand(arguments, commandMigrate) {
		return c.migrate(ctx)
	}
	roles, err := parseRoles(arguments)
	if err != nil {
		fmt.Fprintln(c.output.Stderr, Usage)
		return exitUsage
	}
	return c.serve(ctx, roles)
}

func (c *Controller) migrate(ctx context.Context) int {
	migration, err := c.application.Migrate(ctx)
	if err != nil {
		return c.reportFailure(err)
	}
	c.output.Log.Info("migrated", slog.Int("postgres", migration.Postgres), slog.Int("clickhouse", migration.ClickHouse), slog.Bool("topic_created", migration.TopicCreated))
	return exitSuccess
}

func (c *Controller) serve(ctx context.Context, roles []string) int {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := c.application.Serve(ctx, roles); err != nil {
		return c.reportFailure(err)
	}
	return exitSuccess
}

func (c *Controller) reportFailure(err error) int {
	c.output.Log.Error("error", slog.String("error", err.Error()))
	return exitFailure
}

func isCommand(arguments []string, command string) bool {
	return len(arguments) == 1 && arguments[0] == command
}

func parseRoles(arguments []string) ([]string, error) {
	if len(arguments) == 0 {
		return allRoles, nil
	}
	var roles []string
	for _, argument := range arguments {
		if !slices.Contains(allRoles, argument) || slices.Contains(roles, argument) {
			return nil, errUsage
		}
		roles = append(roles, argument)
	}
	return roles, nil
}
