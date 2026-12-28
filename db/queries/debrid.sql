-- name: CreateDebridAccount :one
INSERT INTO /* TEMPLATE: schema */debrid_accounts (
    id, provider, label, api_key_encrypted, key_preview, proxy_url_encrypted, proxy_preview, priority, enabled
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9
)
RETURNING *;

-- name: ListDebridAccounts :many
SELECT * FROM /* TEMPLATE: schema */debrid_accounts ORDER BY priority ASC, created_at ASC;

-- name: ListEnabledDebridAccounts :many
SELECT * FROM /* TEMPLATE: schema */debrid_accounts WHERE enabled = TRUE ORDER BY priority ASC, created_at ASC;

-- name: GetDebridAccount :one
SELECT * FROM /* TEMPLATE: schema */debrid_accounts WHERE id = $1;

-- name: UpdateDebridAccount :one
UPDATE /* TEMPLATE: schema */debrid_accounts
SET label = COALESCE(sqlc.narg('label')::text, label),
    api_key_encrypted = COALESCE(sqlc.narg('api_key_encrypted')::bytea, api_key_encrypted),
    key_preview = COALESCE(sqlc.narg('key_preview')::text, key_preview),
    proxy_url_encrypted = CASE WHEN sqlc.arg('set_proxy')::bool THEN sqlc.narg('proxy_url_encrypted')::bytea ELSE proxy_url_encrypted END,
    proxy_preview = CASE WHEN sqlc.arg('set_proxy')::bool THEN COALESCE(sqlc.narg('proxy_preview')::text, '') ELSE proxy_preview END,
    priority = COALESCE(sqlc.narg('priority')::int, priority),
    enabled = COALESCE(sqlc.narg('enabled')::bool, enabled),
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: UpdateDebridAccountStatus :one
UPDATE /* TEMPLATE: schema */debrid_accounts
SET account_status = sqlc.narg('account_status')::text,
    account_username = sqlc.narg('account_username')::text,
    expires_at = sqlc.narg('expires_at')::timestamptz,
    last_checked_at = NOW(),
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: DeleteDebridAccount :execrows
DELETE FROM /* TEMPLATE: schema */debrid_accounts WHERE id = $1;
