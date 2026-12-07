//go:build integration

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/UrielJaloto/quiet-analytics/internal/infrastructure/clickhouse"
	"github.com/UrielJaloto/quiet-analytics/internal/test/procstop"
)

const (
	modulePattern       = "github.com/UrielJaloto/quiet-analytics/..."
	defaultPostgresURL  = "postgres://quiet:quiet@localhost:5432/postgres?sslmode=disable"
	defaultClickHouse   = "clickhouse://quiet:quiet@localhost:9000/quiet"
	defaultKafkaBrokers = "localhost:9092"
	startTimeout        = 20 * time.Second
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
	coverDirectory = filepath.Join(directory, "cover")
	if err := os.MkdirAll(coverDirectory, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "creating coverage directory:", err)
		return 1
	}
	code := m.Run()
	if err := mergeCoverage(coverDirectory, os.Getenv("QUIET_E2E_COVERDIR")); err != nil {
		fmt.Fprintln(os.Stderr, "merging process coverage:", err)
		return 1
	}
	return code
}

func mergeCoverage(runs, target string) error {
	if target == "" {
		return nil
	}
	entries, err := os.ReadDir(runs)
	if err != nil {
		return err
	}
	inputs := make([]string, 0, len(entries))
	for _, entry := range entries {
		inputs = append(inputs, filepath.Join(runs, entry.Name()))
	}
	if len(inputs) == 0 {
		return nil
	}
	if output, err := exec.Command("go", "tool", "covdata", "merge", "-i="+strings.Join(inputs, ","), "-o="+target).CombinedOutput(); err != nil {
		return fmt.Errorf("%w\n%s", err, output)
	}
	return nil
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

func TestMain_AllRoles_ServeHealth(t *testing.T) {
	stack := startStack(t, buildBinary(t, "quiet"))

	for _, path := range []string{stack.collector + "/healthz", stack.api + "/healthz", stack.api + "/readyz"} {
		if status, _ := fetch(t, path); status != http.StatusOK {
			t.Errorf("GET %s = %d, want 200", path, status)
		}
	}
	if _, body := fetch(t, stack.metrics+"/metrics"); !strings.Contains(body, "quiet_events_received_total") {
		t.Errorf("metrics lack the ingest counter: %s", body)
	}
}

func TestMain_SIGTERM_ExitsZero(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("SIGTERM is not available on Windows")
	}
	stack := startStack(t, buildBinary(t, "quiet"))

	if err := stack.command.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}

	if code := stack.wait(t); code != 0 {
		t.Errorf("exit = %d, want 0\n%s", code, stack.output.String())
	}
}

func TestMain_RoleFailure_ExitsOne(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	binary := buildBinary(t, "quiet")
	environment := append(migratedEnvironment(t, binary), "QUIET_API_ADDR="+occupied.Addr().String(), "QUIET_OTLP_ENDPOINT=http://"+silentEndpoint(t), "QUIET_TRACE_RATIO=1")

	result := runBinary(t, binary, environment)

	if result.code != 1 || !strings.Contains(result.stdout, `"level":"ERROR"`) || !strings.Contains(result.stdout, `"msg":"flush traces"`) {
		t.Errorf("exit = %d, stdout %s", result.code, result.stdout)
	}
}

func TestMain_SingleRole(t *testing.T) {
	stack := startStack(t, buildBinary(t, "quiet"), "collector")

	if status, _ := fetch(t, stack.collector+"/healthz"); status != http.StatusOK {
		t.Errorf("collector healthz = %d", status)
	}
	if _, err := http.Get(stack.api + "/healthz"); err == nil {
		t.Error("the api port must stay closed when only the collector runs")
	}
}

func TestMain_CollectorNeedsReachableDatabase(t *testing.T) {
	environment := append(stackEnvironment(t), "QUIET_DATABASE_URL=postgres://quiet:quiet@127.0.0.1:1/quiet?sslmode=disable&connect_timeout=2")

	if result := runBinary(t, buildBinary(t, "quiet"), environment, "collector"); result.code != 1 {
		t.Errorf("exit = %d, want 1", result.code)
	}
}

