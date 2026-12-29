-- name: CreateMediaItem :one
INSERT INTO /* TEMPLATE: schema */media_items (
    id, kind, title, original_title, overview, release_year, rating,
    runtime_seconds, genres, external_ids, poster_key, backdrop_key, accent_color, search_vector
) VALUES (
    $1, $2, $3, $4, $5, $6, $7,
    $8, $9, $10, $11, $12, $13,
    setweight(to_tsvector('english', coalesce($3, '')), 'A') ||
    setweight(to_tsvector('english', coalesce($4, '')), 'B') ||
    setweight(to_tsvector('english', coalesce($5, '')), 'C')
)
RETURNING *;

-- name: GetMediaItem :one
SELECT * FROM /* TEMPLATE: schema */media_items WHERE id = $1;

-- name: FindMediaItemByTitleAndKind :one
SELECT * FROM /* TEMPLATE: schema */media_items
WHERE kind = $1 AND lower(title) = lower($2)
  AND (sqlc.narg('release_year')::int IS NULL OR release_year = sqlc.narg('release_year')::int)
LIMIT 1;

-- name: UpdateMediaItemMetadata :one
UPDATE /* TEMPLATE: schema */media_items
SET title = $2,
    original_title = COALESCE($3, original_title),
    overview = COALESCE($4, overview),
    release_year = COALESCE($5, release_year),
    rating = COALESCE($6, rating),
    runtime_seconds = COALESCE($7, runtime_seconds),
    genres = COALESCE($8, genres),
    external_ids = COALESCE($9, external_ids),
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: UpdateMediaItemArtwork :one
UPDATE /* TEMPLATE: schema */media_items
SET poster_key = COALESCE($2, poster_key),
    backdrop_key = COALESCE($3, backdrop_key),
    accent_color = COALESCE($4, accent_color),
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: RefreshMediaItemSearchVector :exec
UPDATE /* TEMPLATE: schema */media_items
SET search_vector =
    setweight(to_tsvector('english', coalesce(title, '')), 'A') ||
    setweight(to_tsvector('english', coalesce(original_title, '')), 'B') ||
    setweight(to_tsvector('english', coalesce(overview, '')), 'C') ||
    setweight(to_tsvector('english', coalesce(array_to_string(genres, ' '), '')), 'D'),
    updated_at = NOW()
WHERE id = $1;

-- name: ListMediaItems :many
SELECT m.*
FROM /* TEMPLATE: schema */media_items m
WHERE (sqlc.narg('kind')::text IS NULL OR m.kind = sqlc.narg('kind')::text)
  AND m.content_rating_rank <= sqlc.arg('max_rating_rank')::smallint
  AND (sqlc.narg('genre')::text IS NULL OR sqlc.narg('genre')::text = ANY(m.genres))
  AND EXISTS (
      SELECT 1 FROM /* TEMPLATE: schema */media_files mf
      WHERE mf.media_item_id = m.id
        AND (sqlc.narg('library_id')::uuid IS NULL OR mf.library_id = sqlc.narg('library_id')::uuid)
        AND mf.missing_since IS NULL
  )
ORDER BY
    CASE WHEN sqlc.arg('sort_by')::text = 'title' THEN m.title END ASC,
    CASE WHEN sqlc.arg('sort_by')::text = 'rating' THEN m.rating END DESC NULLS LAST,
    CASE WHEN sqlc.arg('sort_by')::text = 'year' THEN m.release_year END DESC NULLS LAST,
    m.created_at DESC
LIMIT $1 OFFSET $2;

-- name: CountMediaItems :one
SELECT COUNT(*)
FROM /* TEMPLATE: schema */media_items m
WHERE (sqlc.narg('kind')::text IS NULL OR m.kind = sqlc.narg('kind')::text)
  AND m.content_rating_rank <= sqlc.arg('max_rating_rank')::smallint
  AND (sqlc.narg('genre')::text IS NULL OR sqlc.narg('genre')::text = ANY(m.genres))
  AND EXISTS (
      SELECT 1 FROM /* TEMPLATE: schema */media_files mf
      WHERE mf.media_item_id = m.id
        AND (sqlc.narg('library_id')::uuid IS NULL OR mf.library_id = sqlc.narg('library_id')::uuid)
        AND mf.missing_since IS NULL
  );

