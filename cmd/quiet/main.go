package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel/trace"

	"github.com/UrielJaloto/quiet-analytics/internal/infrastructure/clickhouse"
	"github.com/UrielJaloto/quiet-analytics/internal/infrastructure/config"
	"github.com/UrielJaloto/quiet-analytics/internal/infrastructure/geoip"
	"github.com/UrielJaloto/quiet-analytics/internal/infrastructure/httpserver"
	"github.com/UrielJaloto/quiet-analytics/internal/infrastructure/identifier"
	"github.com/UrielJaloto/quiet-analytics/internal/infrastructure/kafka"
	"github.com/UrielJaloto/quiet-analytics/internal/infrastructure/metrics"
	"github.com/UrielJaloto/quiet-analytics/internal/infrastructure/passwordhash"
	"github.com/UrielJaloto/quiet-analytics/internal/infrastructure/postgres"
	"github.com/UrielJaloto/quiet-analytics/internal/infrastructure/ratelimit"
	"github.com/UrielJaloto/quiet-analytics/internal/infrastructure/secret"
	"github.com/UrielJaloto/quiet-analytics/internal/infrastructure/sessionstore"
	"github.com/UrielJaloto/quiet-analytics/internal/infrastructure/sitedirectory"
	"github.com/UrielJaloto/quiet-analytics/internal/infrastructure/smtpmail"
	"github.com/UrielJaloto/quiet-analytics/internal/infrastructure/systemclock"
	"github.com/UrielJaloto/quiet-analytics/internal/infrastructure/tracing"
	"github.com/UrielJaloto/quiet-analytics/internal/infrastructure/useragent"
	"github.com/UrielJaloto/quiet-analytics/internal/presentation/cli"
	"github.com/UrielJaloto/quiet-analytics/internal/presentation/collect"
	"github.com/UrielJaloto/quiet-analytics/internal/presentation/dashboard"
	"github.com/UrielJaloto/quiet-analytics/internal/presentation/middleware"
	"github.com/UrielJaloto/quiet-analytics/internal/presentation/statsapi"
	"github.com/UrielJaloto/quiet-analytics/internal/services/account"
	"github.com/UrielJaloto/quiet-analytics/internal/services/apikey"
	"github.com/UrielJaloto/quiet-analytics/internal/services/auth"
	"github.com/UrielJaloto/quiet-analytics/internal/services/client"
	"github.com/UrielJaloto/quiet-analytics/internal/services/enrich"
	"github.com/UrielJaloto/quiet-analytics/internal/services/ingest"
	"github.com/UrielJaloto/quiet-analytics/internal/services/invitation"
	"github.com/UrielJaloto/quiet-analytics/internal/services/recovery"
	"github.com/UrielJaloto/quiet-analytics/internal/services/registration"
	"github.com/UrielJaloto/quiet-analytics/internal/services/report"
	"github.com/UrielJaloto/quiet-analytics/internal/services/runtime"
	"github.com/UrielJaloto/quiet-analytics/internal/services/site"
	"github.com/UrielJaloto/quiet-analytics/internal/services/team"
	"github.com/UrielJaloto/quiet-analytics/internal/services/visitor"
)

const (
	exitFailure          = 1
	tracerName           = "quiet-analytics"
	eventBodyLimit       = 4096
	directoryRefresh     = 30 * time.Second
	saltForgetInterval   = time.Hour
	sessionSweepInterval = time.Minute
	enrichBatchTimeout   = 10 * time.Second
)

var version = "dev"

type stores struct {
	pool       *pgxpool.Pool
	postgres   *postgres.Connection
	connection clickhouse.Conn
	clickhouse *clickhouse.Connection
}

type components struct {
	settings config.Config
	log      *slog.Logger
	clock    systemclock.Clock
	provider trace.TracerProvider
	registry *prometheus.Registry
	requests *metrics.HTTPRecorder
	stores   stores
	ids      *identifier.Generator
}

func main() {
	settings, err := config.Load(os.Getenv)
	stopOnFailure(err)
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: settings.Telemetry.LogLevel}))
	slog.SetDefault(log)
	application, err := newApplication(settings, log)
	stopOnFailure(err)
	output := cli.Output{Stdout: os.Stdout, Stderr: os.Stderr, Log: log}
	os.Exit(cli.NewController(application, output, version).Run(context.Background(), os.Args[1:]))
}

func stopOnFailure(err error) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "quiet: %v\n", err)
		os.Exit(exitFailure)
	}
}

