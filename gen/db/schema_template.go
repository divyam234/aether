package db

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync/atomic"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	// DefaultSchema is the PostgreSQL schema used by AETHER when AETHER_DB_SCHEMA is unset.
	DefaultSchema        = "aether"
	schemaTemplateMarker = "/* TEMPLATE: schema */"
)

var (
	schemaNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	configuredSchema  atomic.Value
)

func init() {
	configuredSchema.Store(DefaultSchema)
}

// ConfigureSchema sets the PostgreSQL schema rendered into generated SQLC
// statements and raw template queries for the current process.
func ConfigureSchema(schema string) error {
	schema = strings.TrimSpace(schema)
	if schema == "" {
		schema = DefaultSchema
	}
	if !schemaNamePattern.MatchString(schema) {
		return fmt.Errorf("invalid database schema %q", schema)
	}
	configuredSchema.Store(schema)
	return nil
}

// CurrentSchema returns the currently configured PostgreSQL schema name.
func CurrentSchema() string {
	schema, _ := configuredSchema.Load().(string)
	if schema == "" {
		return DefaultSchema
	}
	return schema
}

// QualifiedName returns a sanitized schema-qualified identifier for the
// configured AETHER database schema.
func QualifiedName(name string) string {
	return pgx.Identifier{CurrentSchema(), name}.Sanitize()
}

// RenderSchema replaces every /* TEMPLATE: schema */ marker in query with the
// sanitized configured PostgreSQL schema prefix.
func RenderSchema(query string) string {
	if !strings.Contains(query, schemaTemplateMarker) {
		return query
	}
	prefix := pgx.Identifier{CurrentSchema()}.Sanitize() + "."
	return strings.ReplaceAll(query, schemaTemplateMarker, prefix)
}

func wrapDBTX(db DBTX) DBTX {
	if db == nil {
		return nil
	}
	if _, ok := db.(*schemaDBTX); ok {
		return db
	}
	return &schemaDBTX{DBTX: db}
}

type schemaDBTX struct {
	DBTX
}

func (db *schemaDBTX) Exec(ctx context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	return db.DBTX.Exec(ctx, RenderSchema(query), args...)
}

func (db *schemaDBTX) Query(ctx context.Context, query string, args ...any) (pgx.Rows, error) {
	return db.DBTX.Query(ctx, RenderSchema(query), args...)
}

func (db *schemaDBTX) QueryRow(ctx context.Context, query string, args ...any) pgx.Row {
	return db.DBTX.QueryRow(ctx, RenderSchema(query), args...)
}
