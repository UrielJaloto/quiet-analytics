package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/mail"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
)

const (
	Run     Command = "run"
	Migrate Command = "migrate"
	Version Command = "version"
)

const Usage = "usage: quiet [collector] [enricher] [api] | migrate | version"

const (
	roleCollector = "collector"
	roleEnricher  = "enricher"
	roleAPI       = "api"
	listSeparator = ","
	httpsScheme   = "https"
	maximumPort   = 65535
)

const (
	defaultCollectorAddr       = ":8081"
	defaultAPIAddr             = ":8080"
	defaultMetricsAddr         = ":9090"
	defaultBaseURL             = "http://localhost:8080"
	defaultCollectorURL        = "http://localhost:8081"
	defaultDatabaseURL         = "postgres://quiet:quiet@localhost:5432/quiet?sslmode=disable"
	defaultClickHouseURL       = "clickhouse://quiet:quiet@localhost:9000/quiet"
	defaultKafkaBrokers        = "localhost:9092"
	defaultKafkaTopic          = "events.raw"
	defaultKafkaGroup          = "quiet-enricher"
	defaultKafkaPartitions     = 6
	defaultEnrichBatchSize     = 1000
	defaultEnrichFlushInterval = 2 * time.Second
	defaultRegistration        = string(account.OpenRegistration)
	defaultSMTPPort            = 587
	defaultSMTPFrom            = "quiet-analytics <noreply@localhost>"
	defaultLogLevel            = "info"
	defaultTraceRatio          = 0.05
	defaultShutdownTimeout     = 15 * time.Second
)

const (
	minimumKafkaPartitions     = 1
	maximumKafkaPartitions     = 256
	minimumEnrichBatchSize     = 1
	maximumEnrichBatchSize     = 100000
	minimumEnrichFlushInterval = 100 * time.Millisecond
	maximumEnrichFlushInterval = 60 * time.Second
	minimumShutdownTimeout     = time.Second
	maximumShutdownTimeout     = 120 * time.Second
)

var (
	ErrUsage        = errors.New(Usage)
	ErrInvalidValue = errors.New("invalid value")
)

