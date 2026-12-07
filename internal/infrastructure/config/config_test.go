package config

import (
	"errors"
	"log/slog"
	"net/netip"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
)

func lookupIn(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func TestLoad_Defaults(t *testing.T) {
	settings, err := Load(lookupIn(nil))

	if err != nil {
		t.Fatalf("Load = %v", err)
	}
	checks := map[string][2]any{
		"collector addr": {settings.Endpoints.CollectorAddr, ":8081"},
		"api addr":       {settings.Endpoints.APIAddr, ":8080"},
		"metrics addr":   {settings.Endpoints.MetricsAddr, ":9090"},
		"base url":       {settings.Endpoints.BaseURL.String(), "http://localhost:8080"},
		"collector url":  {settings.Endpoints.CollectorURL.String(), "http://localhost:8081"},
		"database url":   {settings.Stores.DatabaseURL, "postgres://quiet:quiet@localhost:5432/quiet?sslmode=disable"},
		"clickhouse url": {settings.Stores.ClickHouseURL, "clickhouse://quiet:quiet@localhost:9000/quiet"},
		"brokers":        {settings.Kafka.Brokers, []string{"localhost:9092"}},
		"topic":          {settings.Kafka.Topic, "events.raw"},
		"group":          {settings.Kafka.Group, "quiet-enricher"},
		"partitions":     {settings.Kafka.Partitions, int32(6)},
		"batch":          {settings.Enrichment.BatchSize, 1000},
		"flush":          {settings.Enrichment.FlushInterval, 2 * time.Second},
		"geoip":          {settings.Enrichment.GeoIPPath, ""},
		"proxies":        {settings.Access.TrustedProxies, []netip.Prefix(nil)},
		"registration":   {settings.Access.Registration, account.OpenRegistration},
		"smtp host":      {settings.Access.SMTP.Host, ""},
		"smtp port":      {settings.Access.SMTP.Port, 587},
		"smtp from":      {settings.Access.SMTP.From.String(), `"quiet-analytics" <noreply@localhost>`},
		"log level":      {settings.Telemetry.LogLevel, slog.LevelInfo},
		"otlp":           {settings.Telemetry.OTLPEndpoint, ""},
		"ratio":          {settings.Telemetry.TraceRatio, 0.05},
		"shutdown":       {settings.Telemetry.ShutdownTimeout, 15 * time.Second},
	}
	for name, pair := range checks {
		if !reflect.DeepEqual(pair[0], pair[1]) {
			t.Errorf("%s = %#v, want %#v", name, pair[0], pair[1])
		}
	}
}

func TestLoad_EveryVariable_Parsed(t *testing.T) {
	environment := map[string]string{
		"QUIET_COLLECTOR_ADDR":        "127.0.0.1:7001",
		"QUIET_API_ADDR":              ":7002",
		"QUIET_METRICS_ADDR":          "localhost:7003",
		"QUIET_BASE_URL":              "https://stats.example.com/",
		"QUIET_COLLECTOR_URL":         "https://collect.example.com",
		"QUIET_DATABASE_URL":          "postgres://a:b@db:5432/q",
		"QUIET_CLICKHOUSE_URL":        "clickhouse://a:b@ch:9000/q",
		"QUIET_KAFKA_BROKERS":         "k1:9092, k2:9093",
		"QUIET_KAFKA_TOPIC":           "events.test-1",
		"QUIET_KAFKA_GROUP":           "group-a",
		"QUIET_KAFKA_PARTITIONS":      "12",
		"QUIET_ENRICH_BATCH_SIZE":     "500",
		"QUIET_ENRICH_FLUSH_INTERVAL": "5s",
		"QUIET_GEOIP_PATH":            "geo.csv.gz",
		"QUIET_TRUSTED_PROXIES":       "10.0.0.0/8, fd00::/8",
		"QUIET_REGISTRATION":          "invite_only",
		"QUIET_SMTP_HOST":             "smtp.example.com",
		"QUIET_SMTP_PORT":             "2525",
		"QUIET_SMTP_USERNAME":         "user",
		"QUIET_SMTP_PASSWORD":         "pass",
		"QUIET_SMTP_FROM":             "Stats <stats@example.com>",
		"QUIET_LOG_LEVEL":             "debug",
		"QUIET_OTLP_ENDPOINT":         "http://otel:4318",
		"QUIET_TRACE_RATIO":           "0.5",
		"QUIET_SHUTDOWN_TIMEOUT":      "30s",
	}

	settings, err := Load(lookupIn(environment))

	if err != nil {
		t.Fatalf("Load = %v", err)
	}
	checks := map[string][2]any{
		"collector addr": {settings.Endpoints.CollectorAddr, "127.0.0.1:7001"},
		"api addr":       {settings.Endpoints.APIAddr, ":7002"},
		"metrics addr":   {settings.Endpoints.MetricsAddr, "localhost:7003"},
		"base url":       {settings.Endpoints.BaseURL.String(), "https://stats.example.com/"},
		"collector url":  {settings.Endpoints.CollectorURL.String(), "https://collect.example.com"},
		"database url":   {settings.Stores.DatabaseURL, "postgres://a:b@db:5432/q"},
		"clickhouse url": {settings.Stores.ClickHouseURL, "clickhouse://a:b@ch:9000/q"},
		"brokers":        {settings.Kafka.Brokers, []string{"k1:9092", "k2:9093"}},
		"topic":          {settings.Kafka.Topic, "events.test-1"},
		"group":          {settings.Kafka.Group, "group-a"},
		"partitions":     {settings.Kafka.Partitions, int32(12)},
		"batch":          {settings.Enrichment.BatchSize, 500},
		"flush":          {settings.Enrichment.FlushInterval, 5 * time.Second},
		"geoip":          {settings.Enrichment.GeoIPPath, "geo.csv.gz"},
		"proxies":        {settings.Access.TrustedProxies, []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("fd00::/8")}},
		"registration":   {settings.Access.Registration, account.InviteOnlyRegistration},
		"smtp":           {[]any{settings.Access.SMTP.Host, settings.Access.SMTP.Port, settings.Access.SMTP.Username, settings.Access.SMTP.Password}, []any{"smtp.example.com", 2525, "user", "pass"}},
		"smtp from":      {settings.Access.SMTP.From.String(), `"Stats" <stats@example.com>`},
		"log level":      {settings.Telemetry.LogLevel, slog.LevelDebug},
		"otlp":           {settings.Telemetry.OTLPEndpoint, "http://otel:4318"},
		"ratio":          {settings.Telemetry.TraceRatio, 0.5},
		"shutdown":       {settings.Telemetry.ShutdownTimeout, 30 * time.Second},
	}
	for name, pair := range checks {
		if !reflect.DeepEqual(pair[0], pair[1]) {
			t.Errorf("%s = %#v, want %#v", name, pair[0], pair[1])
		}
	}
}

