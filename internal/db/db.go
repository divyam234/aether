package db

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"strings"
	"testing/fstest"

	prodriver "github.com/divyam234/riverpro/driver"
	"github.com/divyam234/riverpro/driver/riverpropgxv5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/riverqueue/river/riverdriver"
	"github.com/riverqueue/river/rivermigrate"

	dbassets "github.com/divyam234/aether/db"
	gen "github.com/divyam234/aether/gen/db"
)

const (
	DefaultSchema             = gen.DefaultSchema
	schemaTemplateMarker      = "/* TEMPLATE: schema */"
	migrateAdvisoryLockKey int64 = 0x6165746865724d47
)

type Store struct {
	Pool    *pgxpool.Pool
	Queries *gen.Queries
}

func Connect(ctx context.Context, databaseURL string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	if cfg.MaxConns < 10 {
		cfg.MaxConns = 25
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return &Store{
		Pool:    pool,
		Queries: gen.New(pool),
	}, nil
}

func (s *Store) Close() {
	if s != nil && s.Pool != nil {
		s.Pool.Close()
	}
}

// MigrateUp creates the target schema if needed, configures sqlc schema rendering,
// and runs Goose application migrations followed by River main & RiverPro migrations.
func MigrateUp(ctx context.Context, pool *pgxpool.Pool, schema ...string) error {
	targetSchema, err := resolveAndConfigureSchema(schema...)
	if err != nil {
		return err
	}

	lockConn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire migration lock connection: %w", err)
	}
	defer lockConn.Release()

	if _, err := lockConn.Exec(ctx, "SELECT pg_advisory_lock($1)", migrateAdvisoryLockKey); err != nil {
		return fmt.Errorf("acquire migration advisory lock: %w", err)
	}
	defer func() {
		_, _ = lockConn.Exec(context.Background(), "SELECT pg_advisory_unlock($1)", migrateAdvisoryLockKey)
	}()

	if _, err := pool.Exec(ctx, "CREATE SCHEMA IF NOT EXISTS "+pgx.Identifier{targetSchema}.Sanitize()); err != nil {
		return fmt.Errorf("create database schema %q: %w", targetSchema, err)
	}

	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()

	provider, err := newGooseProvider(sqlDB, targetSchema)
	if err != nil {
		return fmt.Errorf("init goose provider: %w", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("goose migrate up: %w", err)
	}

	riverDriver := riverpropgxv5.New(pool)
	mainMigrator, err := rivermigrate.New(riverDriver, &rivermigrate.Config{
		Line:   riverdriver.MigrationLineMain,
		Schema: targetSchema,
	})
	if err != nil {
		return fmt.Errorf("init river main migrator: %w", err)
	}
	if _, err := mainMigrator.Migrate(ctx, rivermigrate.DirectionUp, nil); err != nil {
		return fmt.Errorf("river main migrate up: %w", err)
	}

	proMigrator, err := rivermigrate.New(riverDriver, &rivermigrate.Config{
		Line:   prodriver.MigrationLinePro,
		Schema: targetSchema,
	})
	if err != nil {
		return fmt.Errorf("init river pro migrator: %w", err)
	}
	if _, err := proMigrator.Migrate(ctx, rivermigrate.DirectionUp, nil); err != nil {
		return fmt.Errorf("river pro migrate up: %w", err)
	}

	return nil
}

// MigrateDown rolls back one Goose application migration in the configured schema.
func MigrateDown(ctx context.Context, pool *pgxpool.Pool, schema ...string) error {
	targetSchema, err := resolveAndConfigureSchema(schema...)
	if err != nil {
		return err
	}

	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()

	var exists bool
	if err := sqlDB.QueryRowContext(ctx, "SELECT to_regclass($1) IS NOT NULL", pgx.Identifier{targetSchema, "migrations"}.Sanitize()).Scan(&exists); err != nil {
		return fmt.Errorf("inspect migration table: %w", err)
	}
	if !exists {
		return fmt.Errorf("no application migrations found in schema %q", targetSchema)
	}

	provider, err := newGooseProvider(sqlDB, targetSchema)
	if err != nil {
		return fmt.Errorf("init goose provider: %w", err)
	}
	if _, err := provider.Down(ctx); err != nil {
		return fmt.Errorf("goose migrate down: %w", err)
	}
	return nil
}

func resolveAndConfigureSchema(schema ...string) (string, error) {
	target := ""
	if len(schema) > 0 {
		target = strings.TrimSpace(schema[0])
	}
	if target == "" {
		target = gen.CurrentSchema()
	}
	if err := gen.ConfigureSchema(target); err != nil {
		return "", err
	}
	return gen.CurrentSchema(), nil
}

func newGooseProvider(sqlDB *sql.DB, schema string) (*goose.Provider, error) {
	rendered, err := renderedMigrations(schema)
	if err != nil {
		return nil, err
	}
	return goose.NewProvider(
		goose.DialectPostgres,
		sqlDB,
		rendered,
		goose.WithTableName(schema+".migrations"),
	)
}

func renderedMigrations(schema string) (fs.FS, error) {
	prefix := pgx.Identifier{schema}.Sanitize() + "."
	result := fstest.MapFS{}
	entries, err := fs.ReadDir(dbassets.MigrationsFS, "migrations")
	if err != nil {
		return nil, fmt.Errorf("read embedded migrations: %w", err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		data, err := dbassets.MigrationsFS.ReadFile("migrations/" + entry.Name())
		if err != nil {
			return nil, fmt.Errorf("read migration %s: %w", entry.Name(), err)
		}
		result[entry.Name()] = &fstest.MapFile{
			Data: []byte(strings.ReplaceAll(string(data), schemaTemplateMarker, prefix)),
		}
	}
	return result, nil
}
