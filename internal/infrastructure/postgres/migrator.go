package postgres

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"path"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const migrationsFolder = "migrations"

const (
	prepareMigrationSQL = `SELECT pg_advisory_xact_lock(7262016); CREATE TABLE IF NOT EXISTS schema_migrations (version text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`
	recordVersionSQL    = `INSERT INTO schema_migrations (version) VALUES ($1) ON CONFLICT (version) DO NOTHING`
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

func Migrate(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	return migrateFrom(ctx, pool, migrationFiles)
}

func migrateFrom(ctx context.Context, pool *pgxpool.Pool, source fs.FS) (int, error) {
	entries, err := fs.ReadDir(source, migrationsFolder)
	if err != nil {
		return 0, fmt.Errorf("list migrations: %w", err)
	}
	applied := 0
	for _, entry := range entries {
		isNew, err := applyMigration(ctx, pool, source, entry.Name())
		if err != nil {
			return applied, fmt.Errorf("migrate %s: %w", entry.Name(), err)
		}
		if isNew {
			applied++
		}
	}
	return applied, nil
}

func applyMigration(ctx context.Context, pool *pgxpool.Pool, source fs.FS, name string) (bool, error) {
	script, err := fs.ReadFile(source, path.Join(migrationsFolder, name))
	if err != nil {
		return false, err
	}
	isNew := false
	err = pgx.BeginFunc(ctx, pool, func(transaction pgx.Tx) error {
		if _, err := transaction.Exec(ctx, prepareMigrationSQL); err != nil {
			return err
		}
		recorded, err := transaction.Exec(ctx, recordVersionSQL, name)
		if err != nil || recorded.RowsAffected() == 0 {
			return err
		}
		isNew = true
		_, err = transaction.Exec(ctx, string(script))
		return err
	})
	return isNew && err == nil, err
}
