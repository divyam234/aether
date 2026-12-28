-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS /* TEMPLATE: schema */discovery_providers (
    provider          TEXT PRIMARY KEY CHECK (provider IN ('anilist')),
    api_key_encrypted BYTEA,
    key_preview       TEXT NOT NULL DEFAULT '',
    enabled           BOOLEAN NOT NULL DEFAULT TRUE,
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS /* TEMPLATE: schema */discovery_providers;
-- +goose StatementEnd
