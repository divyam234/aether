set shell := ["bash", "-euo", "pipefail", "-c"]
set dotenv-load

# List available recipes
default:
    @just --list

# Install TypeSpec and frontend dependencies
install:
    bun install --cwd spec
    bun install --cwd web

# Compile TypeSpec contracts to OpenAPI 3.0 YAML
gen-openapi:
    mkdir -p gen/openapi
    bun run --cwd spec generate:openapi

# Generate the Go HTTP server and client from OpenAPI via ogen
gen-oas: gen-openapi gen-oas-from-openapi

# Generate Go bindings from the checked-in OpenAPI contract
gen-oas-from-openapi:
    mkdir -p gen/oas
    go run github.com/ogen-go/ogen/cmd/ogen --config ogen.yml --target gen/oas --package oas --clean gen/openapi/openapi.yaml

# Generate typed pgx/v5 SQL queries via sqlc
gen-sqlc:
    mkdir -p gen/db
    sqlc generate -f db/sqlc.yaml
    go run ./internal/tools/patchsqlc

# Generate TypeScript OpenAPI types for frontend client
gen-ts: gen-openapi
    bun run --cwd web generate:api

# Regenerate OpenAPI, ogen Go server, sqlc DB layer, and TypeScript client
gen: gen-openapi gen-oas gen-sqlc gen-ts
    go mod tidy

# Run database migrations
migrate:
    go run ./cmd/aether migrate up

# Roll back the latest database migration
migrate-down:
    go run ./cmd/aether migrate down

# Build Go backend binary
build-api:
    mkdir -p bin
    CGO_ENABLED=1 go build -trimpath -o bin/aether ./cmd/aether

# Build web frontend bundle
build-web:
    bun run --cwd web build

# Build both backend and frontend
build: build-web build-api

# Build the native Aether desktop client (Go 1.27.3+)
build-desktop:
    mkdir -p bin
    cd desktop && CGO_ENABLED=0 go build -trimpath -o "../bin/aether-desktop$(go env GOEXE)" .

# Open the native client against a running Aether server
desktop:
    cd desktop && CGO_ENABLED=0 go run .

# Test the native desktop client without a display
test-desktop:
    cd desktop && CGO_ENABLED=0 go test ./...

# Run Go API and Vite frontend dev server together
dev:
    trap 'kill 0' INT TERM EXIT; \
    (CGO_ENABLED=1 go run ./cmd/aether serve) & \
    (bun run --cwd web dev) & \
    wait

# Run Go backend in development mode
dev-api:
    CGO_ENABLED=1 go run ./cmd/aether serve

# Run Vite frontend dev server
dev-web:
    bun run --cwd web dev

# Sync rolling aether-catalog snapshot into Postgres
catalog-sync:
    CGO_ENABLED=1 go run ./cmd/aether catalog-sync

# Type-check, lint, and format-check frontend using Bun 1.5
web-check:
    cd web && bun check --no-script && bun lint --no-script src e2e && bun fmt --no-script --check src e2e

# Auto-format frontend with Bun 1.5
web-fmt:
    cd web && bun fmt --no-script src e2e

# Run Go unit tests
test-go:
    CGO_ENABLED=1 go test -v ./...

# Run full Go PostgreSQL + RiverPro + CGO integration tests
test-integration:
    if command -v postgres >/dev/null 2>&1 && [ -e "$(dirname "$(command -v postgres)")/../lib/vchord.so" ]; then \
      ./scripts/test-postgres.sh go test -v -count=1 -race -tags=integration ./...; \
    else \
      nix develop --command bash -c './scripts/test-postgres.sh go test -v -count=1 -race -tags=integration ./...'; \
    fi

# Run Playwright Chromium E2E tests (uses Nix flake Chromium when not in PATH)
test-e2e:
    if command -v chromium >/dev/null 2>&1 && command -v postgres >/dev/null 2>&1 && [ -e "$(dirname "$(command -v postgres)")/../lib/vchord.so" ]; then \
      PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1 PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH="$(command -v chromium)" ./scripts/test-postgres.sh ./scripts/run-e2e.sh; \
    else \
      nix develop --command bash -c './scripts/test-postgres.sh ./scripts/run-e2e.sh'; \
    fi
