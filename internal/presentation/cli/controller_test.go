package cli

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/UrielJaloto/quiet-analytics/internal/services/runtime"
)

type applicationSpy struct {
	served     []string
	serveErr   error
	migration  runtime.Migration
	migrateErr error
}

func (a *applicationSpy) Serve(_ context.Context, roles []string) error {
	a.served = roles
	return a.serveErr
}

func (a *applicationSpy) Migrate(context.Context) (runtime.Migration, error) {
	return a.migration, a.migrateErr
}

type outputs struct {
	stdout, stderr, log bytes.Buffer
}

func runController(application *applicationSpy, arguments ...string) (int, *outputs) {
	written := &outputs{}
	output := Output{Stdout: &written.stdout, Stderr: &written.stderr, Log: slog.New(slog.NewJSONHandler(&written.log, nil))}
	return NewController(application, output, "v1.2.3").Run(context.Background(), arguments), written
}

func TestRun_Version_PrintsIt(t *testing.T) {
	code, written := runController(&applicationSpy{}, "version")

	if code != 0 || written.stdout.String() != "v1.2.3\n" {
		t.Errorf("version = %d %q, want 0 and v1.2.3", code, written.stdout.String())
	}
}

func TestRun_BadArguments_PrintUsage(t *testing.T) {
	for _, arguments := range [][]string{{"web"}, {"api", "api"}, {"migrate", "api"}, {"version", "migrate"}} {
		code, written := runController(&applicationSpy{}, arguments...)

		if code != 2 || written.stderr.String() != Usage+"\n" {
			t.Errorf("%v = %d %q, want 2 and the usage line", arguments, code, written.stderr.String())
		}
	}
}

func TestRun_SelectsRoles(t *testing.T) {
	cases := map[string][]string{"": allRoles, "collector": {"collector"}, "api enricher": {"api", "enricher"}}
	for arguments, want := range cases {
		application := &applicationSpy{}

		code, _ := runController(application, strings.Fields(arguments)...)

		if code != 0 || !slices.Equal(application.served, want) {
			t.Errorf("%q served %v exit %d, want %v exit 0", arguments, application.served, code, want)
		}
	}
}

func TestRun_ServeFails_LogsAndExitsOne(t *testing.T) {
	code, written := runController(&applicationSpy{serveErr: errors.New("api: port taken")})

	if code != 1 || !strings.Contains(written.log.String(), `"level":"ERROR","msg":"error","error":"api: port taken"`) {
		t.Errorf("exit %d, log %s", code, written.log.String())
	}
}

func TestRun_Migrate_LogsCounts(t *testing.T) {
	application := &applicationSpy{migration: runtime.Migration{Postgres: 2, ClickHouse: 1, TopicCreated: true}}

	code, written := runController(application, "migrate")

	if code != 0 || !strings.Contains(written.log.String(), `"msg":"migrated","postgres":2,"clickhouse":1,"topic_created":true`) {
		t.Errorf("exit %d, log %s", code, written.log.String())
	}
}

func TestRun_MigrateFails_ExitsOne(t *testing.T) {
	code, written := runController(&applicationSpy{migrateErr: errors.New("connect postgres: refused")}, "migrate")

	if code != 1 || !strings.Contains(written.log.String(), `"error":"connect postgres: refused"`) {
		t.Errorf("exit %d, log %s", code, written.log.String())
	}
}