-- name: SearchMediaItems :many
SELECT m.*
FROM /* TEMPLATE: schema */media_items m
WHERE (sqlc.narg('kind')::text IS NULL OR m.kind = sqlc.narg('kind')::text)
  AND m.content_rating_rank <= sqlc.arg('max_rating_rank')::smallint
  AND EXISTS (
      SELECT 1 FROM /* TEMPLATE: schema */media_files mf
      WHERE mf.media_item_id = m.id
        AND mf.missing_since IS NULL
  )
  AND (
      m.search_vector @@ websearch_to_tsquery('english', sqlc.arg('query')::text)
      OR similarity(m.title, sqlc.arg('query')::text) > 0.2
      OR m.title ILIKE '%' || sqlc.arg('query')::text || '%'
  )
ORDER BY
    GREATEST(
        ts_rank_cd(COALESCE(m.search_vector, ''::tsvector), websearch_to_tsquery('english', sqlc.arg('query')::text)),
        similarity(m.title, sqlc.arg('query')::text)
    ) DESC,
    m.created_at DESC
LIMIT $1;

-- name: UpsertSeason :one
INSERT INTO /* TEMPLATE: schema */seasons (id, media_item_id, season_number, title, overview, poster_key)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (media_item_id, season_number) DO UPDATE
SET title = EXCLUDED.title,
    overview = COALESCE(EXCLUDED.overview, seasons.overview),
    poster_key = COALESCE(EXCLUDED.poster_key, seasons.poster_key),
    updated_at = NOW()
RETURNING *;

-- name: ListSeasonsByMediaItem :many
SELECT * FROM /* TEMPLATE: schema */seasons
WHERE media_item_id = $1
ORDER BY season_number ASC;

