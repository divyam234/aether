#!/usr/bin/env bash
set -euo pipefail

# Spins up an ephemeral local PostgreSQL instance using native initdb/pg_ctl,
# runs the provided command with TEST_DATABASE_URL exported, and cleans up on exit.

# Resolve real Nix store bin dir so initdb/postgres find share/postgresql cleanly.
PG_BIN="$(dirname "$(readlink -f "$(command -v postgres)")")"
export PATH="$PG_BIN:$PATH"

PGTMP="$(mktemp -d /tmp/aether-pg-XXXXXX)"
PGDATA="$PGTMP/data"
PGSOCK="$PGTMP/sock"
PGLOG="$PGTMP/postgres.log"

cleanup() {
  if [ -f "$PGDATA/postmaster.pid" ]; then
    pg_ctl -D "$PGDATA" -m immediate stop >/dev/null 2>&1 || true
  fi
  rm -rf "$PGTMP"
}
trap cleanup EXIT

mkdir -p "$PGSOCK"

# Pick a free ephemeral TCP port on 127.0.0.1
PGPORT="$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1]); s.close()')"

initdb -D "$PGDATA" -U postgres --auth=trust --encoding=UTF8 --no-locale >/dev/null

pg_ctl -D "$PGDATA" -l "$PGLOG" \
  -o "-p $PGPORT -h 127.0.0.1 -k $PGSOCK -c shared_preload_libraries=vchord -c jit=off -c fsync=off -c synchronous_commit=off -c full_page_writes=off" \
  start >/dev/null

createdb -h 127.0.0.1 -p "$PGPORT" -U postgres aether_test

export TEST_DATABASE_URL="postgres://postgres@127.0.0.1:${PGPORT}/aether_test?sslmode=disable"
export DATABASE_URL="$TEST_DATABASE_URL"
export AETHER_DATABASE_URL="$TEST_DATABASE_URL"

exec "$@"
