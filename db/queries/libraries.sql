-- name: CreateLibrary :one
INSERT INTO /* TEMPLATE: schema */libraries (id, name, kind, paths, scanner_config, auto_scan)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: ListLibraries :many
SELECT * FROM /* TEMPLATE: schema */libraries ORDER BY created_at ASC;

-- name: GetLibrary :one
SELECT * FROM /* TEMPLATE: schema */libraries WHERE id = $1;

-- name: DeleteLibrary :execrows
DELETE FROM /* TEMPLATE: schema */libraries WHERE id = $1;

-- name: UpdateLibraryLastScanned :exec
UPDATE /* TEMPLATE: schema */libraries SET last_scanned_at = NOW(), updated_at = NOW() WHERE id = $1;

-- name: UpdateLibrary :one
UPDATE /* TEMPLATE: schema */libraries
SET name = COALESCE(sqlc.narg('name')::text, name),
    paths = COALESCE(sqlc.narg('paths')::text[], paths),
    auto_scan = COALESCE(sqlc.narg('auto_scan')::boolean, auto_scan),
    updated_at = NOW()
WHERE id = $1
RETURNING *;
