-- +goose Up
-- +goose StatementBegin
CREATE EXTENSION IF NOT EXISTS vector;
CREATE EXTENSION IF NOT EXISTS vchord CASCADE;

CREATE TABLE IF NOT EXISTS /* TEMPLATE: schema */embedding_config (
    id                SMALLINT PRIMARY KEY CHECK (id = 1),
    enabled           BOOLEAN NOT NULL DEFAULT FALSE,
    endpoint_url      TEXT NOT NULL DEFAULT 'http://127.0.0.1:8080/v1/embeddings',
    model             TEXT NOT NULL DEFAULT 'embeddinggemma-300m',
    api_key_encrypted BYTEA,
    key_preview       TEXT NOT NULL DEFAULT '',
    dimensions        INTEGER NOT NULL DEFAULT 0,
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS /* TEMPLATE: schema */media_embeddings (
    media_item_id UUID PRIMARY KEY REFERENCES /* TEMPLATE: schema */media_items(id) ON DELETE CASCADE,
    model         TEXT NOT NULL,
    dimensions    INTEGER NOT NULL,
    text_hash     TEXT NOT NULL,
    embedding     halfvec NOT NULL,
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_media_embeddings_model
    ON /* TEMPLATE: schema */media_embeddings(model);

CREATE INDEX IF NOT EXISTS idx_media_embeddings_vchordrq_768
    ON /* TEMPLATE: schema */media_embeddings
    USING vchordrq ((embedding::halfvec(768)) halfvec_cosine_ops)
    WITH (options = $$
        residual_quantization = true
        [build.internal]
        lists = []
        spherical_centroids = true
    $$)
    WHERE dimensions = 768;

CREATE TABLE IF NOT EXISTS /* TEMPLATE: schema */profile_media_feedback (
    profile_id    UUID NOT NULL REFERENCES /* TEMPLATE: schema */profiles(id) ON DELETE CASCADE,
    media_item_id UUID NOT NULL REFERENCES /* TEMPLATE: schema */media_items(id) ON DELETE CASCADE,
    feedback      TEXT NOT NULL CHECK (feedback IN ('liked', 'disliked', 'dismissed')),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (profile_id, media_item_id)
);

CREATE INDEX IF NOT EXISTS idx_profile_media_feedback_profile
    ON /* TEMPLATE: schema */profile_media_feedback(profile_id, feedback);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS /* TEMPLATE: schema */profile_media_feedback;
DROP TABLE IF EXISTS /* TEMPLATE: schema */media_embeddings;
DROP TABLE IF EXISTS /* TEMPLATE: schema */embedding_config;
-- +goose StatementEnd
