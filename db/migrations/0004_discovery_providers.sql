-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS discovery_providers (
    provider          TEXT PRIMARY KEY CHECK (provider IN ('tmdb', 'anilist', 'mdblist', 'trakt')),
    api_key_encrypted BYTEA,
    key_preview       TEXT NOT NULL DEFAULT '',
    enabled           BOOLEAN NOT NULL DEFAULT TRUE,
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS curated_lists (
    id           UUID PRIMARY KEY,
    provider     TEXT NOT NULL CHECK (provider IN ('mdblist', 'trakt')),
    name         TEXT NOT NULL,
    external_ref TEXT NOT NULL,
    kind         TEXT NOT NULL DEFAULT 'mixed' CHECK (kind IN ('movie', 'series', 'mixed')),
    enabled      BOOLEAN NOT NULL DEFAULT TRUE,
    priority     INTEGER NOT NULL DEFAULT 100,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_curated_lists_enabled_priority
    ON curated_lists(enabled, priority ASC, created_at ASC);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS curated_lists;
DROP TABLE IF EXISTS discovery_providers;
-- +goose StatementEnd
