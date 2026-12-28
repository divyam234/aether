-- name: UpsertMoviePlaybackProgress :one
INSERT INTO /* TEMPLATE: schema */playback_progress (id, profile_id, media_item_id, episode_id, position_seconds, duration_seconds, completed, updated_at)
VALUES ($1, $2, $3, NULL, $4, $5, $6, NOW())
ON CONFLICT (profile_id, media_item_id) WHERE episode_id IS NULL
DO UPDATE SET
    position_seconds = EXCLUDED.position_seconds,
    duration_seconds = EXCLUDED.duration_seconds,
    completed = EXCLUDED.completed,
    updated_at = NOW()
RETURNING *;

-- name: UpsertEpisodePlaybackProgress :one
INSERT INTO /* TEMPLATE: schema */playback_progress (id, profile_id, media_item_id, episode_id, position_seconds, duration_seconds, completed, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, NOW())
ON CONFLICT (profile_id, media_item_id, episode_id) WHERE episode_id IS NOT NULL
DO UPDATE SET
    position_seconds = EXCLUDED.position_seconds,
    duration_seconds = EXCLUDED.duration_seconds,
    completed = EXCLUDED.completed,
    updated_at = NOW()
RETURNING *;

-- name: GetLatestPlaybackProgress :one
SELECT * FROM /* TEMPLATE: schema */playback_progress
WHERE profile_id = $1 AND media_item_id = $2
ORDER BY updated_at DESC
LIMIT 1;

-- name: ListPlaybackProgressByMediaItem :many
SELECT * FROM /* TEMPLATE: schema */playback_progress
WHERE profile_id = $1 AND media_item_id = $2
ORDER BY updated_at DESC;

-- name: ListContinueWatching :many
SELECT * FROM /* TEMPLATE: schema */playback_progress
WHERE profile_id = $1 AND completed = FALSE AND position_seconds > 0
ORDER BY updated_at DESC
LIMIT $2;
