-- name: CreateAddon :one
INSERT INTO /* TEMPLATE: schema */addons (id, name, manifest_url, addon_id, version, description, manifest_json, priority, enabled)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: ListAddons :many
SELECT * FROM /* TEMPLATE: schema */addons ORDER BY priority ASC, created_at ASC;

-- name: ListEnabledAddons :many
SELECT * FROM /* TEMPLATE: schema */addons WHERE enabled = TRUE ORDER BY priority ASC, created_at ASC;

-- name: GetAddon :one
SELECT * FROM /* TEMPLATE: schema */addons WHERE id = $1;

-- name: UpdateAddon :one
UPDATE /* TEMPLATE: schema */addons
SET name = COALESCE(sqlc.narg('name')::text, name),
    priority = COALESCE(sqlc.narg('priority')::int, priority),
    enabled = COALESCE(sqlc.narg('enabled')::bool, enabled),
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: DeleteAddon :execrows
DELETE FROM /* TEMPLATE: schema */addons WHERE id = $1;
