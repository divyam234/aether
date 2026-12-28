-- name: UpdateProfile :one
UPDATE /* TEMPLATE: schema */profiles
SET name = COALESCE(sqlc.narg('name')::text, name),
    avatar_url = COALESCE(sqlc.narg('avatar_url')::text, avatar_url),
    accent_color = COALESCE(sqlc.narg('accent_color')::text, accent_color),
    pin_hash = CASE WHEN sqlc.arg('clear_pin')::boolean THEN NULL ELSE COALESCE(sqlc.narg('pin_hash')::text, pin_hash) END,
    is_kids = COALESCE(sqlc.narg('is_kids')::boolean, is_kids),
    max_content_rating = COALESCE(sqlc.narg('max_content_rating')::text, max_content_rating),
    preferences_json = COALESCE(sqlc.narg('preferences_json')::jsonb, preferences_json),
    updated_at = NOW()
WHERE id = $1 AND user_id = $2
RETURNING *;

-- name: PatchMediaItem :one
UPDATE /* TEMPLATE: schema */media_items
SET title = COALESCE(sqlc.narg('title')::text, title),
    original_title = COALESCE(sqlc.narg('original_title')::text, original_title),
    overview = COALESCE(sqlc.narg('overview')::text, overview),
    tagline = COALESCE(sqlc.narg('tagline')::text, tagline),
    release_year = COALESCE(sqlc.narg('release_year')::int, release_year),
    rating = COALESCE(sqlc.narg('rating')::double precision, rating),
    content_rating = COALESCE(sqlc.narg('content_rating')::text, content_rating),
    content_rating_rank = COALESCE(sqlc.narg('content_rating_rank')::smallint, content_rating_rank),
    genres = COALESCE(sqlc.narg('genres')::text[], genres),
    studios = COALESCE(sqlc.narg('studios')::text[], studios),
    external_ids = COALESCE(sqlc.narg('external_ids')::jsonb, external_ids),
    accent_color = COALESCE(sqlc.narg('accent_color')::text, accent_color),
    metadata_locked = COALESCE(sqlc.narg('metadata_locked')::boolean, metadata_locked),
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: UpdateMediaItemRichMetadata :one
UPDATE /* TEMPLATE: schema */media_items
SET title = $2,
    original_title = COALESCE($3, original_title),
    overview = COALESCE($4, overview),
    tagline = COALESCE($5, tagline),
    release_year = COALESCE($6, release_year),
    rating = COALESCE($7, rating),
    runtime_seconds = COALESCE($8, runtime_seconds),
    content_rating = COALESCE($9, content_rating),
    content_rating_rank = COALESCE($10, content_rating_rank),
    genres = COALESCE($11, genres),
    studios = COALESCE($12, studios),
    external_ids = COALESCE($13, external_ids),
    updated_at = NOW()
WHERE id = $1 AND metadata_locked = FALSE
RETURNING *;

-- name: UpsertPerson :one
INSERT INTO /* TEMPLATE: schema */people (id, name, bio, profile_key, external_ids)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (name) DO UPDATE
SET bio = COALESCE(EXCLUDED.bio, people.bio),
    profile_key = COALESCE(EXCLUDED.profile_key, people.profile_key),
    updated_at = NOW()
RETURNING *;

-- name: GetPerson :one
SELECT * FROM /* TEMPLATE: schema */people WHERE id = $1;

-- name: UpsertMediaCredit :exec
INSERT INTO /* TEMPLATE: schema */media_credits (media_item_id, person_id, role, character_name, credit_order)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (media_item_id, person_id, role) DO UPDATE
SET character_name = COALESCE(EXCLUDED.character_name, media_credits.character_name),
    credit_order = EXCLUDED.credit_order;

-- name: ListCreditsByMediaItem :many
SELECT p.id, p.name, p.bio, p.profile_key, mc.role, mc.character_name, mc.credit_order
FROM /* TEMPLATE: schema */media_credits mc
JOIN /* TEMPLATE: schema */people p ON p.id = mc.person_id
WHERE mc.media_item_id = $1
ORDER BY mc.credit_order ASC, p.name ASC;

