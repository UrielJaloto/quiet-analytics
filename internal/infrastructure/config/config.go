package config

import (
	"errors"
	"log/slog"
	"net/mail"
	"net/netip"
	"net/url"
	"regexp"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
)

const (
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

type bounds[T int | time.Duration] struct {
	lower T
	upper T
}

func (b bounds[T]) contain(value T) bool {
	return value >= b.lower && value <= b.upper
}

var (
	kafkaPartitionBounds      = bounds[int]{lower: 1, upper: 256}
	enrichBatchSizeBounds     = bounds[int]{lower: 1, upper: 100000}
	smtpPortBounds            = bounds[int]{lower: 1, upper: maximumPort}
	enrichFlushIntervalBounds = bounds[time.Duration]{lower: 100 * time.Millisecond, upper: 60 * time.Second}
	shutdownTimeoutBounds     = bounds[time.Duration]{lower: time.Second, upper: 120 * time.Second}
)

var ErrInvalidValue = errors.New("invalid value")

var (
	topicPattern = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,249}$`)
	logLevels    = map[string]slog.Level{"debug": slog.LevelDebug, "info": slog.LevelInfo, "warn": slog.LevelWarn, "error": slog.LevelError}
)

type SMTP struct {
	Host     string
	Port     int
	Username string
	Password string
	From     *mail.Address
}

type Endpoints struct {
	CollectorAddr string
	APIAddr       string
	MetricsAddr   string
	BaseURL       *url.URL
	CollectorURL  *url.URL
}

type Stores struct {
	DatabaseURL   string
	ClickHouseURL string
}

type Kafka struct {
	Brokers    []string
	Topic      string
	Group      string
	Partitions int32
}

type Enrichment struct {
	BatchSize     int
	FlushInterval time.Duration
	GeoIPPath     string
}

type Access struct {
	TrustedProxies []netip.Prefix
	Registration   account.Registration
	SMTP           SMTP
}

type Telemetry struct {
	LogLevel        slog.Level
	OTLPEndpoint    string
	TraceRatio      float64
	ShutdownTimeout time.Duration
}

type Config struct {
	Endpoints  Endpoints
	Stores     Stores
	Kafka      Kafka
	Enrichment Enrichment
	Access     Access
	Telemetry  Telemetry
}

func (c Config) SecureCookies() bool {
	return c.Endpoints.BaseURL.Scheme == httpsScheme
}

func Load(getenv func(string) string) (Config, error) {
	variables := &environment{getenv: getenv}
	var settings Config
	variables.loadEndpoints(&settings)
	variables.loadStores(&settings)
	variables.loadEnrichment(&settings)
	variables.loadAccess(&settings)
	variables.loadTelemetry(&settings)
	if variables.err != nil {
		return Config{}, variables.err
	}
	return settings, nil
}