var (
	topicPattern = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,249}$`)
	logLevels    = map[string]slog.Level{"debug": slog.LevelDebug, "info": slog.LevelInfo, "warn": slog.LevelWarn, "error": slog.LevelError}
)

type Command string

type Roles struct {
	Collector bool
	Enricher  bool
	API       bool
}

type SMTP struct {
	Host     string
	Port     int
	Username string
	Password string
	From     *mail.Address
}

type Config struct {
	Command             Command
	Roles               Roles
	CollectorAddr       string
	APIAddr             string
	MetricsAddr         string
	BaseURL             *url.URL
	CollectorURL        *url.URL
	DatabaseURL         string
	ClickHouseURL       string
	KafkaBrokers        []string
	KafkaTopic          string
	KafkaGroup          string
	KafkaPartitions     int32
	EnrichBatchSize     int
	EnrichFlushInterval time.Duration
	GeoIPPath           string
	TrustedProxies      []netip.Prefix
	Registration        account.Registration
	SMTP                SMTP
	LogLevel            slog.Level
	OTLPEndpoint        string
	TraceRatio          float64
	ShutdownTimeout     time.Duration
}

func (c Config) SecureCookies() bool {
	return c.BaseURL.Scheme == httpsScheme
}

func Load(args []string, getenv func(string) string) (Config, error) {
	command, roles, err := parseCommand(args)
	if err != nil {
		return Config{}, err
	}
	if command == Version {
		return Config{Command: Version}, nil
	}
	env := &environment{getenv: getenv}
	settings := Config{Command: command, Roles: roles}
	env.loadEndpoints(&settings)
	env.loadStores(&settings)
	env.loadEnrichment(&settings)
	env.loadAccess(&settings)
	env.loadTelemetry(&settings)
	if env.err != nil {
		return Config{}, env.err
	}
	return settings, nil
}

func parseCommand(args []string) (Command, Roles, error) {
	if len(args) == 0 {
		return Run, Roles{Collector: true, Enricher: true, API: true}, nil
	}
	if len(args) == 1 && (args[0] == string(Migrate) || args[0] == string(Version)) {
		return Command(args[0]), Roles{}, nil
	}
	roles, err := parseRoles(args)
	if err != nil {
		return "", Roles{}, err
	}
	return Run, roles, nil
}

func parseRoles(args []string) (Roles, error) {
	var roles Roles
	selected := map[string]*bool{roleCollector: &roles.Collector, roleEnricher: &roles.Enricher, roleAPI: &roles.API}
	for _, arg := range args {
		flag, isRole := selected[arg]
		if !isRole || *flag {
			return Roles{}, ErrUsage
		}
		*flag = true
	}
	return roles, nil
}

type environment struct {
	getenv func(string) string
	err    error
}

func (e *environment) loadEndpoints(settings *Config) {
	settings.CollectorAddr = e.addr("QUIET_COLLECTOR_ADDR", defaultCollectorAddr)
	settings.APIAddr = e.addr("QUIET_API_ADDR", defaultAPIAddr)
	settings.MetricsAddr = e.addr("QUIET_METRICS_ADDR", defaultMetricsAddr)
	settings.BaseURL = e.httpURL("QUIET_BASE_URL", defaultBaseURL)
	settings.CollectorURL = e.httpURL("QUIET_COLLECTOR_URL", defaultCollectorURL)
}

func (e *environment) loadStores(settings *Config) {
	settings.DatabaseURL = e.text("QUIET_DATABASE_URL", defaultDatabaseURL)
	settings.ClickHouseURL = e.text("QUIET_CLICKHOUSE_URL", defaultClickHouseURL)
	settings.KafkaBrokers = e.brokers("QUIET_KAFKA_BROKERS", defaultKafkaBrokers)
	settings.KafkaTopic = e.topic("QUIET_KAFKA_TOPIC", defaultKafkaTopic)
	settings.KafkaGroup = e.text("QUIET_KAFKA_GROUP", defaultKafkaGroup)
	settings.KafkaPartitions = int32(e.intRange("QUIET_KAFKA_PARTITIONS", defaultKafkaPartitions, minimumKafkaPartitions, maximumKafkaPartitions))
}

func (e *environment) loadEnrichment(settings *Config) {
	settings.EnrichBatchSize = e.intRange("QUIET_ENRICH_BATCH_SIZE", defaultEnrichBatchSize, minimumEnrichBatchSize, maximumEnrichBatchSize)
	settings.EnrichFlushInterval = e.durationRange("QUIET_ENRICH_FLUSH_INTERVAL", defaultEnrichFlushInterval, minimumEnrichFlushInterval, maximumEnrichFlushInterval)
	settings.GeoIPPath = e.text("QUIET_GEOIP_PATH", "")
	settings.TrustedProxies = e.prefixes("QUIET_TRUSTED_PROXIES")
}

func (e *environment) loadAccess(settings *Config) {
	settings.Registration = e.registration("QUIET_REGISTRATION", defaultRegistration)
	settings.SMTP = SMTP{
		Host:     e.text("QUIET_SMTP_HOST", ""),
		Port:     e.intRange("QUIET_SMTP_PORT", defaultSMTPPort, 1, maximumPort),
		Username: e.text("QUIET_SMTP_USERNAME", ""),
		Password: e.text("QUIET_SMTP_PASSWORD", ""),
		From:     e.address("QUIET_SMTP_FROM", defaultSMTPFrom),
	}
}

func (e *environment) loadTelemetry(settings *Config) {
	settings.LogLevel = e.logLevel("QUIET_LOG_LEVEL", defaultLogLevel)
	settings.OTLPEndpoint = e.text("QUIET_OTLP_ENDPOINT", "")
	settings.TraceRatio = e.ratio("QUIET_TRACE_RATIO", defaultTraceRatio)
	settings.ShutdownTimeout = e.durationRange("QUIET_SHUTDOWN_TIMEOUT", defaultShutdownTimeout, minimumShutdownTimeout, maximumShutdownTimeout)
}

func (e *environment) text(name, fallback string) string {
	if value := e.getenv(name); value != "" {
		return value
	}
	return fallback
}

func (e *environment) reject(name string) {
	if e.err == nil {
		e.err = fmt.Errorf("%s: %w", name, ErrInvalidValue)
	}
}

func (e *environment) addr(name, fallback string) string {
	value := e.text(name, fallback)
	if !isHostPort(value) {
		e.reject(name)
	}
	return value
}

func (e *environment) httpURL(name, fallback string) *url.URL {
	parsed, err := url.Parse(e.text(name, fallback))
	if err != nil || !isBaseURL(parsed) {
		e.reject(name)
		return nil
	}
	return parsed
}

func (e *environment) brokers(name, fallback string) []string {
	var brokers []string
	for _, item := range strings.Split(e.text(name, fallback), listSeparator) {
		broker := strings.TrimSpace(item)
		if !isHostPort(broker) {
			e.reject(name)
			return nil
		}
		brokers = append(brokers, broker)
	}
	return brokers
}

func (e *environment) topic(name, fallback string) string {
	value := e.text(name, fallback)
	if !topicPattern.MatchString(value) {
		e.reject(name)
	}
	return value
}

func (e *environment) intRange(name string, fallback, lower, upper int) int {
	value := e.getenv(name)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < lower || parsed > upper {
		e.reject(name)
	}
	return parsed
}

func (e *environment) durationRange(name string, fallback, lower, upper time.Duration) time.Duration {
	value := e.getenv(name)
	if value == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil || parsed < lower || parsed > upper {
		e.reject(name)
	}
	return parsed
}

func (e *environment) prefixes(name string) []netip.Prefix {
	value := e.getenv(name)
	if value == "" {
		return nil
	}
	var prefixes []netip.Prefix
	for _, item := range strings.Split(value, listSeparator) {
		prefix, err := netip.ParsePrefix(strings.TrimSpace(item))
		if err != nil {
			e.reject(name)
			return nil
		}
		prefixes = append(prefixes, prefix)
	}
	return prefixes
}

func (e *environment) registration(name, fallback string) account.Registration {
	parsed, err := account.ParseRegistration(e.text(name, fallback))
	if err != nil {
		e.reject(name)
	}
	return parsed
}

func (e *environment) address(name, fallback string) *mail.Address {
	parsed, err := mail.ParseAddress(e.text(name, fallback))
	if err != nil {
		e.reject(name)
	}
	return parsed
}

func (e *environment) logLevel(name, fallback string) slog.Level {
	level, isKnown := logLevels[e.text(name, fallback)]
	if !isKnown {
		e.reject(name)
	}
	return level
}

func (e *environment) ratio(name string, fallback float64) float64 {
	value := e.getenv(name)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil || parsed < 0 || parsed > 1 {
		e.reject(name)
	}
	return parsed
}

func isHostPort(value string) bool {
	_, port, err := net.SplitHostPort(value)
	if err != nil {
		return false
	}
	number, err := strconv.Atoi(port)
	return err == nil && number >= 1 && number <= maximumPort
}

func isBaseURL(address *url.URL) bool {
	isHTTP := address.Scheme == "http" || address.Scheme == httpsScheme
	return isHTTP && address.Host != "" && isBareOrigin(address)
}

func isBareOrigin(address *url.URL) bool {
	return (address.Path == "" || address.Path == "/") && address.RawQuery == ""
}
