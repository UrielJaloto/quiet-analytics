//go:build integration

package clickhouse

import (
	"context"
	"github.com/ClickHouse/clickhouse-go/v2"
	"strings"
	"testing"
	"testing/fstest"
)

var eventColumns = []string{
	"event_id", "site_id", "visitor_hash", "session_id", "name", "pathname", "entry_page", "referrer",
	"source", "utm_medium", "utm_campaign", "country", "browser", "os", "device", "timestamp",
}

func TestMigrate_CreatesEvents(t *testing.T) {
	connection := connectTest(t, newTestDatabase(t))

	applied, err := NewMigrator(connection).Migrate(context.Background())

	if applied != 1 || err != nil {
		t.Fatalf("Migrate = %d, %v; want 1, nil", applied, err)
	}
	var columns []struct {
		Name string `ch:"name"`
	}
	query := `SELECT name FROM system.columns WHERE database = currentDatabase() AND table = 'events' ORDER BY position`
	if err := connection.Select(context.Background(), &columns, query); err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(columns))
	for _, column := range columns {
		names = append(names, column.Name)
	}
	if got, want := strings.Join(names, ","), strings.Join(eventColumns, ","); got != want {
		t.Errorf("columns = %s, want %s", got, want)
	}
}

func TestMigrate_SecondRun_NoChange(t *testing.T) {
	connection := newTestConn(t)

	applied, err := NewMigrator(connection).Migrate(context.Background())

	if applied != 0 || err != nil {
		t.Errorf("Migrate = %d, %v; want 0, nil", applied, err)
	}
}

func TestEvents_DuplicateCollapsesWithFinal(t *testing.T) {
	connection := newTestConn(t)
	insert := `INSERT INTO events (event_id, site_id, visitor_hash, session_id, name, country, timestamp)
VALUES ('0198f1a2-0000-7000-8000-000000000001', '0198f1a2-0000-7000-8000-000000000002', repeat('a', 32), '0198f1a2-0000-7000-8000-000000000003', 'pageview', 'BR', now64(3))`
	for range 2 {
		if err := connection.Exec(context.Background(), insert); err != nil {
			t.Fatal(err)
		}
	}

	var count uint64
	if err := connection.QueryRow(context.Background(), `SELECT count() FROM events FINAL`).Scan(&count); err != nil || count != 1 {
		t.Errorf("count FINAL = %d, %v; want 1", count, err)
	}
}

func TestEvents_TTLDeclared(t *testing.T) {
	connection := newTestConn(t)
	var statement string

	err := connection.QueryRow(context.Background(), `SHOW CREATE TABLE events`).Scan(&statement)

	if err != nil || !strings.Contains(statement, "toIntervalMonth(25)") {
		t.Errorf("SHOW CREATE TABLE = %q, %v; want a 25 month TTL", statement, err)
	}
}

func TestMigrate_BrokenSources_WrapErrors(t *testing.T) {
	cases := map[string]fstest.MapFS{
		"list migrations: ":  {},
		"migrate 0001.sql: ": {"migrations/0001.sql/nested": {}},
		"migrate 0002.sql: ": {"migrations/0002.sql": {Data: []byte("CREATE TABLE broken (")}},
	}
	for prefix, source := range cases {
		connection := connectTest(t, newTestDatabase(t))

		_, err := migrateFrom(context.Background(), connection, source)

		if err == nil || !strings.HasPrefix(err.Error(), prefix) {
			t.Errorf("migrateFrom = %v, want prefix %q", err, prefix)
		}
	}
}

func TestMigrate_IncompatibleHistory_ReturnsErr(t *testing.T) {
	connection := connectTest(t, newTestDatabase(t))
	if err := connection.Exec(context.Background(), `CREATE TABLE schema_migrations (id UInt8) ENGINE = Memory`); err != nil {
		t.Fatal(err)
	}

	_, err := NewMigrator(connection).Migrate(context.Background())

	if err == nil || !strings.HasPrefix(err.Error(), "read applied migrations: ") {
		t.Errorf("Migrate = %v, want a read applied migrations error", err)
	}
}

func TestMigrate_ClosedConn_ReturnsErr(t *testing.T) {
	_, err := NewMigrator(closedConn(t)).Migrate(context.Background())

	if err == nil || !strings.HasPrefix(err.Error(), "read applied migrations: ") {
		t.Errorf("Migrate = %v, want a read applied migrations error", err)
	}
}

func TestSplitStatements_SkipsBlanks(t *testing.T) {
	statements := splitStatements("SELECT 1;\n\n;\nSELECT 2;\n")

	if len(statements) != 2 || statements[0].query != "SELECT 1" || statements[1].query != "SELECT 2" {
		t.Errorf("splitStatements = %+v, want SELECT 1 and SELECT 2", statements)
	}
}

func TestNewConn_BadDSN(t *testing.T) {
	_, err := NewConn("clickhouse://%zz")

	if err == nil || !strings.HasPrefix(err.Error(), "parse clickhouse url: ") {
		t.Errorf("NewConn = %v, want a parse error", err)
	}
}

func TestCreateConn_InvalidOptions(t *testing.T) {
	_, err := createConn(&clickhouse.Options{Cluster: clickhouse.ClusterCredentials{Secret: "secret"}})

	if err == nil || !strings.HasPrefix(err.Error(), "create clickhouse connection: ") {
		t.Errorf("createConn = %v, want a create error", err)
	}
}

func TestConnection_Open_Unreachable(t *testing.T) {
	database, err := NewConn("clickhouse://quiet:quiet@127.0.0.1:1/quiet?dial_timeout=1s")
	if err != nil {
		t.Fatal(err)
	}
	connection := NewConnection(database)
	defer connection.Close()

	if err := connection.Open(context.Background()); err == nil || !strings.HasPrefix(err.Error(), "connect clickhouse: ") {
		t.Errorf("Open = %v, want a connect error", err)
	}
}
