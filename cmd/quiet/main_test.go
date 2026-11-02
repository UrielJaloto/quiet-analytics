//go:build integration

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/UrielJaloto/quiet-analytics/internal/infrastructure/clickhouse"
)

const (
	modulePattern       = "github.com/UrielJaloto/quiet-analytics/..."
	defaultPostgresURL  = "postgres://quiet:quiet@localhost:5432/postgres?sslmode=disable"
	defaultClickHouse   = "clickhouse://quiet:quiet@localhost:9000/quiet"
	defaultKafkaBrokers = "localhost:9092"
	runTimeout          = 60 * time.Second
)

var binaryDirectory, coverDirectory string

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	directory, err := os.MkdirTemp("", "quiet-main-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "creating binary directory:", err)
		return 1
	}
	defer os.RemoveAll(directory)
	binaryDirectory = directory
	coverDirectory = readEnvironment("QUIET_E2E_COVERDIR", filepath.Join(directory, "cover"))
	if err := os.MkdirAll(coverDirectory, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "creating coverage directory:", err)
		return 1
	}
	return m.Run()
}

func TestMain_Version(t *testing.T) {
	cases := map[string][]string{"dev\n": nil, "v1.2.3\n": {"-ldflags", "-X main.version=v1.2.3"}}
	for want, flags := range cases {
		binary := buildBinary(t, strings.TrimSpace(want), flags...)

		result := runBinary(t, binary, nil, "version")

		if result.stdout != want || result.code != 0 {
			t.Errorf("quiet version = %q exit %d, want %q exit 0", result.stdout, result.code, want)
		}
	}
}

func TestMain_Usage(t *testing.T) {
	binary := buildBinary(t, "quiet")
	for _, arguments := range [][]string{{"web"}, {"api", "api"}} {
		result := runBinary(t, binary, nil, arguments...)

		if firstLine(result.stderr) != "usage: quiet [collector] [enricher] [api] | migrate | version" || result.code != 2 {
			t.Errorf("quiet %v = %q exit %d", arguments, result.stderr, result.code)
		}
	}
}

func TestMain_InvalidConfig(t *testing.T) {
	result := runBinary(t, buildBinary(t, "quiet"), []string{"QUIET_API_ADDR=x"}, "migrate")

	if !strings.HasPrefix(result.stderr, "quiet: QUIET_API_ADDR") || result.code != 1 {
		t.Errorf("stderr = %q exit %d", result.stderr, result.code)
	}
}

func TestMain_Migrate_Twice(t *testing.T) {
	binary := buildBinary(t, "quiet")
	environment := storesEnv(t)

	first := runBinary(t, binary, environment, "migrate")
	second := runBinary(t, binary, environment, "migrate")

	if first.code != 0 || !strings.Contains(first.stdout, `"topic_created":true`) {
		t.Fatalf("first migrate = %d %s %s", first.code, first.stdout, first.stderr)
	}
	if second.code != 0 || !strings.Contains(second.stdout, `"postgres":0,"clickhouse":0,"topic_created":false`) {
		t.Errorf("second migrate = %d %s", second.code, second.stdout)
	}
}

func TestMain_Migrate_Unreachable(t *testing.T) {
	cases := map[string]string{
		"postgres":   "QUIET_DATABASE_URL=postgres://quiet:quiet@127.0.0.1:1/quiet?sslmode=disable&connect_timeout=2",
		"clickhouse": "QUIET_CLICKHOUSE_URL=clickhouse://quiet:quiet@127.0.0.1:1/quiet?dial_timeout=2s",
		"kafka":      "QUIET_KAFKA_BROKERS=127.0.0.1:1",
	}
	binary := buildBinary(t, "quiet")
	for name, broken := range cases {
		result := runBinary(t, binary, append(storesEnv(t), broken), "migrate")

		if result.code != 1 || !strings.Contains(result.stdout, `"level":"ERROR"`) {
			t.Errorf("%s: exit %d, stdout %s", name, result.code, result.stdout)
		}
	}
}

func TestMain_Migrate_IncompatibleHistory(t *testing.T) {
	binary := buildBinary(t, "quiet")
	cases := map[string]func(environment []string){
		"postgres": func(environment []string) {
			postgresExec(t, valueOf(environment, "QUIET_DATABASE_URL"), "CREATE TABLE schema_migrations (id int)")
		},
		"clickhouse": func(environment []string) {
			clickHouseExec(t, valueOf(environment, "QUIET_CLICKHOUSE_URL"), "CREATE TABLE schema_migrations (id UInt8) ENGINE = Memory")
		},
	}
	for name, breakIt := range cases {
		environment := storesEnv(t)
		breakIt(environment)

		if result := runBinary(t, binary, environment, "migrate"); result.code != 1 {
			t.Errorf("%s: exit %d, want 1", name, result.code)
		}
	}
}

