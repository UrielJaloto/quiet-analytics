//go:build integration

package clickhouse

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"testing"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

const defaultTestClickHouseURL = "clickhouse://quiet:quiet@localhost:9000/quiet"

func adminClickHouseURL() string {
	if value := os.Getenv("QUIET_TEST_CLICKHOUSE_URL"); value != "" {
		return value
	}
	return defaultTestClickHouseURL
}

func adminExec(t *testing.T, query string) {
	t.Helper()
	connection, err := openTestConn(adminClickHouseURL())
	if err != nil {
		t.Fatalf("connect to %s: %v", adminClickHouseURL(), err)
	}
	defer connection.Close()
	if err := connection.Exec(context.Background(), query); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

func newTestDatabase(t *testing.T) string {
	t.Helper()
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	name := "quiet_test_" + hex.EncodeToString(raw)
	adminExec(t, "CREATE DATABASE "+name)
	t.Cleanup(func() { adminExec(t, "DROP DATABASE IF EXISTS "+name+" SYNC") })
	parsed, err := url.Parse(adminClickHouseURL())
	if err != nil {
		t.Fatal(err)
	}
	parsed.Path = "/" + name
	return parsed.String()
}

func connectTest(t *testing.T, dsn string) driver.Conn {
	t.Helper()
	connection, err := openTestConn(dsn)
	if err != nil {
		t.Fatalf("open = %v", err)
	}
	t.Cleanup(func() { connection.Close() })
	return connection
}

func newTestConn(t *testing.T) driver.Conn {
	t.Helper()
	connection := connectTest(t, newTestDatabase(t))
	if _, err := NewMigrator(connection).Migrate(context.Background()); err != nil {
		t.Fatalf("Migrate = %v", err)
	}
	return connection
}

func closedConn(t *testing.T) driver.Conn {
	t.Helper()
	connection := newTestConn(t)
	connection.Close()
	return connection
}

func openTestConn(dsn string) (Conn, error) {
	connection, err := NewConn(dsn)
	if err != nil {
		return nil, err
	}
	return connection, NewConnection(connection).Open(context.Background())
}
