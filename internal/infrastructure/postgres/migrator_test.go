//go:build integration

package postgres

import (
	"context"
	"errors"
	"io/fs"
	"net/url"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var schemaTables = []string{"users", "user_sessions", "reset_tokens", "teams", "memberships", "invitations", "sites", "api_keys", "salts"}

func TestMigrate_FreshDatabase_AppliesAll(t *testing.T) {
	pool := connectTest(t, newTestDatabase(t))

	applied, err := NewMigrator(pool).Migrate(context.Background())

	if applied != 1 || err != nil {
		t.Fatalf("Migrate = %d, %v; want 1, nil", applied, err)
	}
	for _, table := range schemaTables {
		var exists bool
		query := `SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = $1)`
		if err := pool.QueryRow(context.Background(), query, table).Scan(&exists); err != nil || !exists {
			t.Errorf("table %s exists = %v, %v; want true", table, exists, err)
		}
	}
}

func TestMigrate_SecondRun_NoChange(t *testing.T) {
	pool := newTestPool(t)

	applied, err := NewMigrator(pool).Migrate(context.Background())

	if applied != 0 || err != nil {
		t.Errorf("Migrate = %d, %v; want 0, nil", applied, err)
	}
}

func TestMigrate_Concurrent_OneApplies(t *testing.T) {
	databaseURL := newTestDatabase(t)
	pools := []*pgxpool.Pool{connectTest(t, databaseURL), connectTest(t, databaseURL)}
	counts := make([]int, len(pools))
	failures := make([]error, len(pools))
	var group sync.WaitGroup

	for index := range pools {
		group.Go(func() {
			counts[index], failures[index] = NewMigrator(pools[index]).Migrate(context.Background())
		})
	}
	group.Wait()

	if counts[0]+counts[1] != 1 || errors.Join(failures...) != nil {
		t.Errorf("applied %v, errors %v; want a sum of 1 and no error", counts, failures)
	}
}

func TestMigrate_UUIDv7Defaults(t *testing.T) {
	pool := newTestPool(t)
	var id string
	var createdAt time.Time

	err := pool.QueryRow(context.Background(), `INSERT INTO teams (name) VALUES ('Acme') RETURNING id, created_at`).Scan(&id, &createdAt)

	if err != nil || len(id) != 36 || id[14] != '7' || createdAt.IsZero() {
		t.Errorf("insert = %s, %s, %v; want a version 7 id and created_at set", id, createdAt, err)
	}
}

func TestMigrate_WithoutCreatePrivilege_ReturnsErr(t *testing.T) {
	databaseURL := newTestDatabase(t)
	role := "quiet_test_role_" + randomSuffix(t)
	adminExec(t, "CREATE ROLE "+role+" LOGIN PASSWORD 'reader'")
	t.Cleanup(func() { adminExec(t, "DROP ROLE "+role) })
	pool := connectTest(t, databaseURL)
	if _, err := pool.Exec(context.Background(), "REVOKE CREATE ON SCHEMA public FROM PUBLIC"); err != nil {
		t.Fatal(err)
	}
	name := strings.TrimPrefix(mustParseURL(t, databaseURL).Path, "/")
	restricted := connectTest(t, databaseURLFor(t, name, url.UserPassword(role, "reader")))

	applied, err := NewMigrator(restricted).Migrate(context.Background())

	var postgresErr *pgconn.PgError
	if applied != 0 || !errors.As(err, &postgresErr) || !strings.HasPrefix(err.Error(), "migrate 0001_schema.sql: ") {
		t.Errorf("Migrate on %s = %d, %v; want a wrapped permission error", name, applied, err)
	}
}

func TestMigrateFrom_BrokenSources_ReturnErr(t *testing.T) {
	cases := []struct {
		name        string
		source      fs.FS
		wantMessage string
	}{
		{name: "missing folder", source: fstest.MapFS{}, wantMessage: "list migrations: "},
		{name: "unreadable file", source: fstest.MapFS{"migrations/0001_dir.sql/inner": {}}, wantMessage: "migrate 0001_dir.sql: "},
		{name: "invalid sql", source: fstest.MapFS{"migrations/0001_bad.sql": {Data: []byte("CREATE TABLEX")}}, wantMessage: "migrate 0001_bad.sql: "},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			pool := connectTest(t, newTestDatabase(t))

			applied, err := migrateFrom(context.Background(), pool, testCase.source)

			if applied != 0 || err == nil || !strings.HasPrefix(err.Error(), testCase.wantMessage) {
				t.Errorf("migrateFrom = %d, %v; want 0 and %q", applied, err, testCase.wantMessage)
			}
		})
	}
}