-- name: UpsertEpisode :one
INSERT INTO /* TEMPLATE: schema */episodes (
    id, season_id, media_item_id, season_number, episode_number,
    absolute_number, title, overview, runtime_seconds, still_key
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
ON CONFLICT (media_item_id, season_number, episode_number) DO UPDATE
SET title = EXCLUDED.title,
    absolute_number = COALESCE(EXCLUDED.absolute_number, episodes.absolute_number),
    overview = COALESCE(EXCLUDED.overview, episodes.overview),
    runtime_seconds = COALESCE(EXCLUDED.runtime_seconds, episodes.runtime_seconds),
    still_key = COALESCE(EXCLUDED.still_key, episodes.still_key),
    updated_at = NOW()
RETURNING *;

-- name: ListEpisodesByMediaItem :many
SELECT * FROM /* TEMPLATE: schema */episodes
WHERE media_item_id = $1
ORDER BY season_number ASC, episode_number ASC;

-- name: GetEpisode :one
SELECT * FROM /* TEMPLATE: schema */episodes WHERE id = $1;

-- name: CreateMediaFile :one
INSERT INTO /* TEMPLATE: schema */media_files (
    id, library_id, media_item_id, episode_id, file_path, file_size, file_mtime,
    file_hash, container, edition
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: GetMediaFile :one
SELECT * FROM /* TEMPLATE: schema */media_files WHERE id = $1;

-- name: GetMediaFileByPath :one
SELECT * FROM /* TEMPLATE: schema */media_files WHERE file_path = $1;

-- name: FindMissingMediaFileByHashAndSize :one
SELECT * FROM /* TEMPLATE: schema */media_files
WHERE library_id = $1 AND file_hash = $2 AND file_size = $3
LIMIT 1;

-- name: ListMediaFilesByLibrary :many
SELECT * FROM /* TEMPLATE: schema */media_files WHERE library_id = $1;

-- name: ListMediaFilesByMediaItem :many
SELECT * FROM /* TEMPLATE: schema */media_files
WHERE media_item_id = $1 AND missing_since IS NULL
ORDER BY bitrate DESC, file_size DESC;

-- name: ListMediaFilesByEpisode :many
SELECT * FROM /* TEMPLATE: schema */media_files
WHERE episode_id = $1 AND missing_since IS NULL
ORDER BY bitrate DESC, file_size DESC;

-- name: RelocateMediaFile :one
UPDATE /* TEMPLATE: schema */media_files
SET file_path = $2, file_mtime = $3, missing_since = NULL, updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: UpdateMediaFileProbe :one
UPDATE /* TEMPLATE: schema */media_files
SET media_item_id = COALESCE($2, media_item_id),
    episode_id = COALESCE($3, episode_id),
    container = $4,
    video_spec = $5,
    audio_tracks = $6,
    subtitle_tracks = $7,
    resolution = $8,
    hdr_format = $9,
    bitrate = $10,
    duration_secs = $11,
    edition = COALESCE($12, edition),
    probed_at = NOW(),
    missing_since = NULL,
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: UpdateMediaFileThumbnails :one
UPDATE /* TEMPLATE: schema */media_files
SET thumbnail_key = COALESCE($2, thumbnail_key),
    sprite_key = COALESCE($3, sprite_key),
    vtt_key = COALESCE($4, vtt_key),
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: UpdateMediaFileSubtitles :exec
UPDATE /* TEMPLATE: schema */media_files
SET subtitle_tracks = $2, updated_at = NOW()
WHERE id = $1;

-- name: MarkMediaFileMissing :exec
UPDATE /* TEMPLATE: schema */media_files
SET missing_since = COALESCE(missing_since, NOW()), updated_at = NOW()
WHERE id = $1;

-- name: DeleteExpiredMissingMediaFiles :execrows
DELETE FROM /* TEMPLATE: schema */media_files
WHERE missing_since IS NOT NULL AND missing_since < $1;

-- name: ListReferencedCacheKeys :many
SELECT key FROM (
    SELECT poster_key AS key FROM /* TEMPLATE: schema */media_items WHERE poster_key IS NOT NULL
    UNION
    SELECT backdrop_key AS key FROM /* TEMPLATE: schema */media_items WHERE backdrop_key IS NOT NULL
    UNION
    SELECT poster_key AS key FROM /* TEMPLATE: schema */seasons WHERE poster_key IS NOT NULL
    UNION
    SELECT still_key AS key FROM /* TEMPLATE: schema */episodes WHERE still_key IS NOT NULL
    UNION
    SELECT thumbnail_key AS key FROM /* TEMPLATE: schema */media_files WHERE thumbnail_key IS NOT NULL
    UNION
    SELECT sprite_key AS key FROM /* TEMPLATE: schema */media_files WHERE sprite_key IS NOT NULL
    UNION
    SELECT vtt_key AS key FROM /* TEMPLATE: schema */media_files WHERE vtt_key IS NOT NULL
    UNION
    SELECT profile_key AS key FROM /* TEMPLATE: schema */people WHERE profile_key IS NOT NULL
    UNION
    SELECT elem->>'cache_key' AS key FROM /* TEMPLATE: schema */media_files, LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(subtitle_tracks) = 'array' THEN subtitle_tracks ELSE '[]'::jsonb END) AS elem WHERE elem->>'cache_key' IS NOT NULL AND elem->>'cache_key' <> ''
) AS keys;

-- name: DeleteMediaItem :execrows
DELETE FROM /* TEMPLATE: schema */media_items WHERE id = $1;

-- name: UpdateEpisodeStill :exec
UPDATE /* TEMPLATE: schema */episodes
SET still_key = COALESCE(still_key, $2),
    updated_at = NOW()
WHERE id = $1;

-- name: FindMediaItemByExternalID :one
SELECT * FROM /* TEMPLATE: schema */media_items
WHERE (sqlc.narg('kind')::text IS NULL OR kind = sqlc.narg('kind')::text)
  AND (
      (sqlc.narg('imdb')::text IS NOT NULL AND external_ids->>'imdb' = sqlc.narg('imdb')::text)
      OR (sqlc.narg('tmdb')::text IS NOT NULL AND external_ids->>'tmdb' = sqlc.narg('tmdb')::text)
      OR (sqlc.narg('anilist')::text IS NOT NULL AND external_ids->>'anilist' = sqlc.narg('anilist')::text)
  )
LIMIT 1;

-- name: ListMediaExternalIDPresence :many
SELECT
    m.id,
    m.kind,
    m.external_ids,
    EXISTS (
        SELECT 1 FROM /* TEMPLATE: schema */media_files mf
        WHERE mf.media_item_id = m.id AND mf.missing_since IS NULL
    ) AS has_local_file
FROM /* TEMPLATE: schema */media_items m
WHERE m.external_ids <> '{}'::jsonb;