func TestLoad_InvalidValues_NameVariable(t *testing.T) {
	cases := [][2]string{
		{"QUIET_API_ADDR", "8080"},
		{"QUIET_API_ADDR", ":0"},
		{"QUIET_API_ADDR", ":65536"},
		{"QUIET_BASE_URL", "ftp://x"},
		{"QUIET_BASE_URL", "http://x/a"},
		{"QUIET_BASE_URL", "http://x?a=1"},
		{"QUIET_BASE_URL", "http:///"},
		{"QUIET_COLLECTOR_URL", "http://[::1"},
		{"QUIET_KAFKA_BROKERS", ","},
		{"QUIET_KAFKA_TOPIC", "a/b"},
		{"QUIET_KAFKA_TOPIC", strings.Repeat("a", 250)},
		{"QUIET_KAFKA_PARTITIONS", "0"},
		{"QUIET_KAFKA_PARTITIONS", "257"},
		{"QUIET_KAFKA_PARTITIONS", "six"},
		{"QUIET_ENRICH_BATCH_SIZE", "100001"},
		{"QUIET_ENRICH_FLUSH_INTERVAL", "50ms"},
		{"QUIET_ENRICH_FLUSH_INTERVAL", "61s"},
		{"QUIET_ENRICH_FLUSH_INTERVAL", "soon"},
		{"QUIET_TRUSTED_PROXIES", "10.0.0.0/33"},
		{"QUIET_REGISTRATION", "closed"},
		{"QUIET_SMTP_PORT", "0"},
		{"QUIET_SMTP_FROM", "nobody"},
		{"QUIET_LOG_LEVEL", "trace"},
		{"QUIET_TRACE_RATIO", "1.5"},
		{"QUIET_TRACE_RATIO", "-0.1"},
		{"QUIET_TRACE_RATIO", "half"},
		{"QUIET_SHUTDOWN_TIMEOUT", "500ms"},
	}
	for _, testCase := range cases {
		_, err := Load(lookupIn(map[string]string{testCase[0]: testCase[1]}))

		if !errors.Is(err, ErrInvalidValue) || !strings.HasPrefix(err.Error(), testCase[0]+": ") {
			t.Errorf("%s=%q: Load = %v, want %s: invalid value", testCase[0], testCase[1], err, testCase[0])
		}
	}
}

func TestLoad_FirstInvalidVariableIsReported(t *testing.T) {
	_, err := Load(lookupIn(map[string]string{"QUIET_API_ADDR": "x", "QUIET_LOG_LEVEL": "trace"}))

	if err == nil || err.Error() != "QUIET_API_ADDR: invalid value" {
		t.Errorf("Load = %v, want QUIET_API_ADDR: invalid value", err)
	}
}

func TestLoad_Limits_Accepted(t *testing.T) {
	cases := [][2]string{
		{"QUIET_KAFKA_PARTITIONS", "1"},
		{"QUIET_KAFKA_PARTITIONS", "256"},
		{"QUIET_ENRICH_BATCH_SIZE", "1"},
		{"QUIET_ENRICH_BATCH_SIZE", "100000"},
		{"QUIET_ENRICH_FLUSH_INTERVAL", "100ms"},
		{"QUIET_ENRICH_FLUSH_INTERVAL", "60s"},
		{"QUIET_TRACE_RATIO", "0"},
		{"QUIET_TRACE_RATIO", "1"},
		{"QUIET_SHUTDOWN_TIMEOUT", "1s"},
		{"QUIET_SHUTDOWN_TIMEOUT", "120s"},
		{"QUIET_SMTP_PORT", "65535"},
	}
	for _, testCase := range cases {
		if _, err := Load(lookupIn(map[string]string{testCase[0]: testCase[1]})); err != nil {
			t.Errorf("%s=%s: Load = %v, want nil", testCase[0], testCase[1], err)
		}
	}
}

func TestConfig_SecureCookies(t *testing.T) {
	cases := map[string]bool{"https://a.example": true, "http://a.example": false}
	for baseURL, want := range cases {
		settings, err := Load(lookupIn(map[string]string{"QUIET_BASE_URL": baseURL}))

		if err != nil || settings.SecureCookies() != want {
			t.Errorf("%s: SecureCookies = %v, %v; want %v", baseURL, settings.SecureCookies(), err, want)
		}
	}
}