func TestMigrateFrom_InvalidSQL_RecordsNothing(t *testing.T) {
	pool := connectTest(t, newTestDatabase(t))
	source := fstest.MapFS{"migrations/0001_bad.sql": {Data: []byte("CREATE TABLEX")}}
	if _, err := migrateFrom(context.Background(), pool, source); err == nil {
		t.Fatal("migrateFrom = nil, want an error")
	}

	var exists bool
	err := pool.QueryRow(context.Background(), `SELECT to_regclass('schema_migrations') IS NOT NULL`).Scan(&exists)

	if err != nil || exists {
		t.Errorf("schema_migrations exists = %v, %v; want the failed transaction rolled back", exists, err)
	}
}

func TestNewPool_BadURL_ReturnsErr(t *testing.T) {
	pool, err := NewPool("postgres://%zz", nil)

	if pool != nil || err == nil || !strings.HasPrefix(err.Error(), "parse database url: ") {
		t.Errorf("NewPool = %v, %v; want a parse database url error", pool, err)
	}
}

func TestConnection_Open_Unreachable_ReturnsErr(t *testing.T) {
	pool, err := NewPool("postgres://quiet:quiet@127.0.0.1:1/quiet", nil)
	if err != nil {
		t.Fatal(err)
	}
	connection := NewConnection(pool)
	defer connection.Close()

	if err := connection.Open(context.Background()); err == nil || !strings.HasPrefix(err.Error(), "connect postgres: ") {
		t.Errorf("Open = %v, want a connect postgres error", err)
	}
}

func mustParseURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

type countingTracer struct {
	mutex   sync.Mutex
	queries int
}

func (c *countingTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.queries++
	return ctx
}

func (c *countingTracer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestNewPool_Tracer_SeesQueries(t *testing.T) {
	tracer := &countingTracer{}
	pool, err := NewPool(newTestDatabase(t), tracer)
	if err != nil {
		t.Fatalf("NewPool = %v", err)
	}
	defer pool.Close()

	_, err = pool.Exec(context.Background(), "SELECT 1")

	if err != nil || tracer.queries == 0 {
		t.Errorf("Exec = %v, traced %d queries; want at least one", err, tracer.queries)
	}
}

func TestCreatePool_InvalidPoolSize_ReturnsErr(t *testing.T) {
	poolConfig, err := pgxpool.ParseConfig(databaseURLFor(t, "postgres", nil))
	if err != nil {
		t.Fatal(err)
	}
	poolConfig.MaxConns = 0

	pool, err := createPool(poolConfig)

	if pool != nil || err == nil || !strings.HasPrefix(err.Error(), "create postgres pool: ") {
		t.Errorf("createPool = %v, %v; want a create postgres pool error", pool, err)
	}
}

func TestNewPool_ConnectTimeout(t *testing.T) {
	database := newTestDatabase(t)
	cases := map[string]time.Duration{database: 10 * time.Second, database + "&connect_timeout=3": 3 * time.Second}
	for databaseURL, want := range cases {
		pool, err := NewPool(databaseURL, nil)
		if err != nil {
			t.Fatalf("NewPool = %v", err)
		}

		got := pool.Config().ConnConfig.ConnectTimeout
		pool.Close()

		if got != want {
			t.Errorf("connect timeout = %s, want %s", got, want)
		}
	}
}
