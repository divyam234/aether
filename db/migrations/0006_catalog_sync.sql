-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS /* TEMPLATE: schema */catalog_sync_state (
    id                   SMALLINT PRIMARY KEY CHECK (id = 1),
    epoch                TEXT NOT NULL DEFAULT '',
    byte_offset          BIGINT NOT NULL DEFAULT 0,
    index_etag           TEXT NOT NULL DEFAULT '',
    shelves_etag         TEXT NOT NULL DEFAULT '',
    model                TEXT NOT NULL DEFAULT '',
    dimensions           INTEGER NOT NULL DEFAULT 0,
    last_mode            TEXT NOT NULL DEFAULT '',
    last_records_applied INTEGER NOT NULL DEFAULT 0,
    last_bytes_fetched   BIGINT NOT NULL DEFAULT 0,
    last_synced_at       TIMESTAMPTZ,
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE OR REPLACE FUNCTION /* TEMPLATE: schema */catalog_search_vector(
    p_title TEXT,
    p_original_title TEXT,
    p_tagline TEXT,
    p_overview TEXT,
    p_genres TEXT[],
    p_directors TEXT[],
    p_cast_names TEXT[],
    p_studios TEXT[],
    p_release_year INTEGER
) RETURNS TSVECTOR
LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
    SELECT
        setweight(to_tsvector('english', COALESCE(p_title, '')), 'A') ||
        setweight(to_tsvector('english', COALESCE(p_original_title, '')), 'A') ||
        setweight(to_tsvector('english', COALESCE(array_to_string(p_directors, ' '), '')), 'B') ||
        setweight(to_tsvector('english', COALESCE(array_to_string(p_cast_names, ' '), '')), 'B') ||
        setweight(to_tsvector('english', COALESCE(array_to_string(p_studios, ' '), '')), 'B') ||
        setweight(to_tsvector('english', COALESCE(array_to_string(p_genres, ' '), '')), 'B') ||
        setweight(to_tsvector('simple', CASE WHEN p_release_year > 0 THEN p_release_year::text ELSE '' END), 'B') ||
        setweight(to_tsvector('english', COALESCE(p_tagline, '')), 'C') ||
        setweight(to_tsvector('english', COALESCE(p_overview, '')), 'C');
$$;

CREATE TABLE IF NOT EXISTS /* TEMPLATE: schema */catalog_items (
    id             TEXT PRIMARY KEY,
    kind           TEXT NOT NULL CHECK (kind IN ('movie', 'series')),
    title          TEXT NOT NULL,
    original_title TEXT NOT NULL DEFAULT '',
    overview       TEXT NOT NULL DEFAULT '',
    tagline        TEXT NOT NULL DEFAULT '',
    release_year   INTEGER NOT NULL DEFAULT 0,
    genres         TEXT[] NOT NULL DEFAULT '{}',
    studios        TEXT[] NOT NULL DEFAULT '{}',
    directors      TEXT[] NOT NULL DEFAULT '{}',
    cast_names     TEXT[] NOT NULL DEFAULT '{}',
    poster         TEXT NOT NULL DEFAULT '',
    backdrop       TEXT NOT NULL DEFAULT '',
    ext            JSONB NOT NULL DEFAULT '{}'::jsonb,
    rating         DOUBLE PRECISION NOT NULL DEFAULT 0,
    votes          INTEGER NOT NULL DEFAULT 0,
    content_rating TEXT NOT NULL DEFAULT '',
    metadata       JSONB NOT NULL DEFAULT '{}'::jsonb,
    search_vector  TSVECTOR GENERATED ALWAYS AS (
        /* TEMPLATE: schema */catalog_search_vector(
            title, original_title, tagline, overview,
            genres, directors, cast_names, studios, release_year
        )
    ) STORED,
    dimensions     INTEGER NOT NULL DEFAULT 0,
    embedding      halfvec,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_catalog_items_kind_votes_rating
    ON /* TEMPLATE: schema */catalog_items(kind, votes DESC, rating DESC);

CREATE INDEX IF NOT EXISTS idx_catalog_items_kind_year
    ON /* TEMPLATE: schema */catalog_items(kind, release_year DESC);

CREATE INDEX IF NOT EXISTS idx_catalog_items_genres_gin
    ON /* TEMPLATE: schema */catalog_items USING gin(genres);

CREATE INDEX IF NOT EXISTS idx_catalog_items_title_trgm
    ON /* TEMPLATE: schema */catalog_items USING gin(title gin_trgm_ops);

CREATE INDEX IF NOT EXISTS idx_catalog_items_original_title_trgm
    ON /* TEMPLATE: schema */catalog_items USING gin(original_title gin_trgm_ops);

CREATE INDEX IF NOT EXISTS idx_catalog_items_search_vector
    ON /* TEMPLATE: schema */catalog_items USING gin(search_vector);

CREATE INDEX IF NOT EXISTS idx_catalog_items_ext_gin
    ON /* TEMPLATE: schema */catalog_items USING gin(ext);

CREATE INDEX IF NOT EXISTS idx_catalog_items_vchordrq_768
    ON /* TEMPLATE: schema */catalog_items
    USING vchordrq ((embedding::halfvec(768)) halfvec_cosine_ops)
    WITH (options = $$
        residual_quantization = true
        [build.internal]
        lists = []
        spherical_centroids = true
    $$)
    WHERE dimensions = 768 AND embedding IS NOT NULL;

CREATE TABLE IF NOT EXISTS /* TEMPLATE: schema */catalog_shelves (
    shelf_key  TEXT PRIMARY KEY,
    item_ids   TEXT[] NOT NULL DEFAULT '{}',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS /* TEMPLATE: schema */catalog_calendar (
    id           TEXT NOT NULL,
    kind         TEXT NOT NULL,
    title        TEXT NOT NULL,
    release_date TEXT NOT NULL,
    poster       TEXT NOT NULL DEFAULT '',
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (id, release_date)
);

CREATE INDEX IF NOT EXISTS idx_catalog_calendar_release_date
    ON /* TEMPLATE: schema */catalog_calendar(release_date ASC);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS /* TEMPLATE: schema */catalog_calendar;
DROP TABLE IF EXISTS /* TEMPLATE: schema */catalog_shelves;
DROP TABLE IF EXISTS /* TEMPLATE: schema */catalog_items;
DROP TABLE IF EXISTS /* TEMPLATE: schema */catalog_sync_state;
-- +goose StatementEnd
