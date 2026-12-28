-- name: CreateCollection :one
INSERT INTO collections (id, profile_id, name, kind, description, rules_json)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: ListCollectionsByProfile :many
SELECT c.*, COUNT(ci.media_item_id)::bigint AS item_count
FROM collections c
LEFT JOIN collection_items ci ON ci.collection_id = c.id
WHERE c.profile_id = $1
GROUP BY c.id
ORDER BY c.created_at ASC;

-- name: GetCollection :one
SELECT c.*, COUNT(ci.media_item_id)::bigint AS item_count
FROM collections c
LEFT JOIN collection_items ci ON ci.collection_id = c.id
WHERE c.id = $1
GROUP BY c.id;

-- name: AddCollectionItem :exec
INSERT INTO collection_items (collection_id, media_item_id, position)
VALUES ($1, $2, $3)
ON CONFLICT (collection_id, media_item_id) DO NOTHING;

-- name: RemoveCollectionItem :execrows
DELETE FROM collection_items
WHERE collection_id = $1 AND media_item_id = $2;

-- name: ListCollectionMediaItems :many
SELECT m.*
FROM media_items m
JOIN collection_items ci ON ci.media_item_id = m.id
WHERE ci.collection_id = $1
ORDER BY ci.position ASC, ci.added_at DESC;

-- name: UpdateCollection :one
UPDATE collections
SET name = COALESCE(sqlc.narg('name')::text, name),
    description = COALESCE(sqlc.narg('description')::text, description),
    rules_json = COALESCE(sqlc.narg('rules_json')::jsonb, rules_json),
    updated_at = NOW()
WHERE id = $1 AND profile_id = $2
RETURNING *;

-- name: DeleteCollection :execrows
DELETE FROM collections
WHERE id = $1 AND profile_id = $2 AND kind <> 'watchlist';
