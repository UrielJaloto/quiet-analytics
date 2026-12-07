//go:build integration

package postgres

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const defaultTestDatabaseURL = "postgres://quiet:quiet@localhost:5432/postgres?sslmode=disable"

func adminDatabaseURL() string {
	if value := os.Getenv("QUIET_TEST_DATABASE_URL"); value != "" {
		return value
	}
	return defaultTestDatabaseURL
}

func randomSuffix(t *testing.T) string {
	t.Helper()
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(raw)
}

func adminExec(t *testing.T, sql string) {
	t.Helper()
	connection, err := pgx.Connect(context.Background(), adminDatabaseURL())
	if err != nil {
		t.Fatalf("connect to the admin database %s: %v", adminDatabaseURL(), err)
	}
	defer connection.Close(context.Background())
	if _, err := connection.Exec(context.Background(), sql); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func newTestDatabase(t *testing.T) string {
	t.Helper()
	name := "quiet_test_" + randomSuffix(t)
	adminExec(t, "CREATE DATABASE "+name)
	t.Cleanup(func() { adminExec(t, "DROP DATABASE "+name+" WITH (FORCE)") })
	return databaseURLFor(t, name, nil)
}

func databaseURLFor(t *testing.T, name string, user *url.Userinfo) string {
	t.Helper()
	parsed, err := url.Parse(adminDatabaseURL())
	if err != nil {
		t.Fatal(err)
	}
	parsed.Path = "/" + name
	if user != nil {
		parsed.User = user
	}
	return parsed.String()
}

func connectTest(t *testing.T, databaseURL string) *pgxpool.Pool {
	t.Helper()
	pool, err := NewPool(databaseURL, nil)
	if err != nil {
		t.Fatalf("NewPool = %v", err)
	}
	t.Cleanup(pool.Close)
	if err := NewConnection(pool).Open(context.Background()); err != nil {
		t.Fatalf("Open = %v", err)
	}
	return pool
}

func newTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := connectTest(t, newTestDatabase(t))
	if _, err := NewMigrator(pool).Migrate(context.Background()); err != nil {
		t.Fatalf("Migrate = %v", err)
	}
	return pool
}

func closedPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := newTestPool(t)
	pool.Close()
	return pool
}
