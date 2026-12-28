-- +goose Up
-- +goose StatementBegin

-- 1. Profile Parental Controls & Playback Preferences
ALTER TABLE /* TEMPLATE: schema */profiles
    ADD COLUMN IF NOT EXISTS max_content_rating TEXT,
    ADD COLUMN IF NOT EXISTS preferences_json   JSONB NOT NULL DEFAULT '{}'::jsonb;

-- 2. Media Item Content Rating, Tagline, Studios, & Metadata Lock
ALTER TABLE /* TEMPLATE: schema */media_items
    ADD COLUMN IF NOT EXISTS content_rating      TEXT,
    ADD COLUMN IF NOT EXISTS content_rating_rank SMALLINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS tagline             TEXT,
    ADD COLUMN IF NOT EXISTS studios             TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS metadata_locked     BOOLEAN NOT NULL DEFAULT FALSE;

CREATE INDEX IF NOT EXISTS idx_media_items_rating_rank ON /* TEMPLATE: schema */media_items(content_rating_rank);
CREATE INDEX IF NOT EXISTS idx_media_items_studios ON /* TEMPLATE: schema */media_items USING GIN (studios);

-- 3. People & Credits (Cast / Crew / Filmography)
CREATE TABLE IF NOT EXISTS /* TEMPLATE: schema */people (
    id           UUID PRIMARY KEY,
    name         TEXT NOT NULL UNIQUE,
    bio          TEXT,
    profile_key  TEXT,
    external_ids JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_people_name_trgm ON /* TEMPLATE: schema */people USING GIN (name gin_trgm_ops);

CREATE TABLE IF NOT EXISTS /* TEMPLATE: schema */media_credits (
    media_item_id  UUID NOT NULL REFERENCES /* TEMPLATE: schema */media_items(id) ON DELETE CASCADE,
    person_id      UUID NOT NULL REFERENCES /* TEMPLATE: schema */people(id) ON DELETE CASCADE,
    role           TEXT NOT NULL CHECK (role IN ('actor', 'director', 'writer', 'producer')),
    character_name TEXT,
    credit_order   INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (media_item_id, person_id, role)
);
CREATE INDEX IF NOT EXISTS idx_media_credits_person_id ON /* TEMPLATE: schema */media_credits(person_id);

-- 4. Built-in Media Segments (Intro / Recap / Credits / Preview / Chapters)
CREATE TABLE IF NOT EXISTS /* TEMPLATE: schema */media_segments (
    id            UUID PRIMARY KEY,
    media_item_id UUID NOT NULL REFERENCES /* TEMPLATE: schema */media_items(id) ON DELETE CASCADE,
    episode_id    UUID REFERENCES /* TEMPLATE: schema */episodes(id) ON DELETE CASCADE,
    kind          TEXT NOT NULL CHECK (kind IN ('intro', 'recap', 'credits', 'preview', 'chapter')),
    title         TEXT,
    start_seconds DOUBLE PRECISION NOT NULL,
    end_seconds   DOUBLE PRECISION NOT NULL,
    source        TEXT NOT NULL DEFAULT 'auto',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (end_seconds >= start_seconds)
);
CREATE INDEX IF NOT EXISTS idx_media_segments_media_item ON /* TEMPLATE: schema */media_segments(media_item_id, start_seconds ASC);
CREATE INDEX IF NOT EXISTS idx_media_segments_episode ON /* TEMPLATE: schema */media_segments(episode_id, start_seconds ASC) WHERE episode_id IS NOT NULL;

-- 5. Playback Progress Play Count & Last Played Timestamp
ALTER TABLE /* TEMPLATE: schema */playback_progress
    ADD COLUMN IF NOT EXISTS play_count     INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS last_played_at TIMESTAMPTZ;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE /* TEMPLATE: schema */playback_progress
    DROP COLUMN IF EXISTS last_played_at,
    DROP COLUMN IF EXISTS play_count;
DROP TABLE IF EXISTS /* TEMPLATE: schema */media_segments;
DROP TABLE IF EXISTS /* TEMPLATE: schema */media_credits;
DROP TABLE IF EXISTS /* TEMPLATE: schema */people;
ALTER TABLE /* TEMPLATE: schema */media_items
    DROP COLUMN IF EXISTS metadata_locked,
    DROP COLUMN IF EXISTS studios,
    DROP COLUMN IF EXISTS tagline,
    DROP COLUMN IF EXISTS content_rating_rank,
    DROP COLUMN IF EXISTS content_rating;
ALTER TABLE /* TEMPLATE: schema */profiles
    DROP COLUMN IF EXISTS preferences_json,
    DROP COLUMN IF EXISTS max_content_rating;
-- +goose StatementEnd