func newApplication(settings config.Config, log *slog.Logger) (*runtime.RuntimeService, error) {
	provider, shutdownTracing, err := tracing.NewProvider(context.Background(), settings.Telemetry.OTLPEndpoint, settings.Telemetry.TraceRatio, version)
	if err != nil {
		return nil, err
	}
	pool, poolErr := postgres.NewPool(settings.Stores.DatabaseURL, tracing.NewPgxTracer(provider))
	connection, connectionErr := clickhouse.NewConn(settings.Stores.ClickHouseURL)
	registry := metrics.NewRegistry()
	built := &components{
		settings: settings, log: log, provider: provider, registry: registry, requests: metrics.NewHTTPRecorder(registry),
		stores: stores{pool: pool, postgres: postgres.NewConnection(pool), connection: connection, clickhouse: clickhouse.NewConnection(connection)},
	}
	built.ids = identifier.NewGenerator(built.clock, rand.Reader)
	collector, collectorErr := built.collectorRole()
	enricher, enricherErr := built.enricherRole()
	if err := errors.Join(poolErr, connectionErr, collectorErr, enricherErr); err != nil {
		return nil, err
	}
	plan := runtime.Plan{
		Always: runtime.Role{Resources: []runtime.Resource{tracing.NewFlusher(shutdownTracing, log)}, Tasks: map[string]runtime.Task{"metrics": built.serve(settings.Endpoints.MetricsAddr, metrics.Handler(built.registry))}},
		Roles:  map[string]runtime.Role{"collector": collector, "enricher": enricher, "api": built.apiRole()},
	}
	return runtime.NewRuntimeService(plan, built.migrations(), built.clock, log), nil
}

func (c *components) migrations() runtime.Migrations {
	return runtime.Migrations{
		Resources:  []runtime.Resource{c.stores.postgres, c.stores.clickhouse},
		Postgres:   postgres.NewMigrator(c.stores.pool),
		ClickHouse: clickhouse.NewMigrator(c.stores.connection),
		Topic:      kafka.NewTopicCreator(c.settings.Kafka.Brokers, c.settings.Kafka.Topic, c.settings.Kafka.Partitions),
	}
}

func (c *components) collectorRole() (runtime.Role, error) {
	publisher, err := kafka.NewEventPublisher(c.settings.Kafka.Brokers, c.settings.Kafka.Topic, c.ids, c.provider.Tracer(tracerName))
	geography := geoip.NewDatabase(c.settings.Enrichment.GeoIPPath)
	directory := sitedirectory.NewDirectory(postgres.NewSiteRepository(c.stores.pool))
	visitors := visitor.NewVisitorService(postgres.NewSaltRepository(c.stores.pool, rand.Reader))
	ingestor := ingest.NewIngestService(directory, client.NewClientService(geography, useragent.Parser{}), visitors, publisher, c.clock)
	limiter := ratelimit.NewLimiter(ratelimit.CollectorRule(), c.clock.Now)
	router := collect.NewRouter(metrics.NewIngestCounter(ingestor, c.registry), collect.RouterMiddleware{
		Routed: c.observe("collector"),
		Outer:  c.outerMiddleware(),
		Event:  []middleware.Middleware{middleware.BodyLimit(eventBodyLimit), middleware.RateLimit(limiter, clientAddressKey)},
	})
	return runtime.Role{
		Resources: []runtime.Resource{c.stores.postgres, geography, publisher, directory},
		Tasks:     map[string]runtime.Task{"collector": c.serve(c.settings.Endpoints.CollectorAddr, router)},
		Jobs: []runtime.Job{
			{Name: "refresh sites", Interval: directoryRefresh, Run: directory.Refresh},
			{Name: "forget salts", Interval: saltForgetInterval, Run: func(ctx context.Context) error { return visitors.Forget(ctx, c.clock.Now()) }},
		},
	}, err
}

func (c *components) enricherRole() (runtime.Role, error) {
	sessions := sessionstore.NewStore()
	consumer, err := kafka.NewEventConsumer(kafka.ConsumerConfig{
		Brokers: c.settings.Kafka.Brokers, Topic: c.settings.Kafka.Topic, Group: c.settings.Kafka.Group,
		BatchSize: c.settings.Enrichment.BatchSize, FlushInterval: c.settings.Enrichment.FlushInterval,
		BatchTimeout: enrichBatchTimeout, Clock: c.clock,
		OnRevoked: sessions.Clear,
		OnInvalid: func(err error) { c.log.Warn("invalid record", slog.String("error", err.Error())) },
	}, c.provider.Tracer(tracerName))
	enricher := enrich.NewEnrichService(metrics.NewSessionCounter(sessions, c.registry), clickhouse.NewEventWriter(c.stores.connection, c.provider.Tracer(tracerName)), c.ids)
	counted := metrics.NewEnrichCounter(enricher, c.registry)
	return runtime.Role{
		Resources: []runtime.Resource{c.stores.clickhouse, consumer},
		Tasks:     map[string]runtime.Task{"enricher": func(ctx context.Context) error { return consumer.Run(ctx, counted) }},
		Jobs:      []runtime.Job{{Name: "sweep sessions", Interval: sessionSweepInterval, Run: func(context.Context) error { enricher.Sweep(c.clock.Now()); return nil }}},
	}, err
}

