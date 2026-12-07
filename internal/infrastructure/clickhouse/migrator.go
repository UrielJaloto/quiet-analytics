package clickhouse

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

const (
	migrationsFolder   = "migrations"
	statementSeparator = ";\n"
)

const (
	createMigrationsTableSQL = `CREATE TABLE IF NOT EXISTS schema_migrations (version String, applied_at DateTime DEFAULT now()) ENGINE = ReplacingMergeTree ORDER BY version`
	appliedVersionsSQL       = `SELECT DISTINCT version FROM schema_migrations`
	recordVersionSQL         = `INSERT INTO schema_migrations (version) VALUES (?)`
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

type statement struct {
	query     string
	arguments []any
}

type Migrator struct {
	connection driver.Conn
}

func NewMigrator(connection driver.Conn) *Migrator {
	return &Migrator{connection: connection}
}

func (m *Migrator) Migrate(ctx context.Context) (int, error) {
	return migrateFrom(ctx, m.connection, migrationFiles)
}

func migrateFrom(ctx context.Context, connection driver.Conn, source fs.FS) (int, error) {
	entries, err := fs.ReadDir(source, migrationsFolder)
	if err != nil {
		return 0, fmt.Errorf("list migrations: %w", err)
	}
	applied, err := appliedVersions(ctx, connection)
	if err != nil {
		return 0, fmt.Errorf("read applied migrations: %w", err)
	}
	count := 0
	for _, entry := range entries {
		if applied[entry.Name()] {
			continue
		}
		if err := applyMigration(ctx, connection, source, entry.Name()); err != nil {
			return count, fmt.Errorf("migrate %s: %w", entry.Name(), err)
		}
		count++
	}
	return count, nil
}

func appliedVersions(ctx context.Context, connection driver.Conn) (map[string]bool, error) {
	if err := connection.Exec(ctx, createMigrationsTableSQL); err != nil {
		return nil, err
	}
	var versions []struct {
		Version string `ch:"version"`
	}
	if err := connection.Select(ctx, &versions, appliedVersionsSQL); err != nil {
		return nil, err
	}
	applied := make(map[string]bool, len(versions))
	for _, row := range versions {
		applied[row.Version] = true
	}
	return applied, nil
}

func applyMigration(ctx context.Context, connection driver.Conn, source fs.FS, name string) error {
	script, err := fs.ReadFile(source, path.Join(migrationsFolder, name))
	if err != nil {
		return err
	}
	statements := append(splitStatements(string(script)), statement{query: recordVersionSQL, arguments: []any{name}})
	for _, current := range statements {
		if err := connection.Exec(ctx, current.query, current.arguments...); err != nil {
			return err
		}
	}
	return nil
}

func splitStatements(script string) []statement {
	var statements []statement
	for _, query := range strings.Split(script, statementSeparator) {
		if query = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(query), ";")); query != "" {
			statements = append(statements, statement{query: query})
		}
	}
	return statements
}
