-- name: CountUsers :one
SELECT COUNT(*) FROM users;

-- name: CreateUser :one
INSERT INTO users (id, username, email, password_hash, role)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetUserByID :one
SELECT * FROM users WHERE id = $1;

-- name: GetUserByUsername :one
SELECT * FROM users WHERE username = $1;

-- name: GetUserByEmail :one
SELECT * FROM users WHERE email = $1;

-- name: CreateProfile :one
INSERT INTO profiles (id, user_id, name, avatar_url, accent_color, pin_hash, is_kids)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: ListProfilesByUser :many
SELECT * FROM profiles
WHERE user_id = $1
ORDER BY created_at ASC;

-- name: GetProfileByID :one
SELECT * FROM profiles WHERE id = $1;

-- name: CreateRefreshToken :one
INSERT INTO refresh_tokens (id, user_id, profile_id, token_hash, expires_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetRefreshTokenByHash :one
SELECT * FROM refresh_tokens
WHERE token_hash = $1 AND revoked_at IS NULL AND expires_at > NOW();

-- name: RevokeRefreshToken :exec
UPDATE refresh_tokens SET revoked_at = NOW() WHERE id = $1;

-- name: CreateDeviceCode :one
INSERT INTO device_codes (device_code, user_code, device_name, status, expires_at)
VALUES ($1, $2, $3, 'pending', $4)
RETURNING *;

-- name: GetDeviceCode :one
SELECT * FROM device_codes WHERE device_code = $1;

-- name: GetDeviceCodeByUserCode :one
SELECT * FROM device_codes WHERE user_code = $1;

-- name: AuthorizeDeviceCode :one
UPDATE device_codes
SET status = 'authorized', user_id = $2, profile_id = $3
WHERE user_code = $1 AND status = 'pending' AND expires_at > NOW()
RETURNING *;

-- name: ExpireStaleDeviceCodes :exec
UPDATE device_codes
SET status = 'expired'
WHERE status = 'pending' AND expires_at <= NOW();

-- name: RevokeRefreshTokenByHash :exec
UPDATE refresh_tokens SET revoked_at = NOW() WHERE token_hash = $1 AND revoked_at IS NULL;

-- name: RevokeAllUserRefreshTokens :exec
UPDATE refresh_tokens SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL;

-- name: ConsumeDeviceCode :exec
DELETE FROM device_codes WHERE device_code = $1;

-- name: DeleteProfile :execrows
DELETE FROM profiles WHERE id = $1 AND user_id = $2;

-- name: ListUsers :many
SELECT * FROM users ORDER BY created_at ASC;

-- name: UpdateUserPassword :exec
UPDATE users SET password_hash = $2, updated_at = NOW() WHERE id = $1;

-- name: UpdateUserRole :one
UPDATE users SET role = $2, updated_at = NOW() WHERE id = $1 RETURNING *;

-- name: DeleteUser :execrows
DELETE FROM users WHERE id = $1;
