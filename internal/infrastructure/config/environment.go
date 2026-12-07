package config

import (
	"fmt"
	"log/slog"
	"net"
	"net/mail"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
)

type environment struct {
	getenv func(string) string
	err    error
}

func (e *environment) loadEndpoints(settings *Config) {
	settings.Endpoints.CollectorAddr = e.addr("QUIET_COLLECTOR_ADDR", defaultCollectorAddr)
	settings.Endpoints.APIAddr = e.addr("QUIET_API_ADDR", defaultAPIAddr)
	settings.Endpoints.MetricsAddr = e.addr("QUIET_METRICS_ADDR", defaultMetricsAddr)
	settings.Endpoints.BaseURL = e.httpURL("QUIET_BASE_URL", defaultBaseURL)
	settings.Endpoints.CollectorURL = e.httpURL("QUIET_COLLECTOR_URL", defaultCollectorURL)
}

func (e *environment) loadStores(settings *Config) {
	settings.Stores.DatabaseURL = e.text("QUIET_DATABASE_URL", defaultDatabaseURL)
	settings.Stores.ClickHouseURL = e.text("QUIET_CLICKHOUSE_URL", defaultClickHouseURL)
	settings.Kafka.Brokers = e.brokers("QUIET_KAFKA_BROKERS", defaultKafkaBrokers)
	settings.Kafka.Topic = e.topic("QUIET_KAFKA_TOPIC", defaultKafkaTopic)
	settings.Kafka.Group = e.text("QUIET_KAFKA_GROUP", defaultKafkaGroup)
	settings.Kafka.Partitions = int32(e.intRange("QUIET_KAFKA_PARTITIONS", defaultKafkaPartitions, kafkaPartitionBounds))
}

func (e *environment) loadEnrichment(settings *Config) {
	settings.Enrichment.BatchSize = e.intRange("QUIET_ENRICH_BATCH_SIZE", defaultEnrichBatchSize, enrichBatchSizeBounds)
	settings.Enrichment.FlushInterval = e.durationRange("QUIET_ENRICH_FLUSH_INTERVAL", defaultEnrichFlushInterval, enrichFlushIntervalBounds)
	settings.Enrichment.GeoIPPath = e.text("QUIET_GEOIP_PATH", "")
	settings.Access.TrustedProxies = e.prefixes("QUIET_TRUSTED_PROXIES")
}

func (e *environment) loadAccess(settings *Config) {
	settings.Access.Registration = e.registration("QUIET_REGISTRATION", defaultRegistration)
	settings.Access.SMTP = SMTP{
		Host:     e.text("QUIET_SMTP_HOST", ""),
		Port:     e.intRange("QUIET_SMTP_PORT", defaultSMTPPort, smtpPortBounds),
		Username: e.text("QUIET_SMTP_USERNAME", ""),
		Password: e.text("QUIET_SMTP_PASSWORD", ""),
		From:     e.address("QUIET_SMTP_FROM", defaultSMTPFrom),
	}
}

func (e *environment) loadTelemetry(settings *Config) {
	settings.Telemetry.LogLevel = e.logLevel("QUIET_LOG_LEVEL", defaultLogLevel)
	settings.Telemetry.OTLPEndpoint = e.text("QUIET_OTLP_ENDPOINT", "")
	settings.Telemetry.TraceRatio = e.ratio("QUIET_TRACE_RATIO", defaultTraceRatio)
	settings.Telemetry.ShutdownTimeout = e.durationRange("QUIET_SHUTDOWN_TIMEOUT", defaultShutdownTimeout, shutdownTimeoutBounds)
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

func (e *environment) intRange(name string, fallback int, limits bounds[int]) int {
	value := e.getenv(name)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || !limits.contain(parsed) {
		e.reject(name)
	}
	return parsed
}

func (e *environment) durationRange(name string, fallback time.Duration, limits bounds[time.Duration]) time.Duration {
	value := e.getenv(name)
	if value == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil || !limits.contain(parsed) {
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
