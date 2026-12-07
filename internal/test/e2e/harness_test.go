//go:build integration

package e2e

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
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
	binaryPackage       = "github.com/UrielJaloto/quiet-analytics/cmd/quiet"
	defaultPostgresURL  = "postgres://quiet:quiet@localhost:5432/postgres?sslmode=disable"
	defaultClickHouse   = "clickhouse://quiet:quiet@localhost:9000/default"
	defaultKafkaBrokers = "localhost:9092"
	startTimeout        = 20 * time.Second
	stopTimeout         = 60 * time.Second
	password            = "correct-horse-battery"
	chromeDesktop       = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Safari/537.36"
)

var (
	binary         string
	coverDirectory string
	databaseURL    string
	clickHouseURL  string
	csrfPattern    = regexp.MustCompile(`name="csrf_token" value="([^"]+)"`)
)

func TestMain(m *testing.M) {
	os.Exit(runSuite(m))
}

func runSuite(m *testing.M) int {
	directory, err := os.MkdirTemp("", "quiet-e2e-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(directory)
	cleanup, err := prepareSuite(directory)
	defer cleanup()
	if err != nil {
		fmt.Fprintln(os.Stderr, "preparing the e2e suite:", err)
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

func prepareSuite(directory string) (func(), error) {
	var cleanups []func()
	cleanup := func() {
		for index := len(cleanups) - 1; index >= 0; index-- {
			cleanups[index]()
		}
	}
	coverDirectory = filepath.Join(directory, "cover")
	if err := os.MkdirAll(coverDirectory, 0o755); err != nil {
		return cleanup, err
	}
	binary = filepath.Join(directory, executableName("quiet"))
	if output, err := exec.Command("go", "build", "-cover", "-covermode=atomic", "-coverpkg="+modulePattern, "-o", binary, binaryPackage).CombinedOutput(); err != nil {
		return cleanup, fmt.Errorf("build quiet: %w\n%s", err, output)
	}
	var drop func()
	var err error
	if databaseURL, drop, err = createPostgresDatabase(); err != nil {
		return cleanup, err
	}
	cleanups = append(cleanups, drop)
	if clickHouseURL, drop, err = createClickHouseDatabase(); err != nil {
		return cleanup, err
	}
	cleanups = append(cleanups, drop)
	topic := uniqueName()
	cleanups = append(cleanups, func() { deleteTopics(topic) })
	if result := runQuiet(storesEnv(topic, uniqueName()), "migrate"); result.code != 0 {
		return cleanup, fmt.Errorf("migrate: exit %d\n%s%s", result.code, result.stdout, result.stderr)
	}
	return cleanup, nil
}

func executableName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func envOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func uniqueName() string {
	raw := make([]byte, 8)
	rand.Read(raw)
	return "quiet_test_" + hex.EncodeToString(raw)
}

func uniqueHex() string {
	raw := make([]byte, 6)
	rand.Read(raw)
	return hex.EncodeToString(raw)
}

func kafkaBrokers() []string {
	return strings.Split(envOr("QUIET_TEST_KAFKA_BROKERS", defaultKafkaBrokers), ",")
}

func withPath(raw, name string) (string, error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	parsed.Path = "/" + name
	return parsed.String(), nil
}

func postgresExec(databaseURL, sql string, arguments ...any) error {
	connection, err := pgx.Connect(context.Background(), databaseURL)
	if err != nil {
		return err
	}
	defer connection.Close(context.Background())
	_, err = connection.Exec(context.Background(), sql, arguments...)
	return err
}

func createPostgresDatabase() (string, func(), error) {
	admin := envOr("QUIET_TEST_DATABASE_URL", defaultPostgresURL)
	name := uniqueName()
	if err := postgresExec(admin, "CREATE DATABASE "+name); err != nil {
		return "", func() {}, err
	}
	drop := func() { postgresExec(admin, "DROP DATABASE "+name+" WITH (FORCE)") }
	databaseURL, err := withPath(admin, name)
	return databaseURL, drop, err
}

func clickHouseExec(dsn, query string) error {
	connection, err := clickhouse.NewConn(dsn)
	if err != nil {
		return err
	}
	defer connection.Close()
	return connection.Exec(context.Background(), query)
}

func createClickHouseDatabase() (string, func(), error) {
	admin := envOr("QUIET_TEST_CLICKHOUSE_URL", defaultClickHouse)
	name := uniqueName()
	if err := clickHouseExec(admin, "CREATE DATABASE "+name); err != nil {
		return "", func() {}, err
	}
	drop := func() { clickHouseExec(admin, "DROP DATABASE IF EXISTS "+name+" SYNC") }
	dsn, err := withPath(admin, name)
	return dsn, drop, err
}

func freshPostgresDatabase(t *testing.T) string {
	t.Helper()
	fresh, drop, err := createPostgresDatabase()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(drop)
	return fresh
}

func deleteTopics(topics ...string) {
	client, err := kgo.NewClient(kgo.SeedBrokers(kafkaBrokers()...))
	if err != nil {
		return
	}
	defer client.Close()
	kadm.NewClient(client).DeleteTopics(context.Background(), topics...)
}

func storesEnv(topic, group string) []string {
	return []string{
		"QUIET_DATABASE_URL=" + databaseURL,
		"QUIET_CLICKHOUSE_URL=" + clickHouseURL,
		"QUIET_KAFKA_BROKERS=" + strings.Join(kafkaBrokers(), ","),
		"QUIET_KAFKA_TOPIC=" + topic,
		"QUIET_KAFKA_GROUP=" + group,
		"QUIET_KAFKA_PARTITIONS=1",
	}
}

type result struct {
	stdout string
	stderr string
	code   int
}

func quietCommand(ctx context.Context, environment []string, arguments ...string) *exec.Cmd {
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

func runQuiet(environment []string, arguments ...string) result {
	ctx, cancel := context.WithTimeout(context.Background(), stopTimeout)
	defer cancel()
	command := quietCommand(ctx, environment, arguments...)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	command.Run()
	return result{stdout: stdout.String(), stderr: stderr.String(), code: command.ProcessState.ExitCode()}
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
	Collector   string
	API         string
	Metrics     string
	environment []string
	command     *exec.Cmd
	stdout      *lockedBuffer
	done        chan struct{}
	stopped     bool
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

func stackEnvironment(t *testing.T, extraEnvironment ...string) []string {
	t.Helper()
	topic := uniqueName()
	t.Cleanup(func() { deleteTopics(topic) })
	environment := append(storesEnv(topic, uniqueName()),
		"QUIET_COLLECTOR_ADDR="+freeAddr(t),
		"QUIET_API_ADDR="+freeAddr(t),
		"QUIET_METRICS_ADDR="+freeAddr(t),
		"QUIET_ENRICH_FLUSH_INTERVAL=200ms",
		"QUIET_GEOIP_PATH="+os.Getenv("QUIET_TEST_GEOIP_PATH"),
		"QUIET_TRUSTED_PROXIES=127.0.0.1/32,::1/128",
		"QUIET_SHUTDOWN_TIMEOUT=10s",
	)
	return append(environment, extraEnvironment...)
}

func migratedEnvironment(t *testing.T, extraEnvironment ...string) []string {
	t.Helper()
	environment := stackEnvironment(t, extraEnvironment...)
	if migrated := runQuiet(environment, "migrate"); migrated.code != 0 {
		t.Fatalf("migrate: exit %d\n%s%s", migrated.code, migrated.stdout, migrated.stderr)
	}
	return environment
}

func startStack(t *testing.T, extraEnvironment ...string) *stack {
	t.Helper()
	return startProcess(t, migratedEnvironment(t, extraEnvironment...))
}

func startProcess(t *testing.T, environment []string, roles ...string) *stack {
	t.Helper()
	running := &stack{environment: environment, stdout: &lockedBuffer{}, done: make(chan struct{})}
	running.Collector = "http://" + valueOf(environment, "QUIET_COLLECTOR_ADDR")
	running.API = "http://" + valueOf(environment, "QUIET_API_ADDR")
	running.Metrics = "http://" + valueOf(environment, "QUIET_METRICS_ADDR")
	running.command = quietCommand(context.Background(), environment, roles...)
	running.command.Stdout, running.command.Stderr = running.stdout, running.stdout
	procstop.Configure(running.command)
	if err := running.command.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { running.command.Wait(); close(running.done) }()
	t.Cleanup(func() {
		if !running.stopped {
			running.stop(t)
		}
	})
	running.waitHealthy(t, roles)
	return running
}

func valueOf(environment []string, name string) string {
	value := ""
	for _, entry := range environment {
		if found, ok := strings.CutPrefix(entry, name+"="); ok {
			value = found
		}
	}
	return value
}

func (s *stack) waitHealthy(t *testing.T, roles []string) {
	t.Helper()
	targets := []string{s.Metrics + "/metrics"}
	if len(roles) == 0 || contains(roles, "collector") {
		targets = append(targets, s.Collector+"/healthz")
	}
	if len(roles) == 0 || contains(roles, "api") {
		targets = append(targets, s.API+"/healthz")
	}
	for _, target := range targets {
		eventually(t, startTimeout, func() bool {
			response, err := http.Get(target)
			if err != nil {
				return false
			}
			response.Body.Close()
			return response.StatusCode == http.StatusOK
		})
	}
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func (s *stack) stop(t *testing.T) int {
	t.Helper()
	s.stopped = true
	http.DefaultTransport.(*http.Transport).CloseIdleConnections()
	if err := procstop.Stop(s.command.Process); err != nil {
		t.Errorf("stop quiet: %v", err)
		s.command.Process.Kill()
	}
	select {
	case <-s.done:
	case <-time.After(stopTimeout):
		s.command.Process.Kill()
		<-s.done
		t.Errorf("quiet did not stop within %s", stopTimeout)
	}
	code := s.command.ProcessState.ExitCode()
	if code != 0 {
		t.Errorf("quiet exited %d\n%s", code, s.stdout.String())
	}
	return code
}

func (s *stack) kill(t *testing.T) {
	t.Helper()
	s.stopped = true
	s.command.Process.Kill()
	<-s.done
}

func eventually(t *testing.T, timeout time.Duration, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatalf("condition not met within %s", timeout)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

type response struct {
	status int
	header http.Header
	body   string
}

func do(t *testing.T, client *http.Client, request *http.Request) response {
	t.Helper()
	answer, err := client.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v", request.Method, request.URL, err)
	}
	defer answer.Body.Close()
	body, _ := io.ReadAll(answer.Body)
	return response{status: answer.StatusCode, header: answer.Header, body: string(body)}
}

func fetch(t *testing.T, target string) response {
	t.Helper()
	request, _ := http.NewRequest(http.MethodGet, target, nil)
	return do(t, http.DefaultClient, request)
}

type browser struct {
	t            *testing.T
	base         string
	client       *http.Client
	csrf         string
	jar          *cookiejar.Jar
	forwardedFor string
}

func newBrowser(t *testing.T, base string) *browser {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &browser{t: t, base: base, client: client, jar: jar}
}

func (b *browser) send(request *http.Request) response {
	b.t.Helper()
	if b.forwardedFor != "" {
		request.Header.Set("X-Forwarded-For", b.forwardedFor)
	}
	return b.remember(do(b.t, b.client, request))
}

func (b *browser) remember(reply response) response {
	if match := csrfPattern.FindStringSubmatch(reply.body); match != nil {
		b.csrf = match[1]
	}
	return reply
}

func (b *browser) get(path string) response {
	b.t.Helper()
	request, _ := http.NewRequest(http.MethodGet, b.base+path, nil)
	return b.send(request)
}

func (b *browser) postForm(path string, values url.Values) response {
	b.t.Helper()
	if b.csrf != "" && values.Get("csrf_token") == "" {
		values.Set("csrf_token", b.csrf)
	}
	return b.postRaw(path, values)
}

func (b *browser) postRaw(path string, values url.Values) response {
	b.t.Helper()
	request, _ := http.NewRequest(http.MethodPost, b.base+path, strings.NewReader(values.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return b.send(request)
}

func (b *browser) signUp(email string) {
	b.t.Helper()
	b.signUpWith(url.Values{"email": {email}, "password": {password}})
}

func (b *browser) signUpWith(values url.Values) {
	b.t.Helper()
	if answer := b.postForm("/signup", values); answer.status != http.StatusSeeOther {
		b.t.Fatalf("sign up %s = %d\n%s", values.Get("email"), answer.status, answer.body)
	}
	b.get("/sites")
}

func (b *browser) cookie(name string) *http.Cookie {
	parsed, _ := url.Parse(b.base)
	for _, cookie := range b.jar.Cookies(parsed) {
		if cookie.Name == name {
			return cookie
		}
	}
	return nil
}

func uniqueEmail() string {
	return "user-" + uniqueHex() + "@example.com"
}

func uniqueDomain() string {
	return "site-" + uniqueHex() + ".example.com"
}

var teamOption = regexp.MustCompile(`<option value="([^"]+)"`)

func (b *browser) firstTeamID() string {
	b.t.Helper()
	match := teamOption.FindStringSubmatch(b.get("/sites/new").body)
	if match == nil {
		b.t.Fatal("no admin team on the new site form")
	}
	return match[1]
}

func (b *browser) addSite(domain string) string {
	b.t.Helper()
	teamID := b.firstTeamID()
	answer := b.postForm("/sites/new", url.Values{"domain": {domain}, "timezone": {"UTC"}, "team_id": {teamID}})
	if answer.status != http.StatusSeeOther {
		b.t.Fatalf("add site %s = %d\n%s", domain, answer.status, answer.body)
	}
	return teamID
}

var secretPattern = regexp.MustCompile(`<pre>(qa_[A-Za-z0-9_-]+)</pre>`)

func (b *browser) createKey(teamID, name string) (string, response) {
	b.t.Helper()
	b.get("/teams/" + teamID)
	answer := b.postForm("/teams/"+teamID+"/keys", url.Values{"name": {name}})
	match := secretPattern.FindStringSubmatch(answer.body)
	if match == nil {
		return "", answer
	}
	return match[1], answer
}

type owner struct {
	browser *browser
	domain  string
	teamID  string
	key     string
}

func newOwner(t *testing.T, running *stack) *owner {
	t.Helper()
	siteOwner := &owner{browser: newBrowser(t, running.API), domain: uniqueDomain()}
	siteOwner.browser.signUp(uniqueEmail())
	siteOwner.teamID = siteOwner.browser.addSite(siteOwner.domain)
	key, answer := siteOwner.browser.createKey(siteOwner.teamID, "e2e")
	if key == "" {
		t.Fatalf("create key = %d\n%s", answer.status, answer.body)
	}
	siteOwner.key = key
	return siteOwner
}

func startWithOwner(t *testing.T, extraEnvironment ...string) (*stack, *owner) {
	t.Helper()
	environment := migratedEnvironment(t, extraEnvironment...)
	setup := startProcess(t, environment, "api")
	siteOwner := newOwner(t, setup)
	setup.stop(t)
	return startProcess(t, environment), siteOwner
}

func hitBody(domain, page, referrer string) string {
	encoded, _ := json.Marshal(map[string]any{"n": "pageview", "d": domain, "u": page, "r": referrer, "w": 1440})
	return string(encoded)
}

func sendHit(t *testing.T, running *stack, address, userAgent, body string, headers ...string) response {
	t.Helper()
	request, _ := http.NewRequest(http.MethodPost, running.Collector+"/api/event", strings.NewReader(body))
	request.Header.Set("Content-Type", "text/plain")
	request.Header.Set("X-Forwarded-For", address)
	request.Header.Set("User-Agent", userAgent)
	for index := 0; index+1 < len(headers); index += 2 {
		request.Header.Set(headers[index], headers[index+1])
	}
	return do(t, http.DefaultClient, request)
}

func pageview(t *testing.T, running *stack, address, domain, path string) {
	t.Helper()
	if answer := sendHit(t, running, address, chromeDesktop, hitBody(domain, "https://"+domain+path, "")); answer.status != http.StatusAccepted {
		t.Fatalf("pageview %s%s = %d %s", domain, path, answer.status, answer.body)
	}
}

func apiGet(t *testing.T, running *stack, key, path string) response {
	t.Helper()
	request, _ := http.NewRequest(http.MethodGet, running.API+path, nil)
	if key != "" {
		request.Header.Set("Authorization", "Bearer "+key)
	}
	return do(t, http.DefaultClient, request)
}

func aggregate(t *testing.T, running *stack, key, domain, query string) map[string]int64 {
	t.Helper()
	answer := apiGet(t, running, key, "/api/v1/stats/aggregate?site_id="+domain+"&period=day"+query)
	if answer.status != http.StatusOK {
		t.Fatalf("aggregate = %d %s", answer.status, answer.body)
	}
	var decoded struct {
		Results map[string]struct {
			Value int64 `json:"value"`
		} `json:"results"`
	}
	if err := json.Unmarshal([]byte(answer.body), &decoded); err != nil {
		t.Fatal(err)
	}
	values := make(map[string]int64, len(decoded.Results))
	for name, metric := range decoded.Results {
		values[name] = metric.Value
	}
	return values
}

func breakdown(t *testing.T, running *stack, key, domain, property, query string) []map[string]any {
	t.Helper()
	answer := apiGet(t, running, key, "/api/v1/stats/breakdown?site_id="+domain+"&period=day&property="+property+query)
	if answer.status != http.StatusOK {
		t.Fatalf("breakdown = %d %s", answer.status, answer.body)
	}
	var decoded struct {
		Results []map[string]any `json:"results"`
	}
	if err := json.Unmarshal([]byte(answer.body), &decoded); err != nil {
		t.Fatal(err)
	}
	return decoded.Results
}

func waitForPageviews(t *testing.T, running *stack, key, domain string, want int64) {
	t.Helper()
	eventually(t, startTimeout, func() bool { return aggregate(t, running, key, domain, "")["pageviews"] == want })
}

func metricValue(t *testing.T, running *stack, series string) float64 {
	t.Helper()
	for _, line := range strings.Split(fetch(t, running.Metrics+"/metrics").body, "\n") {
		if value, found := strings.CutPrefix(line, series+" "); found {
			number, _ := strconv.ParseFloat(value, 64)
			return number
		}
	}
	return 0
}

type smtpFake struct {
	host     string
	port     string
	mutex    sync.Mutex
	messages []string
}

func newSMTPFake(t *testing.T) *smtpFake {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	host, port, _ := net.SplitHostPort(listener.Addr().String())
	fake := &smtpFake{host: host, port: port}
	go fake.serve(listener)
	return fake
}

func (f *smtpFake) env() []string {
	return []string{"QUIET_SMTP_HOST=" + f.host, "QUIET_SMTP_PORT=" + f.port}
}

func (f *smtpFake) serve(listener net.Listener) {
	for {
		connection, err := listener.Accept()
		if err != nil {
			return
		}
		go f.converse(connection)
	}
}

func (f *smtpFake) converse(connection net.Conn) {
	defer connection.Close()
	reader := bufio.NewReader(connection)
	reply := func(line string) { connection.Write([]byte(line + "\r\n")) }
	reply("220 fake")
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		switch command := strings.ToUpper(strings.TrimSpace(line)); {
		case command == "DATA":
			reply("354 go")
			f.store(readData(reader))
			reply("250 queued")
		case command == "QUIT":
			reply("221 bye")
			return
		default:
			reply("250 ok")
		}
	}
}

func readData(reader *bufio.Reader) string {
	var data strings.Builder
	for {
		line, err := reader.ReadString('\n')
		if err != nil || line == ".\r\n" {
			return data.String()
		}
		data.WriteString(line)
	}
}

func (f *smtpFake) store(message string) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.messages = append(f.messages, message)
}

func (f *smtpFake) linkTo(t *testing.T, recipient, kind string) string {
	t.Helper()
	pattern := regexp.MustCompile(`/` + kind + `/[A-Za-z0-9_-]+`)
	var link string
	eventually(t, startTimeout, func() bool {
		f.mutex.Lock()
		defer f.mutex.Unlock()
		for _, message := range f.messages {
			if strings.Contains(message, recipient) {
				link = pattern.FindString(strings.ReplaceAll(message, "=\r\n", ""))
			}
		}
		return link != ""
	})
	return link
}