-- name: ListMediaItemsByPerson :many
SELECT DISTINCT m.*
FROM /* TEMPLATE: schema */media_items m
JOIN /* TEMPLATE: schema */media_credits mc ON mc.media_item_id = m.id
WHERE mc.person_id = $1
  AND m.content_rating_rank <= sqlc.arg('max_rating_rank')::smallint
ORDER BY m.release_year DESC NULLS LAST, m.title ASC;

-- name: ListMediaSegments :many
SELECT * FROM /* TEMPLATE: schema */media_segments
WHERE media_item_id = $1
  AND (sqlc.narg('episode_id')::uuid IS NULL OR episode_id = sqlc.narg('episode_id')::uuid)
ORDER BY start_seconds ASC;

-- name: DeleteMediaSegments :exec
DELETE FROM /* TEMPLATE: schema */media_segments
WHERE media_item_id = $1
  AND (
      (sqlc.narg('episode_id')::uuid IS NULL AND episode_id IS NULL)
      OR episode_id = sqlc.narg('episode_id')::uuid
  );

-- name: InsertMediaSegment :one
INSERT INTO /* TEMPLATE: schema */media_segments (id, media_item_id, episode_id, kind, title, start_seconds, end_seconds, source)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: ListSimilarMediaItems :many
SELECT m.*
FROM /* TEMPLATE: schema */media_items m
WHERE m.id <> $1
  AND m.kind = $2
  AND m.content_rating_rank <= sqlc.arg('max_rating_rank')::smallint
  AND (
      m.genres && sqlc.arg('genres')::text[]
      OR EXISTS (
          SELECT 1
          FROM /* TEMPLATE: schema */media_credits mc1
          JOIN /* TEMPLATE: schema */media_credits mc2 ON mc1.person_id = mc2.person_id
          WHERE mc1.media_item_id = $1 AND mc2.media_item_id = m.id
      )
  )
ORDER BY
    COALESCE(array_length(ARRAY(SELECT UNNEST(m.genres) INTERSECT SELECT UNNEST(sqlc.arg('genres')::text[])), 1), 0) DESC,
    m.rating DESC NULLS LAST,
    m.release_year DESC NULLS LAST
LIMIT $3;

-- name: ListGenresWithCounts :many
SELECT g AS name,
       COUNT(*)::bigint AS item_count,
       COALESCE(MAX(m.backdrop_key), '')::text AS backdrop_key
FROM /* TEMPLATE: schema */media_items m, UNNEST(m.genres) AS g
WHERE m.content_rating_rank <= sqlc.arg('max_rating_rank')::smallint
GROUP BY g
ORDER BY item_count DESC, g ASC;

-- name: ListRecentlyAddedMedia :many
SELECT * FROM /* TEMPLATE: schema */media_items
WHERE kind = $1
  AND content_rating_rank <= sqlc.arg('max_rating_rank')::smallint
ORDER BY created_at DESC
LIMIT $2;

-- name: ListTopRatedMedia :many
SELECT * FROM /* TEMPLATE: schema */media_items
WHERE content_rating_rank <= sqlc.arg('max_rating_rank')::smallint
ORDER BY rating DESC NULLS LAST, created_at DESC
LIMIT $1;

-- name: MarkMoviePlayed :one
INSERT INTO /* TEMPLATE: schema */playback_progress (id, profile_id, media_item_id, episode_id, position_seconds, duration_seconds, completed, play_count, last_played_at, updated_at)
VALUES ($1, $2, $3, NULL, 0, 0, $4, CASE WHEN $4 THEN 1 ELSE 0 END, CASE WHEN $4 THEN NOW() ELSE NULL END, NOW())
ON CONFLICT (profile_id, media_item_id) WHERE episode_id IS NULL
DO UPDATE SET
    completed = EXCLUDED.completed,
    position_seconds = CASE WHEN EXCLUDED.completed THEN playback_progress.duration_seconds ELSE 0 END,
    play_count = CASE WHEN EXCLUDED.completed THEN playback_progress.play_count + 1 ELSE 0 END,
    last_played_at = CASE WHEN EXCLUDED.completed THEN NOW() ELSE playback_progress.last_played_at END,
    updated_at = NOW()
RETURNING *;

