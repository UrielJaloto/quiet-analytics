package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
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
	"github.com/UrielJaloto/quiet-analytics/internal/infrastructure/lifecycle"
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
	"github.com/UrielJaloto/quiet-analytics/internal/services/site"
	"github.com/UrielJaloto/quiet-analytics/internal/services/team"
	"github.com/UrielJaloto/quiet-analytics/internal/services/visitor"
)

const (
	exitFailure          = 1
	exitUsage            = 2
	tracerName           = "quiet-analytics"
	tracingFlushTimeout  = 5 * time.Second
	eventBodyLimit       = 4096
	directoryRefresh     = 30 * time.Second
	saltForgetInterval   = time.Hour
	sessionSweepInterval = time.Minute
	enrichBatchTimeout   = 10 * time.Second
)

var version = "dev"

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Getenv, os.Stdout, os.Stderr))
}

func run(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	cfg, err := config.Load(args, getenv)
	if errors.Is(err, config.ErrUsage) {
		fmt.Fprintln(stderr, config.Usage)
		return exitUsage
	}
	if err != nil {
		fmt.Fprintf(stderr, "quiet: %v\n", err)
		return exitFailure
	}
	if cfg.Command == config.Version {
		fmt.Fprintln(stdout, version)
		return 0
	}
	log := slog.New(slog.NewJSONHandler(stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(log)
	command := serve
	if cfg.Command == config.Migrate {
		command = migrate
	}
	if err := command(ctx, cfg, log); err != nil {
		log.Error("error", slog.String("error", err.Error()))
		return exitFailure
	}
	return 0
}

func migrate(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	pool, err := postgres.Connect(ctx, cfg.DatabaseURL, nil)
	if err != nil {
		return err
	}
	defer pool.Close()
	applied, err := postgres.Migrate(ctx, pool)
	if err != nil {
		return err
	}
	connection, err := clickhouse.Open(ctx, cfg.ClickHouseURL)
	if err != nil {
		return err
	}
	defer connection.Close()
	created, err := clickhouse.Migrate(ctx, connection)
	if err != nil {
		return err
	}
	topicCreated, err := kafka.EnsureTopic(ctx, cfg.KafkaBrokers, cfg.KafkaTopic, cfg.KafkaPartitions)
	if err != nil {
		return err
	}
	log.Info("migrated", slog.Int("postgres", applied), slog.Int("clickhouse", created), slog.Bool("topic_created", topicCreated))
	return nil
}

type process struct {
	cfg        config.Config
	log        *slog.Logger
	tracer     trace.Tracer
	provider   trace.TracerProvider
	registry   *prometheus.Registry
	http       *metrics.HTTPRecorder
	clock      systemclock.Clock
	ids        *identifier.Generator
	pool       *pgxpool.Pool
	connection clickhouse.Conn
	geo        *geoip.Database
	publisher  *kafka.EventPublisher
	consumer   *kafka.EventConsumer
	sessions   *sessionstore.Store
	tasks      map[string]lifecycle.Task
	closers    []func()
}

func serve(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	provider, shutdownTracing, err := tracing.NewProvider(ctx, cfg.OTLPEndpoint, cfg.TraceRatio, version)
	if err != nil {
		return err
	}
	defer flushTracing(shutdownTracing, log)
	registry := metrics.NewRegistry()
	p := &process{
		cfg: cfg, log: log, provider: provider, tracer: provider.Tracer(tracerName), registry: registry,
		http: metrics.NewHTTPRecorder(registry), ids: identifier.New(), tasks: map[string]lifecycle.Task{},
	}
	defer p.close()
	if err := p.build(ctx); err != nil {
		return err
	}
	return lifecycle.Run(ctx, p.tasks)
}

func flushTracing(shutdown func(context.Context) error, log *slog.Logger) {
	ctx, cancel := context.WithTimeout(context.Background(), tracingFlushTimeout)
	defer cancel()
	if err := shutdown(ctx); err != nil {
		log.Warn("flush traces", slog.String("error", err.Error()))
	}
}

func (p *process) close() {
	for index := len(p.closers) - 1; index >= 0; index-- {
		p.closers[index]()
	}
}

func (p *process) build(ctx context.Context) error {
	p.serveHTTP("metrics", p.cfg.MetricsAddr, metrics.Handler(p.registry))
	if err := p.openStores(ctx); err != nil {
		return err
	}
	if p.cfg.Roles.Collector {
		if err := p.collectorTask(ctx); err != nil {
			return err
		}
	}
	if p.cfg.Roles.Enricher {
		p.enricherTask()
	}
	if p.cfg.Roles.API {
		p.apiTask()
	}
	return nil
}

func (p *process) openStores(ctx context.Context) error {
	roles := p.cfg.Roles
	var failures []error
	if roles.Collector || roles.API {
		failures = append(failures, p.openPostgres(ctx))
	}
	if roles.Enricher || roles.API {
		failures = append(failures, p.openClickHouse(ctx))
	}
	if roles.Collector {
		failures = append(failures, p.openCollectorStores())
	}
	if roles.Enricher {
		failures = append(failures, p.openConsumer())
	}
	return errors.Join(failures...)
}

func (p *process) keep(err error, closer func()) error {
	if err == nil {
		p.closers = append(p.closers, closer)
	}
	return err
}

func (p *process) openPostgres(ctx context.Context) error {
	pool, err := postgres.Connect(ctx, p.cfg.DatabaseURL, tracing.NewPgxTracer(p.provider))
	p.pool = pool
	return p.keep(err, func() { pool.Close() })
}

func (p *process) openClickHouse(ctx context.Context) error {
	connection, err := clickhouse.Open(ctx, p.cfg.ClickHouseURL)
	p.connection = connection
	return p.keep(err, func() { connection.Close() })
}

func (p *process) openCollectorStores() error {
	geo, geoErr := geoip.Open(p.cfg.GeoIPPath)
	publisher, err := kafka.NewEventPublisher(p.cfg.KafkaBrokers, p.cfg.KafkaTopic, p.ids, p.tracer)
	p.geo, p.publisher = geo, publisher
	return errors.Join(geoErr, p.keep(err, func() { publisher.Close() }))
}

func (p *process) openConsumer() error {
	p.sessions = sessionstore.New()
	consumer, err := kafka.NewEventConsumer(kafka.ConsumerConfig{
		Brokers: p.cfg.KafkaBrokers, Topic: p.cfg.KafkaTopic, Group: p.cfg.KafkaGroup,
		BatchSize: p.cfg.EnrichBatchSize, FlushInterval: p.cfg.EnrichFlushInterval,
		BatchTimeout: enrichBatchTimeout,
		OnRevoked:    p.sessions.Clear,
		OnInvalid:    func(err error) { p.log.Warn("invalid record", slog.String("error", err.Error())) },
	}, p.tracer)
	p.consumer = consumer
	return p.keep(err, func() { consumer.Close() })
}

func (p *process) serveHTTP(name, addr string, handler http.Handler) {
	p.tasks[name] = httpserver.Task(httpserver.New(addr, handler, p.log), p.cfg.ShutdownTimeout)
}

func (p *process) observed(server string) []middleware.Routed {
	recorder, tracer := p.http, tracing.NewHTTPTracer(p.provider)
	return []middleware.Routed{
		func(route func(*http.Request) string) middleware.Middleware {
			return middleware.RequestLog(server, p.log, route)
		},
		func(route func(*http.Request) string) middleware.Middleware {
			return middleware.Observe(server, recorder, tracer, route)
		},
	}
}

func (p *process) outer() []middleware.Middleware {
	return []middleware.Middleware{middleware.Recover(p.log), middleware.ClientIP(p.cfg.TrustedProxies)}
}

func (p *process) collectorTask(ctx context.Context) error {
	directory := sitedirectory.New(postgres.NewSiteRepository(p.pool))
	if err := directory.Refresh(ctx); err != nil {
		return err
	}
	visitors := visitor.NewVisitorService(postgres.NewSaltRepository(p.pool, rand.Reader))
	ingestor := ingest.NewIngestService(directory, client.NewClientService(p.geo, useragent.Parser{}), visitors, p.publisher, p.clock)
	limiter := ratelimit.New(ratelimit.Collector, p.clock.Now)
	router := collect.NewRouter(metrics.NewIngestCounter(ingestor, p.registry), collect.RouterMiddleware{
		Routed: p.observed("collector"),
		Outer:  p.outer(),
		Event:  []middleware.Middleware{middleware.BodyLimit(eventBodyLimit), middleware.RateLimit(limiter, clientAddrKey)},
	})
	p.serveHTTP("collector", p.cfg.CollectorAddr, router)
	p.tasks["site-directory"] = p.every(directoryRefresh, func(ctx context.Context) error { return directory.Refresh(ctx) }, "refresh sites")
	p.tasks["salt-forget"] = p.every(saltForgetInterval, func(ctx context.Context) error { return visitors.Forget(ctx, p.clock.Now()) }, "forget salts")
	return nil
}

func clientAddrKey(r *http.Request) string {
	return middleware.ClientAddr(r.Context()).String()
}

func (p *process) every(interval time.Duration, job func(context.Context) error, name string) lifecycle.Task {
	return func(ctx context.Context) error {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			if err := job(ctx); err != nil && ctx.Err() == nil {
				p.log.Error(name, slog.String("error", err.Error()))
			}
			select {
			case <-ctx.Done():
				return nil
			case <-ticker.C:
			}
		}
	}
}

func (p *process) enricherTask() {
	enricher := enrich.NewEnrichService(metrics.NewSessionCounter(p.sessions, p.registry), clickhouse.NewEventWriter(p.connection, p.tracer), p.ids)
	counted := metrics.NewEnrichCounter(enricher, p.registry)
	p.tasks["enricher"] = func(ctx context.Context) error { return p.consumer.Run(ctx, counted) }
	p.tasks["session-sweep"] = p.every(sessionSweepInterval, func(context.Context) error {
		enricher.Sweep(p.clock.Now())
		return nil
	}, "sweep sessions")
}

func (p *process) apiTask() {
	teams := postgres.NewTeamRepository(p.pool)
	tokens := secret.New()
	sites := site.NewSiteService(postgres.NewSiteRepository(p.pool), teams, clickhouse.NewEventEraser(p.connection))
	keys := apikey.NewAPIKeyService(postgres.NewAPIKeyRepository(p.pool), teams, tokens, p.clock)
	reports := report.NewReportService(sites, clickhouse.NewStatsReader(p.connection, p.tracer), p.clock)
	teamService := team.NewTeamService(teams, teams)
	invitations := invitation.NewInvitationService(postgres.NewInvitationRepository(p.pool), teams, tokens, p.mailer(), p.clock)
	dependencies := p.accountDeps(tokens)
	dependencies.Invitations, dependencies.Inviter = invitations, invitations
	dependencies.Sites, dependencies.Teams, dependencies.TeamManager = sites, teamService, teamService
	dependencies.Reports, dependencies.KeyManager = reports, keys
	dependencies.Pingers = []dashboard.Pinger{p.pool, p.connection}
	dependencies.Stats = statsapi.NewRouter(keys, reports, statsapi.RouterMiddleware{Limiter: ratelimit.New(ratelimit.StatsKey, p.clock.Now)})
	dependencies.StatsRoutes = statsapi.Routes
	options := dashboard.Options{SecureCookies: p.cfg.SecureCookies(), BaseURL: p.cfg.BaseURL.String(), CollectorURL: p.cfg.CollectorURL.String()}
	p.serveHTTP("api", p.cfg.APIAddr, dashboard.New(dependencies, options, dashboard.RouterMiddleware{Routed: p.observed("api"), Outer: p.outer()}))
}

func (p *process) accountDeps(tokens *secret.Generator) dashboard.Dependencies {
	users, hasher := postgres.NewUserRepository(p.pool), passwordhash.New()
	invitations := postgres.NewInvitationRepository(p.pool)
	authentication := auth.NewAuthService(users, postgres.NewSessionRepository(p.pool), hasher, tokens, p.clock)
	return dashboard.Dependencies{
		Auth:       authentication,
		SignIn:     authentication,
		Registrar:  registration.NewRegistrationService(users, invitations, hasher, p.clock, p.cfg.Registration),
		Recovery:   recovery.NewRecoveryService(users, tokens, p.mailer(), p.clock),
		Passwords:  account.NewAccountService(users, hasher, p.clock),
		LoginEmail: ratelimit.New(ratelimit.LoginEmail, p.clock.Now),
		LoginIP:    ratelimit.New(ratelimit.LoginIP, p.clock.Now),
	}
}

func (p *process) mailer() *smtpmail.Mailer {
	return smtpmail.New(smtpmail.Settings{
		Host: p.cfg.SMTP.Host, Port: p.cfg.SMTP.Port, Username: p.cfg.SMTP.Username, Password: p.cfg.SMTP.Password,
		From: p.cfg.SMTP.From, BaseURL: p.cfg.BaseURL.String(),
	})
}
