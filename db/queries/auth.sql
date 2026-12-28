-- name: CountUsers :one
SELECT COUNT(*) FROM /* TEMPLATE: schema */users;

-- name: CreateUser :one
INSERT INTO /* TEMPLATE: schema */users (id, username, email, password_hash, role)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetUserByID :one
SELECT * FROM /* TEMPLATE: schema */users WHERE id = $1;

-- name: GetUserByUsername :one
SELECT * FROM /* TEMPLATE: schema */users WHERE username = $1;

-- name: GetUserByEmail :one
SELECT * FROM /* TEMPLATE: schema */users WHERE email = $1;

-- name: CreateProfile :one
INSERT INTO /* TEMPLATE: schema */profiles (id, user_id, name, avatar_url, accent_color, pin_hash, is_kids)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: ListProfilesByUser :many
SELECT * FROM /* TEMPLATE: schema */profiles
WHERE user_id = $1
ORDER BY created_at ASC;

-- name: GetProfileByID :one
SELECT * FROM /* TEMPLATE: schema */profiles WHERE id = $1;

-- name: CreateRefreshToken :one
INSERT INTO /* TEMPLATE: schema */refresh_tokens (id, user_id, profile_id, token_hash, expires_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetRefreshTokenByHash :one
SELECT * FROM /* TEMPLATE: schema */refresh_tokens
WHERE token_hash = $1 AND revoked_at IS NULL AND expires_at > NOW();

-- name: RevokeRefreshToken :exec
UPDATE /* TEMPLATE: schema */refresh_tokens SET revoked_at = NOW() WHERE id = $1;

-- name: CreateDeviceCode :one
INSERT INTO /* TEMPLATE: schema */device_codes (device_code, user_code, device_name, status, expires_at)
VALUES ($1, $2, $3, 'pending', $4)
RETURNING *;

-- name: GetDeviceCode :one
SELECT * FROM /* TEMPLATE: schema */device_codes WHERE device_code = $1;

-- name: GetDeviceCodeByUserCode :one
SELECT * FROM /* TEMPLATE: schema */device_codes WHERE user_code = $1;

-- name: AuthorizeDeviceCode :one
UPDATE /* TEMPLATE: schema */device_codes
SET status = 'authorized', user_id = $2, profile_id = $3
WHERE user_code = $1 AND status = 'pending' AND expires_at > NOW()
RETURNING *;

-- name: ExpireStaleDeviceCodes :exec
UPDATE /* TEMPLATE: schema */device_codes
SET status = 'expired'
WHERE status = 'pending' AND expires_at <= NOW();

-- name: RevokeRefreshTokenByHash :exec
UPDATE /* TEMPLATE: schema */refresh_tokens SET revoked_at = NOW() WHERE token_hash = $1 AND revoked_at IS NULL;

-- name: RevokeAllUserRefreshTokens :exec
UPDATE /* TEMPLATE: schema */refresh_tokens SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL;

-- name: ConsumeDeviceCode :exec
DELETE FROM /* TEMPLATE: schema */device_codes WHERE device_code = $1;

-- name: DeleteProfile :execrows
DELETE FROM /* TEMPLATE: schema */profiles WHERE id = $1 AND user_id = $2;

-- name: ListUsers :many
SELECT * FROM /* TEMPLATE: schema */users ORDER BY created_at ASC;

-- name: UpdateUserPassword :exec
UPDATE /* TEMPLATE: schema */users SET password_hash = $2, updated_at = NOW() WHERE id = $1;

-- name: UpdateUserRole :one
UPDATE /* TEMPLATE: schema */users SET role = $2, updated_at = NOW() WHERE id = $1 RETURNING *;

-- name: DeleteUser :execrows
DELETE FROM /* TEMPLATE: schema */users WHERE id = $1;
