-- name: ListDiscoveryProviders :many
SELECT * FROM /* TEMPLATE: schema */discovery_providers ORDER BY provider ASC;

-- name: GetDiscoveryProvider :one
SELECT * FROM /* TEMPLATE: schema */discovery_providers WHERE provider = $1;

-- name: UpsertDiscoveryProvider :one
INSERT INTO /* TEMPLATE: schema */discovery_providers (provider, api_key_encrypted, key_preview, enabled, updated_at)
VALUES ($1, $2, $3, $4, NOW())
ON CONFLICT (provider) DO UPDATE
SET api_key_encrypted = COALESCE(EXCLUDED.api_key_encrypted, discovery_providers.api_key_encrypted),
    key_preview = CASE WHEN EXCLUDED.key_preview <> '' THEN EXCLUDED.key_preview ELSE discovery_providers.key_preview END,
    enabled = EXCLUDED.enabled,
    updated_at = NOW()
RETURNING *;

-- name: CreateCuratedList :one
INSERT INTO /* TEMPLATE: schema */curated_lists (id, provider, name, external_ref, kind, enabled, priority)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: ListCuratedLists :many
SELECT * FROM /* TEMPLATE: schema */curated_lists ORDER BY priority ASC, created_at ASC;

-- name: ListEnabledCuratedLists :many
SELECT * FROM /* TEMPLATE: schema */curated_lists WHERE enabled = TRUE ORDER BY priority ASC, created_at ASC;

-- name: GetCuratedList :one
SELECT * FROM /* TEMPLATE: schema */curated_lists WHERE id = $1;

-- name: UpdateCuratedList :one
UPDATE /* TEMPLATE: schema */curated_lists
SET name = COALESCE(sqlc.narg('name'), name),
    external_ref = COALESCE(sqlc.narg('external_ref'), external_ref),
    kind = COALESCE(sqlc.narg('kind'), kind),
    enabled = COALESCE(sqlc.narg('enabled'), enabled),
    priority = COALESCE(sqlc.narg('priority'), priority),
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: DeleteCuratedList :execrows
DELETE FROM /* TEMPLATE: schema */curated_lists WHERE id = $1;

-- name: ListProfileTasteSignals :many
SELECT
    m.id,
    m.kind,
    m.title,
    m.genres,
    m.studios,
    m.rating,
    m.external_ids,
    EXISTS (
        SELECT 1 FROM /* TEMPLATE: schema */playback_progress pp
        WHERE pp.profile_id = $1 AND pp.media_item_id = m.id AND pp.completed = TRUE
    ) AS is_completed,
    EXISTS (
        SELECT 1 FROM /* TEMPLATE: schema */playback_progress pp
        WHERE pp.profile_id = $1 AND pp.media_item_id = m.id AND pp.position_seconds > 60
    ) AS is_started,
    EXISTS (
        SELECT 1
        FROM /* TEMPLATE: schema */collection_items ci
        JOIN /* TEMPLATE: schema */collections c ON c.id = ci.collection_id
        WHERE c.profile_id = $1 AND ci.media_item_id = m.id
    ) AS in_collection,
    COALESCE((
        SELECT MAX(CASE WHEN pp.completed THEN 1.0 WHEN pp.duration_seconds > 0 THEN LEAST(1.0, pp.position_seconds / pp.duration_seconds) ELSE 0.0 END)
        FROM /* TEMPLATE: schema */playback_progress pp
        WHERE pp.profile_id = $1 AND pp.media_item_id = m.id
    ), 0.0)::float8 AS completion_ratio,
    COALESCE((
        SELECT MAX(pp.play_count)
        FROM /* TEMPLATE: schema */playback_progress pp
        WHERE pp.profile_id = $1 AND pp.media_item_id = m.id
    ), 0)::int4 AS play_count,
    COALESCE((
        SELECT MAX(COALESCE(pp.last_played_at, pp.updated_at))
        FROM /* TEMPLATE: schema */playback_progress pp
        WHERE pp.profile_id = $1 AND pp.media_item_id = m.id
    ), (
        SELECT pf.updated_at FROM /* TEMPLATE: schema */profile_media_feedback pf
        WHERE pf.profile_id = $1 AND pf.media_item_id = m.id
    ), m.updated_at)::timestamptz AS last_interacted_at,
    COALESCE((
        SELECT pf.feedback FROM /* TEMPLATE: schema */profile_media_feedback pf
        WHERE pf.profile_id = $1 AND pf.media_item_id = m.id
    ), '')::text AS feedback
FROM /* TEMPLATE: schema */media_items m
WHERE m.content_rating_rank <= $2
  AND (
      EXISTS (SELECT 1 FROM /* TEMPLATE: schema */playback_progress pp WHERE pp.profile_id = $1 AND pp.media_item_id = m.id)
      OR EXISTS (
          SELECT 1
          FROM /* TEMPLATE: schema */collection_items ci
          JOIN /* TEMPLATE: schema */collections c ON c.id = ci.collection_id
          WHERE c.profile_id = $1 AND ci.media_item_id = m.id
      )
      OR EXISTS (
          SELECT 1 FROM /* TEMPLATE: schema */profile_media_feedback pf
          WHERE pf.profile_id = $1 AND pf.media_item_id = m.id
      )
  )
ORDER BY last_interacted_at DESC
LIMIT 120;
