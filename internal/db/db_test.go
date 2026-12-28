package db

import (
	"context"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"

	gen "github.com/divyam234/aether/gen/db"
)

func TestRenderedMigrations(t *testing.T) {
	rendered, err := renderedMigrations("custom_tenant")
	if err != nil {
		t.Fatalf("renderedMigrations: %v", err)
	}
	entries, err := fs.ReadDir(rendered, ".")
	if err != nil {
		t.Fatalf("readdir: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("expected at least one migration file")
	}
	for _, e := range entries {
		data, err := fs.ReadFile(rendered, e.Name())
		if err != nil {
			t.Fatalf("read %s: %v", e.Name(), err)
		}
		sqlText := string(data)
		if strings.Contains(sqlText, schemaTemplateMarker) {
			t.Fatalf("migration %s still contains unrendered template marker", e.Name())
		}
		if !strings.Contains(sqlText, `"custom_tenant".`) {
			t.Fatalf("migration %s missing rendered schema prefix", e.Name())
		}
	}
}

func TestMultiSchemaIsolationIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping multi-schema Postgres test")
	}

	ctx := context.Background()
	store, err := Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer store.Close()

	customSchema := "aether_isolated"
	t.Cleanup(func() {
		_, _ = store.Pool.Exec(context.Background(), `DROP SCHEMA IF EXISTS "aether_isolated" CASCADE`)
		_ = gen.ConfigureSchema(DefaultSchema)
	})

	if err := MigrateUp(ctx, store.Pool, customSchema); err != nil {
		t.Fatalf("MigrateUp(%s): %v", customSchema, err)
	}

	// Verify users, migrations, and river_job exist inside aether_isolated, NOT in public.
	var isolatedUsers, isolatedMigrations, isolatedRiver, publicUsers bool
	if err := store.Pool.QueryRow(ctx, `SELECT to_regclass('"aether_isolated".users') IS NOT NULL`).Scan(&isolatedUsers); err != nil {
		t.Fatalf("check isolated users: %v", err)
	}
	if err := store.Pool.QueryRow(ctx, `SELECT to_regclass('"aether_isolated".migrations') IS NOT NULL`).Scan(&isolatedMigrations); err != nil {
		t.Fatalf("check isolated migrations: %v", err)
	}
	if err := store.Pool.QueryRow(ctx, `SELECT to_regclass('"aether_isolated".river_job') IS NOT NULL`).Scan(&isolatedRiver); err != nil {
		t.Fatalf("check isolated river_job: %v", err)
	}
	if err := store.Pool.QueryRow(ctx, `SELECT to_regclass('public.users') IS NOT NULL`).Scan(&publicUsers); err != nil {
		t.Fatalf("check public users: %v", err)
	}
	if !isolatedUsers || !isolatedMigrations || !isolatedRiver {
		t.Fatalf("expected tables in %s: users=%v migrations=%v river_job=%v", customSchema, isolatedUsers, isolatedMigrations, isolatedRiver)
	}
	if publicUsers {
		t.Fatalf("expected public.users to NOT exist when migrating into %s", customSchema)
	}

	// Exercise sqlc generated query through wrapDBTX in the isolated schema.
	uid := uuid.New()
	created, err := store.Queries.CreateUser(ctx, gen.CreateUserParams{
		ID:           uid,
		Username:     "schema_test_" + uid.String()[:8],
		Email:        "schema_test_" + uid.String()[:8] + "@example.com",
		PasswordHash: "hash",
		Role:         "admin",
	})
	if err != nil {
		t.Fatalf("CreateUser in %s: %v", customSchema, err)
	}
	if created.ID != uid {
		t.Fatalf("unexpected user id: %s", created.ID)
	}

	// Exercise WithTx wrapper too.
	tx, err := store.Pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	count, err := store.Queries.WithTx(tx).CountUsers(ctx)
	if err != nil {
		t.Fatalf("CountUsers via WithTx in %s: %v", customSchema, err)
	}
	if count != 1 {
		t.Fatalf("expected 1 user in %s, got %d", customSchema, count)
	}
}
