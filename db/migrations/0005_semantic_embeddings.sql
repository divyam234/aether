-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS embedding_config (
    id                SMALLINT PRIMARY KEY CHECK (id = 1),
    enabled           BOOLEAN NOT NULL DEFAULT FALSE,
    endpoint_url      TEXT NOT NULL DEFAULT 'http://127.0.0.1:8080/v1/embeddings',
    model             TEXT NOT NULL DEFAULT 'embeddinggemma-300m',
    api_key_encrypted BYTEA,
    key_preview       TEXT NOT NULL DEFAULT '',
    dimensions        INTEGER NOT NULL DEFAULT 0,
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS media_embeddings (
    media_item_id UUID PRIMARY KEY REFERENCES media_items(id) ON DELETE CASCADE,
    model         TEXT NOT NULL,
    dimensions    INTEGER NOT NULL,
    text_hash     TEXT NOT NULL,
    vector_bytes  BYTEA NOT NULL,
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_media_embeddings_model
    ON media_embeddings(model);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS media_embeddings;
DROP TABLE IF EXISTS embedding_config;
-- +goose StatementEnd