-- name: MarkEpisodePlayed :one
INSERT INTO /* TEMPLATE: schema */playback_progress (id, profile_id, media_item_id, episode_id, position_seconds, duration_seconds, completed, play_count, last_played_at, updated_at)
VALUES ($1, $2, $3, $4, 0, 0, $5, CASE WHEN $5 THEN 1 ELSE 0 END, CASE WHEN $5 THEN NOW() ELSE NULL END, NOW())
ON CONFLICT (profile_id, media_item_id, episode_id) WHERE episode_id IS NOT NULL
DO UPDATE SET
    completed = EXCLUDED.completed,
    position_seconds = CASE WHEN EXCLUDED.completed THEN playback_progress.duration_seconds ELSE 0 END,
    play_count = CASE WHEN EXCLUDED.completed THEN playback_progress.play_count + 1 ELSE 0 END,
    last_played_at = CASE WHEN EXCLUDED.completed THEN NOW() ELSE playback_progress.last_played_at END,
    updated_at = NOW()
RETURNING *;

-- name: ListCompletedSeriesProgress :many
SELECT DISTINCT ON (pp.media_item_id)
    pp.media_item_id,
    e.season_number,
    e.episode_number,
    pp.updated_at AS last_watched_at
FROM /* TEMPLATE: schema */playback_progress pp
JOIN /* TEMPLATE: schema */episodes e ON e.id = pp.episode_id
JOIN /* TEMPLATE: schema */media_items m ON m.id = pp.media_item_id
WHERE pp.profile_id = $1
  AND pp.completed = TRUE
  AND m.content_rating_rank <= sqlc.arg('max_rating_rank')::smallint
ORDER BY pp.media_item_id, e.season_number DESC, e.episode_number DESC, pp.updated_at DESC;

-- name: GetNextEpisodeAfter :one
SELECT e.*
FROM /* TEMPLATE: schema */episodes e
WHERE e.media_item_id = $1
  AND (
      e.season_number > $2
      OR (e.season_number = $2 AND e.episode_number > $3)
  )
  AND NOT EXISTS (
      SELECT 1 FROM /* TEMPLATE: schema */playback_progress pp
      WHERE pp.profile_id = $4
        AND pp.episode_id = e.id
        AND pp.completed = TRUE
  )
ORDER BY e.season_number ASC, e.episode_number ASC
LIMIT 1;

-- name: EvaluateSmartCollection :many
SELECT m.*
FROM /* TEMPLATE: schema */media_items m
WHERE m.content_rating_rank <= sqlc.arg('max_rating_rank')::smallint
  AND (sqlc.narg('kind')::text IS NULL OR m.kind = sqlc.narg('kind')::text)
  AND (sqlc.narg('genres')::text[] IS NULL OR m.genres && sqlc.narg('genres')::text[])
  AND (sqlc.narg('min_rating')::double precision IS NULL OR m.rating >= sqlc.narg('min_rating')::double precision)
  AND (sqlc.narg('min_year')::int IS NULL OR m.release_year >= sqlc.narg('min_year')::int)
  AND (sqlc.narg('max_year')::int IS NULL OR m.release_year <= sqlc.narg('max_year')::int)
  AND (
      NOT sqlc.arg('hdr_only')::boolean
      OR EXISTS (
          SELECT 1 FROM /* TEMPLATE: schema */media_files mf
          WHERE mf.media_item_id = m.id AND mf.hdr_format IS NOT NULL AND mf.hdr_format <> '' AND mf.missing_since IS NULL
      )
  )
  AND (
      NOT sqlc.arg('unwatched_only')::boolean
      OR NOT EXISTS (
          SELECT 1 FROM /* TEMPLATE: schema */playback_progress pp
          WHERE pp.profile_id = sqlc.arg('profile_id')::uuid AND pp.media_item_id = m.id AND pp.completed = TRUE
      )
  )
ORDER BY
    CASE WHEN sqlc.arg('sort_by')::text = 'rating' THEN m.rating END DESC NULLS LAST,
    CASE WHEN sqlc.arg('sort_by')::text = 'year' THEN m.release_year END DESC NULLS LAST,
    CASE WHEN sqlc.arg('sort_by')::text = 'title' THEN m.title END ASC,
    m.created_at DESC
LIMIT $1;