type result struct {
	stdout string
	stderr string
	code   int
}

func buildBinary(t *testing.T, name string, flags ...string) string {
	t.Helper()
	path := filepath.Join(binaryDirectory, executableName(name))
	if _, err := os.Stat(path); err == nil {
		return path
	}
	arguments := append([]string{"build", "-cover", "-coverpkg=" + modulePattern, "-o", path}, flags...)
	build := exec.Command("go", append(arguments, ".")...)
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building quiet: %v\n%s", err, output)
	}
	return path
}

func executableName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func command(ctx context.Context, binary string, environment []string, arguments ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, binary, arguments...)
	cmd.Env = append(append(os.Environ(), "GOCOVERDIR="+coverDirectory), environment...)
	return cmd
}

func runBinary(t *testing.T, binary string, environment []string, arguments ...string) result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), runTimeout)
	defer cancel()
	cmd := command(ctx, binary, environment, arguments...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	var exitErr *exec.ExitError
	if err := cmd.Run(); err != nil && !errors.As(err, &exitErr) {
		t.Fatalf("running quiet: %v", err)
	}
	return result{stdout: stdout.String(), stderr: stderr.String(), code: cmd.ProcessState.ExitCode()}
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

func valueOf(environment []string, name string) string {
	for _, entry := range environment {
		if value, found := strings.CutPrefix(entry, name+"="); found {
			return value
		}
	}
	return ""
}

func storesEnv(t *testing.T) []string {
	t.Helper()
	topic := uniqueName(t)
	t.Cleanup(func() { deleteTopic(topic) })
	return []string{
		"QUIET_DATABASE_URL=" + emptyDatabase(t),
		"QUIET_CLICKHOUSE_URL=" + clickHouseDatabase(t),
		"QUIET_KAFKA_BROKERS=" + kafkaBrokers(),
		"QUIET_KAFKA_TOPIC=" + topic,
		"QUIET_KAFKA_GROUP=" + uniqueName(t),
		"QUIET_KAFKA_PARTITIONS=1",
	}
}

func uniqueName(t *testing.T) string {
	t.Helper()
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	return "quiet_test_" + hex.EncodeToString(raw)
}

func readEnvironment(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func kafkaBrokers() string {
	return readEnvironment("QUIET_TEST_KAFKA_BROKERS", defaultKafkaBrokers)
}

func emptyDatabase(t *testing.T) string {
	t.Helper()
	admin := readEnvironment("QUIET_TEST_DATABASE_URL", defaultPostgresURL)
	name := uniqueName(t)
	postgresExec(t, admin, "CREATE DATABASE "+name)
	t.Cleanup(func() { postgresExec(t, admin, "DROP DATABASE "+name+" WITH (FORCE)") })
	return withPath(t, admin, name)
}

func postgresExec(t *testing.T, databaseURL, sql string) {
	t.Helper()
	connection, err := pgx.Connect(context.Background(), databaseURL)
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	defer connection.Close(context.Background())
	if _, err := connection.Exec(context.Background(), sql); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func clickHouseDatabase(t *testing.T) string {
	t.Helper()
	admin := readEnvironment("QUIET_TEST_CLICKHOUSE_URL", defaultClickHouse)
	name := uniqueName(t)
	clickHouseExec(t, admin, "CREATE DATABASE "+name)
	t.Cleanup(func() { clickHouseExec(t, admin, "DROP DATABASE IF EXISTS "+name+" SYNC") })
	return withPath(t, admin, name)
}

func clickHouseExec(t *testing.T, dsn, query string) {
	t.Helper()
	connection, err := clickhouse.Open(context.Background(), dsn)
	if err != nil {
		t.Fatalf("connect clickhouse: %v", err)
	}
	defer connection.Close()
	if err := connection.Exec(context.Background(), query); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

func withPath(t *testing.T, raw, name string) string {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	parsed.Path = "/" + name
	return parsed.String()
}

func deleteTopic(topic string) {
	client, err := kgo.NewClient(kgo.SeedBrokers(strings.Split(kafkaBrokers(), ",")...))
	if err != nil {
		return
	}
	defer client.Close()
	kadm.NewClient(client).DeleteTopics(context.Background(), topic)
}
