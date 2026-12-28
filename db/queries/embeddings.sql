-- name: GetEmbeddingConfig :one
SELECT * FROM /* TEMPLATE: schema */embedding_config WHERE id = 1;

-- name: UpsertEmbeddingConfig :one
INSERT INTO /* TEMPLATE: schema */embedding_config (id, enabled, endpoint_url, model, api_key_encrypted, key_preview, dimensions, updated_at)
VALUES (1, $1, $2, $3, $4, $5, $6, NOW())
ON CONFLICT (id) DO UPDATE
SET enabled = EXCLUDED.enabled,
    endpoint_url = EXCLUDED.endpoint_url,
    model = EXCLUDED.model,
    api_key_encrypted = COALESCE(EXCLUDED.api_key_encrypted, embedding_config.api_key_encrypted),
    key_preview = CASE WHEN EXCLUDED.key_preview <> '' THEN EXCLUDED.key_preview ELSE embedding_config.key_preview END,
    dimensions = CASE WHEN EXCLUDED.dimensions > 0 THEN EXCLUDED.dimensions ELSE embedding_config.dimensions END,
    updated_at = NOW()
RETURNING *;

-- name: UpsertMediaEmbedding :exec
INSERT INTO /* TEMPLATE: schema */media_embeddings (media_item_id, model, dimensions, text_hash, embedding, updated_at)
VALUES ($1, $2, $3, $4, $5, NOW())
ON CONFLICT (media_item_id) DO UPDATE
SET model = EXCLUDED.model,
    dimensions = EXCLUDED.dimensions,
    text_hash = EXCLUDED.text_hash,
    embedding = EXCLUDED.embedding,
    updated_at = NOW();

-- name: GetMediaEmbeddingHash :one
SELECT text_hash
FROM /* TEMPLATE: schema */media_embeddings
WHERE media_item_id = $1 AND model = $2;

-- name: ListMediaEmbeddingHashesByModel :many
SELECT media_item_id, text_hash
FROM /* TEMPLATE: schema */media_embeddings
WHERE model = $1;

-- name: GetMediaEmbeddingsByIDs :many
SELECT media_item_id, dimensions, embedding
FROM /* TEMPLATE: schema */media_embeddings
WHERE model = $1
  AND media_item_id = ANY(sqlc.arg('ids')::uuid[]);

-- name: SearchEmbeddingsByVector :many
SELECT media_item_id,
       (1.0 - (embedding <=> sqlc.arg('query_vector')::halfvec))::float8 AS similarity
FROM /* TEMPLATE: schema */media_embeddings
WHERE model = sqlc.arg('model')
  AND dimensions = sqlc.arg('dimensions')
ORDER BY embedding <=> sqlc.arg('query_vector')::halfvec ASC
LIMIT sqlc.arg('limit_count');

-- name: HybridVibeSearch :many
WITH semantic AS MATERIALIZED (
    SELECT e.media_item_id AS id,
           (1.0 - (e.embedding <=> sqlc.arg('query_vector')::halfvec))::float8 AS sim,
           ROW_NUMBER() OVER (ORDER BY e.embedding <=> sqlc.arg('query_vector')::halfvec ASC) AS r
    FROM /* TEMPLATE: schema */media_embeddings e
    WHERE e.model = sqlc.arg('model')
      AND e.dimensions = sqlc.arg('dimensions')
    ORDER BY e.embedding <=> sqlc.arg('query_vector')::halfvec ASC
    LIMIT 60
),
lexical AS MATERIALIZED (
    SELECT m.id,
           ROW_NUMBER() OVER (ORDER BY ts_rank_cd(m.search_vector, websearch_to_tsquery('english', sqlc.arg('query_text'))) DESC) AS r
    FROM /* TEMPLATE: schema */media_items m
    WHERE m.search_vector @@ websearch_to_tsquery('english', sqlc.arg('query_text'))
      AND m.content_rating_rank <= sqlc.arg('max_rating_rank')::smallint
      AND (sqlc.arg('kind')::text = '' OR m.kind = sqlc.arg('kind')::text)
    LIMIT 60
)
SELECT m.id AS media_item_id,
       (COALESCE(1.0 / (60.0 + s.r), 0.0) + COALESCE(1.0 / (60.0 + l.r), 0.0))::float8 AS rrf_score,
       COALESCE(s.sim, 0.0)::float8 AS semantic_sim