func (c *components) apiRole() runtime.Role {
	teams := postgres.NewTeamRepository(c.stores.pool)
	tokens := secret.NewGenerator(rand.Reader)
	tracer := c.provider.Tracer(tracerName)
	sites := site.NewSiteService(postgres.NewSiteRepository(c.stores.pool), teams, clickhouse.NewEventEraser(c.stores.connection))
	keys := apikey.NewAPIKeyService(postgres.NewAPIKeyRepository(c.stores.pool), teams, tokens, c.clock)
	reports := report.NewReportService(sites, clickhouse.NewStatsReader(c.stores.connection, tracer), c.clock)
	teamService := team.NewTeamService(teams, teams)
	invitations := invitation.NewInvitationService(postgres.NewInvitationRepository(c.stores.pool), teams, tokens, c.mailer(), c.clock)
	dependencies := c.accountDependencies(tokens)
	dependencies.Accounts.Invitations, dependencies.Workspace.Inviter = invitations, invitations
	dependencies.Workspace.Sites, dependencies.Workspace.Teams = sites, teamService
	dependencies.Workspace.TeamManager, dependencies.Workspace.MemberManager = teamService, teamService
	dependencies.Workspace.Reports, dependencies.Workspace.KeyManager = reports, keys
	dependencies.Operations.Pingers = []dashboard.Pinger{c.stores.pool, c.stores.connection}
	dependencies.Operations.Stats = statsapi.NewRouter(keys, reports, statsapi.RouterMiddleware{Limiter: ratelimit.NewLimiter(ratelimit.StatsKeyRule(), c.clock.Now)})
	dependencies.Operations.StatsRoutes = statsapi.Routes
	options := dashboard.Options{SecureCookies: c.settings.SecureCookies(), BaseURL: c.settings.Endpoints.BaseURL.String(), CollectorURL: c.settings.Endpoints.CollectorURL.String()}
	router := dashboard.NewRouter(dependencies, options, dashboard.RouterMiddleware{Routed: c.observe("api"), Outer: c.outerMiddleware()})
	return runtime.Role{
		Resources: []runtime.Resource{c.stores.postgres, c.stores.clickhouse},
		Tasks:     map[string]runtime.Task{"api": c.serve(c.settings.Endpoints.APIAddr, router)},
	}
}

func (c *components) accountDependencies(tokens *secret.Generator) dashboard.Dependencies {
	users, hasher := postgres.NewUserRepository(c.stores.pool), passwordhash.NewHasher(rand.Reader)
	invitations := postgres.NewInvitationRepository(c.stores.pool)
	authentication := auth.NewAuthService(users, postgres.NewSessionRepository(c.stores.pool), hasher, tokens, c.clock)
	return dashboard.Dependencies{Accounts: dashboard.Accounts{
		Authenticator: authentication,
		SignIn:        authentication,
		Registrar:     registration.NewRegistrationService(users, invitations, hasher, c.clock, c.settings.Access.Registration),
		Recovery:      recovery.NewRecoveryService(users, tokens, c.mailer(), c.clock),
		Passwords:     account.NewAccountService(users, hasher, c.clock),
		LoginEmail:    ratelimit.NewLimiter(ratelimit.LoginEmailRule(), c.clock.Now),
		LoginIP:       ratelimit.NewLimiter(ratelimit.LoginIPRule(), c.clock.Now),
	}}
}

func (c *components) mailer() *smtpmail.Mailer {
	return smtpmail.NewMailer(smtpmail.Settings{
		Host: c.settings.Access.SMTP.Host, Port: c.settings.Access.SMTP.Port, Username: c.settings.Access.SMTP.Username, Password: c.settings.Access.SMTP.Password,
		From: c.settings.Access.SMTP.From, BaseURL: c.settings.Endpoints.BaseURL.String(),
	}, c.clock)
}

func (c *components) serve(address string, handler http.Handler) runtime.Task {
	return httpserver.NewTask(httpserver.NewServer(address, handler, c.log), c.settings.Telemetry.ShutdownTimeout)
}

func (c *components) observe(server string) []middleware.Routed {
	observation := middleware.Observation{Server: server, Log: c.log, Recorder: c.requests, Tracer: tracing.NewHTTPTracer(c.provider), Clock: c.clock}
	return []middleware.Routed{observation.LogRequests, observation.RecordRequests}
}

func (c *components) outerMiddleware() []middleware.Middleware {
	return []middleware.Middleware{middleware.Recover(c.log), middleware.ClientIP(c.settings.Access.TrustedProxies)}
}

func clientAddressKey(request *http.Request) string {
	return middleware.ClientAddr(request.Context()).String()
}