func TestMain_BrokenRoleDependencies_ExitOne(t *testing.T) {
	cases := map[string][]string{
		"geoip file":     {"QUIET_GEOIP_PATH=" + filepath.Join(t.TempDir(), "missing.csv"), "collector"},
		"clickhouse":     {"QUIET_CLICKHOUSE_URL=clickhouse://quiet:quiet@127.0.0.1:1/quiet?dial_timeout=2s", "enricher"},
		"site directory": {"QUIET_DATABASE_URL=" + emptyDatabase(t), "collector"},
		"otlp endpoint":  {"QUIET_OTLP_ENDPOINT=http://%zz", "api"},
		"clickhouse url": {"QUIET_CLICKHOUSE_URL=clickhouse://%zz", "api"},
	}
	binary := buildBinary(t, "quiet")
	for name, input := range cases {
		result := runBinary(t, binary, append(migratedEnvironment(t, binary), input[0]), input[1:]...)

		if result.code != 1 {
			t.Errorf("%s: exit %d, want 1\n%s%s", name, result.code, result.stdout, result.stderr)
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

func TestMain_BackgroundFailures_AreLogged(t *testing.T) {
	binary := buildBinary(t, "quiet")
	environment := migratedEnvironment(t, binary)
	postgresExec(t, valueOf(environment, "QUIET_DATABASE_URL"), "DROP TABLE salts")
	produceRecord(t, valueOf(environment, "QUIET_KAFKA_TOPIC"), []byte("not an event"))

	stack := startStackWith(t, binary, environment, "collector", "enricher")

	for _, want := range []string{`"msg":"forget salts"`, `"msg":"invalid record"`} {
		if !eventually(func() bool { return strings.Contains(stack.output.String(), want) }) {
			t.Errorf("output lacks %s\n%s", want, stack.output.String())
		}
	}
}

func silentEndpoint(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var held []net.Conn
	accepted := make(chan struct{})
	go func() {
		defer close(accepted)
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			held = append(held, connection)
		}
	}()
	t.Cleanup(func() {
		listener.Close()
		<-accepted
		for _, connection := range held {
			connection.Close()
		}
	})
	return listener.Addr().String()
}

func eventually(condition func() bool) bool {
	deadline := time.Now().Add(startTimeout)
	for time.Now().Before(deadline) {
		if condition() {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

func produceRecord(t *testing.T, topic string, value []byte) {
	t.Helper()
	client, err := kgo.NewClient(kgo.SeedBrokers(strings.Split(kafkaBrokers(), ",")...), kgo.DefaultProduceTopic(topic))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if err := client.ProduceSync(context.Background(), &kgo.Record{Value: value}).FirstErr(); err != nil {
		t.Fatal(err)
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
	arguments := append([]string{"build", "-cover", "-covermode=atomic", "-coverpkg=" + modulePattern, "-o", path}, flags...)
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
	command := exec.CommandContext(ctx, binary, arguments...)
	command.Env = append(append(os.Environ(), "GOCOVERDIR="+processCoverDirectory()), environment...)
	return command
}

func processCoverDirectory() string {
	directory, err := os.MkdirTemp(coverDirectory, "run-")
	if err != nil {
		return coverDirectory
	}
	return directory
}

func runBinary(t *testing.T, binary string, environment []string, arguments ...string) result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), runTimeout)
	defer cancel()
	process := command(ctx, binary, environment, arguments...)
	var stdout, stderr bytes.Buffer
	process.Stdout, process.Stderr = &stdout, &stderr
	var exitErr *exec.ExitError
	if err := process.Run(); err != nil && !errors.As(err, &exitErr) {
		t.Fatalf("running quiet: %v", err)
	}
	return result{stdout: stdout.String(), stderr: stderr.String(), code: process.ProcessState.ExitCode()}
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	return line
}

type lockedBuffer struct {
	mutex  sync.Mutex
	buffer bytes.Buffer
}

func (b *lockedBuffer) Write(data []byte) (int, error) {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return b.buffer.Write(data)
}

func (b *lockedBuffer) String() string {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return b.buffer.String()
}

type stack struct {
	collector string
	api       string
	metrics   string
	command   *exec.Cmd
	output    *lockedBuffer
	done      chan struct{}
}

func startStack(t *testing.T, binary string, roles ...string) *stack {
	t.Helper()
	return startStackWith(t, binary, migratedEnvironment(t, binary), roles...)
}

func startStackWith(t *testing.T, binary string, environment []string, roles ...string) *stack {
	t.Helper()
	running := &stack{collector: "http://" + valueOf(environment, "QUIET_COLLECTOR_ADDR"), api: "http://" + valueOf(environment, "QUIET_API_ADDR"), metrics: "http://" + valueOf(environment, "QUIET_METRICS_ADDR"), output: &lockedBuffer{}, done: make(chan struct{})}
	running.command = command(context.Background(), binary, environment, roles...)
	running.command.Stdout, running.command.Stderr = running.output, running.output
	procstop.Configure(running.command)
	if err := running.command.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { running.command.Wait(); close(running.done) }()
	t.Cleanup(func() { running.stop(t) })
	running.waitHealthy(t)
	return running
}

func (s *stack) waitHealthy(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(startTimeout)
	for time.Now().Before(deadline) {
		if response, err := http.Get(s.metrics + "/metrics"); err == nil {
			response.Body.Close()
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("stack not healthy within %s\n%s", startTimeout, s.output.String())
}

func (s *stack) stop(t *testing.T) {
	t.Helper()
	if err := procstop.Stop(s.command.Process); err != nil {
		t.Errorf("stop quiet: %v", err)
		s.command.Process.Kill()
	}
	if code := s.wait(t); code != 0 {
		t.Errorf("quiet exited %d after the stop signal\n%s", code, s.output.String())
	}
}

func (s *stack) wait(t *testing.T) int {
	t.Helper()
	select {
	case <-s.done:
		return s.command.ProcessState.ExitCode()
	case <-time.After(runTimeout):
		t.Fatal("quiet did not stop")
		return -1
	}
}

func fetch(t *testing.T, target string) (int, string) {
	t.Helper()
	deadline := time.Now().Add(startTimeout)
	for {
		response, err := http.Get(target)
		if err == nil {
			defer response.Body.Close()
			body, _ := io.ReadAll(response.Body)
			return response.StatusCode, string(body)
		}
		if time.Now().After(deadline) {
			t.Fatalf("GET %s: %v", target, err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func valueOf(environment []string, name string) string {
	for _, entry := range environment {
		if value, found := strings.CutPrefix(entry, name+"="); found {
			return value
		}
	}
	return ""
}

func migratedEnvironment(t *testing.T, binary string) []string {
	t.Helper()
	environment := stackEnvironment(t)
	if migrated := runBinary(t, binary, environment, "migrate"); migrated.code != 0 {
		t.Fatalf("migrate = %d %s %s", migrated.code, migrated.stdout, migrated.stderr)
	}
	return environment
}

func stackEnvironment(t *testing.T) []string {
	t.Helper()
	return append(storesEnv(t),
		"QUIET_COLLECTOR_ADDR="+freeAddr(t),
		"QUIET_API_ADDR="+freeAddr(t),
		"QUIET_METRICS_ADDR="+freeAddr(t),
		"QUIET_SHUTDOWN_TIMEOUT=2s",
		"QUIET_ENRICH_FLUSH_INTERVAL=200ms",
	)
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

func freeAddr(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	return listener.Addr().String()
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
	connection, err := clickhouse.NewConn(dsn)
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
