package db

import (
	"context"
	"database/sql"
	"fmt"

	prodriver "github.com/divyam234/riverpro/driver"
	"github.com/divyam234/riverpro/driver/riverpropgxv5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/riverqueue/river/riverdriver"
	"github.com/riverqueue/river/rivermigrate"

	dbassets "github.com/divyam234/aether/db"
	gen "github.com/divyam234/aether/gen/db"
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

// MigrateUp runs Goose application migrations followed by River main & RiverPro migrations.
func MigrateUp(ctx context.Context, pool *pgxpool.Pool) error {
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()

	if err := runGoose(sqlDB, "up"); err != nil {
		return fmt.Errorf("goose migrate up: %w", err)
	}

	riverDriver := riverpropgxv5.New(pool)
	mainMigrator, err := rivermigrate.New(riverDriver, &rivermigrate.Config{
		Line:   riverdriver.MigrationLineMain,
		Schema: "public",
	})
	if err != nil {
		return fmt.Errorf("init river main migrator: %w", err)
	}
	if _, err := mainMigrator.Migrate(ctx, rivermigrate.DirectionUp, nil); err != nil {
		return fmt.Errorf("river main migrate up: %w", err)
	}

	proMigrator, err := rivermigrate.New(riverDriver, &rivermigrate.Config{
		Line:   prodriver.MigrationLinePro,
		Schema: "public",
	})
	if err != nil {
		return fmt.Errorf("init river pro migrator: %w", err)
	}
	if _, err := proMigrator.Migrate(ctx, rivermigrate.DirectionUp, nil); err != nil {
		return fmt.Errorf("river pro migrate up: %w", err)
	}

	return nil
}

// MigrateDown rolls back one Goose application migration.
func MigrateDown(ctx context.Context, pool *pgxpool.Pool) error {
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()
	return runGoose(sqlDB, "down")
}

func runGoose(sqlDB *sql.DB, direction string) error {
	goose.SetBaseFS(dbassets.MigrationsFS)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	switch direction {
	case "up":
		return goose.Up(sqlDB, "migrations")
	case "down":
		return goose.Down(sqlDB, "migrations")
	default:
		return fmt.Errorf("unsupported migration direction: %s", direction)
	}
}