FROM semantic s
FULL OUTER JOIN lexical l ON s.id = l.id
JOIN /* TEMPLATE: schema */media_items m ON m.id = COALESCE(s.id, l.id)
WHERE m.content_rating_rank <= sqlc.arg('max_rating_rank')::smallint
  AND (sqlc.arg('kind')::text = '' OR m.kind = sqlc.arg('kind')::text)
ORDER BY rrf_score DESC, semantic_sim DESC
LIMIT sqlc.arg('limit_count');

-- name: SearchSimilarMediaEmbeddings :many
SELECT m.media_item_id,
       (1.0 - (m.embedding <=> target.embedding))::float8 AS similarity
FROM /* TEMPLATE: schema */media_embeddings m
JOIN /* TEMPLATE: schema */media_embeddings target
  ON target.media_item_id = sqlc.arg('target_id')
WHERE target.model = sqlc.arg('model')
  AND m.model = target.model
  AND m.dimensions = target.dimensions
  AND m.media_item_id <> target.media_item_id
ORDER BY m.embedding <=> target.embedding ASC
LIMIT sqlc.arg('limit_count');

-- name: CountMediaEmbeddingsByModel :one
SELECT COUNT(*) FROM /* TEMPLATE: schema */media_embeddings WHERE model = $1;

-- name: CountAllMediaItems :one
SELECT COUNT(*) FROM /* TEMPLATE: schema */media_items;

-- name: ListAllMediaItemsForEmbedding :many
SELECT m.id, m.kind, m.title, m.original_title, m.overview, m.tagline, m.release_year, m.rating, m.genres, m.studios, m.content_rating_rank,
       COALESCE(ARRAY(
           SELECT p.name
           FROM /* TEMPLATE: schema */media_credits mc
           JOIN /* TEMPLATE: schema */people p ON p.id = mc.person_id
           WHERE mc.media_item_id = m.id AND mc.role = 'director'
           ORDER BY mc.credit_order ASC
           LIMIT 3
       ), '{}'::text[])::text[] AS directors,
       COALESCE(ARRAY(
           SELECT p.name
           FROM /* TEMPLATE: schema */media_credits mc
           JOIN /* TEMPLATE: schema */people p ON p.id = mc.person_id
           WHERE mc.media_item_id = m.id AND mc.role = 'actor'
           ORDER BY mc.credit_order ASC
           LIMIT 6
       ), '{}'::text[])::text[] AS cast_names
FROM /* TEMPLATE: schema */media_items m
ORDER BY m.updated_at DESC;

-- name: GetMediaItemsByIDs :many
SELECT * FROM /* TEMPLATE: schema */media_items
WHERE id = ANY(sqlc.arg('ids')::uuid[])
  AND content_rating_rank <= sqlc.arg('max_rating_rank')::smallint;

-- name: DeleteAllMediaEmbeddings :exec
DELETE FROM /* TEMPLATE: schema */media_embeddings;

-- name: UpsertProfileMediaFeedback :exec
INSERT INTO /* TEMPLATE: schema */profile_media_feedback (profile_id, media_item_id, feedback, updated_at)
VALUES ($1, $2, $3, NOW())
ON CONFLICT (profile_id, media_item_id) DO UPDATE
SET feedback = EXCLUDED.feedback,
    updated_at = NOW();

-- name: DeleteProfileMediaFeedback :exec
DELETE FROM /* TEMPLATE: schema */profile_media_feedback
WHERE profile_id = $1 AND media_item_id = $2;

-- name: GetProfileMediaFeedback :one
SELECT feedback
FROM /* TEMPLATE: schema */profile_media_feedback
WHERE profile_id = $1 AND media_item_id = $2;
