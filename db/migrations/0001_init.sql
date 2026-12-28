-- +goose Up
-- +goose StatementBegin
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- =============================================================================
-- 1. Auth, Users, Profiles, Refresh Tokens, TV Device Codes
-- =============================================================================
CREATE TABLE users (
    id            UUID PRIMARY KEY,
    username      TEXT NOT NULL UNIQUE,
    email         TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role          TEXT NOT NULL DEFAULT 'member' CHECK (role IN ('admin', 'member')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE profiles (
    id            UUID PRIMARY KEY,
    user_id       UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name          TEXT NOT NULL,
    avatar_url    TEXT,
    accent_color  TEXT NOT NULL DEFAULT 'oklch(1 0 0)',
    pin_hash      TEXT,
    is_kids       BOOLEAN NOT NULL DEFAULT FALSE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_profiles_user_id ON profiles(user_id);

CREATE TABLE refresh_tokens (
    id            UUID PRIMARY KEY,
    user_id       UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    profile_id    UUID REFERENCES profiles(id) ON DELETE SET NULL,
    token_hash    TEXT NOT NULL UNIQUE,
    expires_at    TIMESTAMPTZ NOT NULL,
    revoked_at    TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_refresh_tokens_user_id ON refresh_tokens(user_id);

CREATE TABLE device_codes (
    device_code   TEXT PRIMARY KEY,
    user_code     TEXT NOT NULL UNIQUE,
    device_name   TEXT NOT NULL,
    status        TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'authorized', 'expired')),
    user_id       UUID REFERENCES users(id) ON DELETE CASCADE,
    profile_id    UUID REFERENCES profiles(id) ON DELETE SET NULL,
    expires_at    TIMESTAMPTZ NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_device_codes_user_code ON device_codes(user_code);

-- =============================================================================
-- 2. Logical Media (Strict Separation from Physical Sources)
-- =============================================================================
CREATE TABLE media_items (
    id              UUID PRIMARY KEY,
    kind            TEXT NOT NULL CHECK (kind IN ('movie', 'series')),
    title           TEXT NOT NULL,
    original_title  TEXT,
    overview        TEXT,
    release_year    INTEGER,
    rating          DOUBLE PRECISION,
    runtime_seconds INTEGER,
    genres          TEXT[] NOT NULL DEFAULT '{}',
    external_ids    JSONB NOT NULL DEFAULT '{}'::jsonb,
    poster_key      TEXT,
    backdrop_key    TEXT,
    accent_color    TEXT NOT NULL DEFAULT '#FFFFFF',
    search_vector   TSVECTOR,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_media_items_kind ON media_items(kind);
CREATE INDEX idx_media_items_release_year ON media_items(release_year);
CREATE INDEX idx_media_items_genres ON media_items USING GIN (genres);
CREATE INDEX idx_media_items_external_ids ON media_items USING GIN (external_ids);
CREATE INDEX idx_media_items_search_vector ON media_items USING GIN (search_vector);
CREATE INDEX idx_media_items_title_trgm ON media_items USING GIN (title gin_trgm_ops);
CREATE INDEX idx_media_items_original_title_trgm ON media_items USING GIN (original_title gin_trgm_ops);

CREATE TABLE seasons (
    id              UUID PRIMARY KEY,
    media_item_id   UUID NOT NULL REFERENCES media_items(id) ON DELETE CASCADE,
    season_number   INTEGER NOT NULL,
    title           TEXT NOT NULL,
    overview        TEXT,
    poster_key      TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (media_item_id, season_number)
);
CREATE INDEX idx_seasons_media_item_id ON seasons(media_item_id);

CREATE TABLE episodes (
    id              UUID PRIMARY KEY,
    season_id       UUID NOT NULL REFERENCES seasons(id) ON DELETE CASCADE,
    media_item_id   UUID NOT NULL REFERENCES media_items(id) ON DELETE CASCADE,
    season_number   INTEGER NOT NULL,
    episode_number  INTEGER NOT NULL,
    absolute_number INTEGER,
    title           TEXT NOT NULL,
    overview        TEXT,
    runtime_seconds INTEGER,
    still_key       TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (media_item_id, season_number, episode_number)
);
CREATE INDEX idx_episodes_season_id ON episodes(season_id);
CREATE INDEX idx_episodes_media_item_id ON episodes(media_item_id);

-- =============================================================================
-- 3. Physical & Remote Sources
-- =============================================================================
CREATE TABLE libraries (
    id              UUID PRIMARY KEY,
    name            TEXT NOT NULL UNIQUE,
    kind            TEXT NOT NULL CHECK (kind IN ('movies', 'series', 'anime', 'mixed')),
    paths           TEXT[] NOT NULL,
    scanner_config  JSONB NOT NULL DEFAULT '{}'::jsonb,
    auto_scan       BOOLEAN NOT NULL DEFAULT TRUE,
    last_scanned_at TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE media_files (
    id              UUID PRIMARY KEY,
    library_id      UUID NOT NULL REFERENCES libraries(id) ON DELETE CASCADE,
    media_item_id   UUID REFERENCES media_items(id) ON DELETE SET NULL,
    episode_id      UUID REFERENCES episodes(id) ON DELETE SET NULL,
    file_path       TEXT NOT NULL UNIQUE,
    file_size       BIGINT NOT NULL,
    file_mtime      TIMESTAMPTZ NOT NULL,
    file_hash       TEXT NOT NULL,
    container       TEXT NOT NULL DEFAULT '',
    video_spec      JSONB NOT NULL DEFAULT '{}'::jsonb,
    audio_tracks    JSONB NOT NULL DEFAULT '[]'::jsonb,
    subtitle_tracks JSONB NOT NULL DEFAULT '[]'::jsonb,
    resolution      TEXT,
    hdr_format      TEXT,
    bitrate         BIGINT NOT NULL DEFAULT 0,
    duration_secs   DOUBLE PRECISION NOT NULL DEFAULT 0,
    edition         TEXT,
    thumbnail_key   TEXT,
    sprite_key      TEXT,
    vtt_key         TEXT,
    probed_at       TIMESTAMPTZ,
    missing_since   TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_media_files_library_id ON media_files(library_id);
CREATE INDEX idx_media_files_media_item_id ON media_files(media_item_id);
CREATE INDEX idx_media_files_episode_id ON media_files(episode_id);
CREATE INDEX idx_media_files_file_hash ON media_files(file_hash);
CREATE INDEX idx_media_files_missing_since ON media_files(missing_since) WHERE missing_since IS NOT NULL;

CREATE TABLE addons (
    id              UUID PRIMARY KEY,
    name            TEXT NOT NULL,
    manifest_url    TEXT NOT NULL UNIQUE,
    addon_id        TEXT NOT NULL,
    version         TEXT NOT NULL DEFAULT '1.0.0',
    description     TEXT,
    manifest_json   JSONB NOT NULL DEFAULT '{}'::jsonb,
    priority        INTEGER NOT NULL DEFAULT 100,
    enabled         BOOLEAN NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_addons_enabled_priority ON addons(enabled, priority ASC);

-- =============================================================================
-- 4. User State (Playback Progress & Collections)
-- =============================================================================
CREATE TABLE playback_progress (
    id               UUID PRIMARY KEY,
    profile_id       UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    media_item_id    UUID NOT NULL REFERENCES media_items(id) ON DELETE CASCADE,
    episode_id       UUID REFERENCES episodes(id) ON DELETE CASCADE,
    position_seconds DOUBLE PRECISION NOT NULL DEFAULT 0,
    duration_seconds DOUBLE PRECISION NOT NULL DEFAULT 0,
    completed        BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX idx_playback_progress_unique_movie
    ON playback_progress(profile_id, media_item_id)
    WHERE episode_id IS NULL;
CREATE UNIQUE INDEX idx_playback_progress_unique_episode
    ON playback_progress(profile_id, media_item_id, episode_id)
    WHERE episode_id IS NOT NULL;
CREATE INDEX idx_playback_progress_profile_updated
    ON playback_progress(profile_id, updated_at DESC);

CREATE TABLE collections (
    id          UUID PRIMARY KEY,
    profile_id  UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    kind        TEXT NOT NULL CHECK (kind IN ('watchlist', 'custom', 'smart')),
    description TEXT,
    rules_json  JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_collections_profile_id ON collections(profile_id);

CREATE TABLE collection_items (
    collection_id UUID NOT NULL REFERENCES collections(id) ON DELETE CASCADE,
    media_item_id UUID NOT NULL REFERENCES media_items(id) ON DELETE CASCADE,
    position      INTEGER NOT NULL DEFAULT 0,
    added_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (collection_id, media_item_id)
);
CREATE INDEX idx_collection_items_media_item_id ON collection_items(media_item_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS collection_items;
DROP TABLE IF EXISTS collections;
DROP TABLE IF EXISTS playback_progress;
DROP TABLE IF EXISTS addons;
DROP TABLE IF EXISTS media_files;
DROP TABLE IF EXISTS libraries;
DROP TABLE IF EXISTS episodes;
DROP TABLE IF EXISTS seasons;
DROP TABLE IF EXISTS media_items;
DROP TABLE IF EXISTS device_codes;
DROP TABLE IF EXISTS refresh_tokens;
DROP TABLE IF EXISTS profiles;
DROP TABLE IF EXISTS users;
-- +goose StatementEnd
