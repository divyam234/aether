-- name: GetEmbeddingConfig :one
SELECT * FROM embedding_config WHERE id = 1;

-- name: UpsertEmbeddingConfig :one
INSERT INTO embedding_config (id, enabled, endpoint_url, model, api_key_encrypted, key_preview, dimensions, updated_at)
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
INSERT INTO media_embeddings (media_item_id, model, dimensions, text_hash, vector_bytes, updated_at)
VALUES ($1, $2, $3, $4, $5, NOW())
ON CONFLICT (media_item_id) DO UPDATE
SET model = EXCLUDED.model,
    dimensions = EXCLUDED.dimensions,
    text_hash = EXCLUDED.text_hash,
    vector_bytes = EXCLUDED.vector_bytes,
    updated_at = NOW();

-- name: ListMediaEmbeddingsByModel :many
SELECT media_item_id, model, dimensions, text_hash, vector_bytes
FROM media_embeddings
WHERE model = $1;

-- name: CountMediaEmbeddingsByModel :one
SELECT COUNT(*) FROM media_embeddings WHERE model = $1;

-- name: CountAllMediaItems :one
SELECT COUNT(*) FROM media_items;

-- name: ListAllMediaItemsForEmbedding :many
SELECT id, kind, title, original_title, overview, tagline, release_year, rating, genres, studios, content_rating_rank
FROM media_items
ORDER BY updated_at DESC;

-- name: GetMediaItemsByIDs :many
SELECT * FROM media_items
WHERE id = ANY(sqlc.arg('ids')::uuid[])
  AND content_rating_rank <= sqlc.arg('max_rating_rank')::smallint;

-- name: DeleteAllMediaEmbeddings :exec
DELETE FROM media_embeddings;
