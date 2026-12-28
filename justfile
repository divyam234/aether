set shell := ["bash", "-euo", "pipefail", "-c"]

# List available recipes
default:
    @just --list

# Install TypeSpec and frontend dependencies
install:
    bun install --cwd spec
    bun install --cwd web

# Regenerate OpenAPI, ogen Go server, sqlc DB layer, and TypeScript client
gen:
    mkdir -p gen/openapi gen/oas gen/db
    bun run --cwd spec generate:openapi
    go run github.com/ogen-go/ogen/cmd/ogen --config ogen.yml --target gen/oas --package oas --clean gen/openapi/openapi.yaml
    sqlc generate -f db/sqlc.yaml
    bun run --cwd web generate:api
    go mod tidy

# Run database migrations
migrate:
    go run ./cmd/aether migrate up

# Build Go backend binary
build-api:
    mkdir -p bin
    CGO_ENABLED=1 go build -trimpath -o bin/aether ./cmd/aether

# Build web frontend bundle
build-web:
    bun run --cwd web build

# Build both backend and frontend
build: build-web build-api

# Run Go backend in development mode
dev-api:
    CGO_ENABLED=1 go run ./cmd/aether serve

# Run Vite frontend dev server
dev-web:
    bun run --cwd web dev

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
    ./scripts/test-postgres.sh go test -v -count=1 -race -tags=integration ./...

# Run Playwright Chromium E2E tests (uses Nix flake Chromium when not in PATH)
test-e2e:
    if command -v chromium >/dev/null 2>&1; then \
      PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1 PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH="$(command -v chromium)" ./scripts/test-postgres.sh ./scripts/run-e2e.sh; \
    else \
      nix develop --command bash -lc './scripts/test-postgres.sh ./scripts/run-e2e.sh'; \
    fi
