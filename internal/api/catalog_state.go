package api

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	gendb "github.com/divyam234/aether/gen/db"
	"github.com/divyam234/aether/gen/oas"
	"github.com/divyam234/aether/internal/catalogsync"
)

func (h *Handler) upsertCatalogProgress(ctx context.Context, profileID uuid.UUID, catalogID string, season, episode int, pos, dur float64, completed bool) error {
	_, err := h.pool.Exec(ctx, gendb.RenderSchema(`
INSERT INTO /* TEMPLATE: schema */catalog_playback_progress
  (profile_id, catalog_id, season_number, episode_number, position_seconds, duration_seconds, completed, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, NOW())
ON CONFLICT (profile_id, catalog_id, season_number, episode_number) DO UPDATE SET
  position_seconds = EXCLUDED.position_seconds,
  duration_seconds = GREATEST(EXCLUDED.duration_seconds, /* TEMPLATE: schema */catalog_playback_progress.duration_seconds),
  completed = EXCLUDED.completed,
  updated_at = NOW()
`), profileID, catalogID, season, episode, pos, dur, completed)
	if err == nil && (completed || pos > 60) && h.discovery != nil {
		h.discovery.InvalidateForYouCache(profileID)
	}
	return err
}

func (h *Handler) listCatalogContinueWatching(ctx context.Context, profileID uuid.UUID, limit int) ([]oas.ContinueWatchingItem, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := h.pool.Query(ctx, gendb.RenderSchema(`
SELECT p.catalog_id, p.season_number, p.episode_number, p.position_seconds, p.duration_seconds, p.completed, p.updated_at, c.metadata
FROM /* TEMPLATE: schema */catalog_playback_progress p
JOIN /* TEMPLATE: schema */catalog_items c ON c.id = p.catalog_id
WHERE p.profile_id = $1
  AND p.completed = FALSE
  AND p.position_seconds > 10
ORDER BY p.updated_at DESC
LIMIT $2
`), profileID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []oas.ContinueWatchingItem
	for rows.Next() {
		var (
			catalogID string
			season    int
			episode   int
			pos, dur  float64
			completed bool
			updatedAt time.Time
			metaBytes []byte
		)
		if err := rows.Scan(&catalogID, &season, &episode, &pos, &dur, &completed, &updatedAt, &metaBytes); err != nil {
			continue
		}
		var ci catalogsync.CatalogItem
		if err := json.Unmarshal(metaBytes, &ci); err != nil {
			continue
		}
		vmi := catalogItemToVirtualMediaItem(&ci)
		oasMedia := toOASMediaItem(vmi)
		prog := oas.PlaybackProgress{
			ProfileId:       toOasUUID(profileID),
			MediaItemId:     toOasUUID(vmi.ID),
			PositionSeconds: pos,
			DurationSeconds: dur,
			Completed:       completed,
			UpdatedAt:       updatedAt,
		}
		cw := oas.ContinueWatchingItem{
			Media:    oasMedia,
			Progress: prog,
		}
		if season > 0 && episode > 0 {
			tmdbID := ci.ExternalIDsMap()["tmdb"]
			epID, ok := encodeCatalogEpisodeUUID(tmdbID, season, episode)
			if !ok {
				epID = uuid.NewSHA1(uuid.NameSpaceURL, []byte(fmt.Sprintf("%s:s%de%d", catalogID, season, episode)))
			}
			cw.Progress.EpisodeId = oas.NewOptUUID(toOasUUID(epID))
			cw.Episode = oas.NewOptEpisode(oas.Episode{
				ID:            toOasUUID(epID),
				SeasonId:      toOasUUID(uuid.NewSHA1(uuid.NameSpaceURL, []byte(fmt.Sprintf("%s:s%d", catalogID, season)))),
				MediaItemId:   toOasUUID(vmi.ID),
				SeasonNumber:  int32(season),
				EpisodeNumber: int32(episode),
				Title:         fmt.Sprintf("S%02dE%02d", season, episode),
				Files:         []oas.MediaFile{},
			})
		}
		out = append(out, cw)
	}
	return out, nil
}

func (h *Handler) listCatalogProgressForItem(ctx context.Context, profileID uuid.UUID, catalogID string, mediaID uuid.UUID, tmdbID string) (oas.OptPlaybackProgress, map[uuid.UUID]oas.PlaybackProgress) {
	epProg := make(map[uuid.UUID]oas.PlaybackProgress)
	var latest oas.OptPlaybackProgress

	rows, err := h.pool.Query(ctx, gendb.RenderSchema(`
SELECT season_number, episode_number, position_seconds, duration_seconds, completed, updated_at
FROM /* TEMPLATE: schema */catalog_playback_progress
WHERE profile_id = $1 AND catalog_id = $2
ORDER BY updated_at DESC
`), profileID, catalogID)
	if err != nil {
		return latest, epProg
	}
	defer rows.Close()

	for rows.Next() {
		var (
			season, episode int
			pos, dur        float64
			completed       bool
			updatedAt       time.Time
		)
		if err := rows.Scan(&season, &episode, &pos, &dur, &completed, &updatedAt); err != nil {
			continue
		}
		prog := oas.PlaybackProgress{
			ProfileId:       toOasUUID(profileID),
			MediaItemId:     toOasUUID(mediaID),
			PositionSeconds: pos,
			DurationSeconds: dur,
			Completed:       completed,
			UpdatedAt:       updatedAt,
		}
		if season > 0 && episode > 0 {
			epID, ok := encodeCatalogEpisodeUUID(tmdbID, season, episode)
			if !ok {
				epID = uuid.NewSHA1(uuid.NameSpaceURL, []byte(fmt.Sprintf("%s:s%de%d", catalogID, season, episode)))
			}
			prog.EpisodeId = oas.NewOptUUID(toOasUUID(epID))
			epProg[epID] = prog
		}
		if !latest.Set {
			latest = oas.NewOptPlaybackProgress(prog)
		}
	}
	return latest, epProg
}

func (h *Handler) addCatalogCollectionItem(ctx context.Context, collectionID uuid.UUID, catalogID string) error {
	_, err := h.pool.Exec(ctx, gendb.RenderSchema(`
INSERT INTO /* TEMPLATE: schema */catalog_collection_items (collection_id, catalog_id, added_at)
VALUES ($1, $2, NOW())
ON CONFLICT (collection_id, catalog_id) DO NOTHING
`), collectionID, catalogID)
	return err
}

func (h *Handler) removeCatalogCollectionItem(ctx context.Context, collectionID uuid.UUID, catalogID string) error {
	_, err := h.pool.Exec(ctx, gendb.RenderSchema(`
DELETE FROM /* TEMPLATE: schema */catalog_collection_items
WHERE collection_id = $1 AND catalog_id = $2
`), collectionID, catalogID)
	return err
}

func (h *Handler) listCatalogCollectionItems(ctx context.Context, collectionID uuid.UUID) ([]oas.MediaItem, error) {
	rows, err := h.pool.Query(ctx, gendb.RenderSchema(`
SELECT c.metadata
FROM /* TEMPLATE: schema */catalog_collection_items ci
JOIN /* TEMPLATE: schema */catalog_items c ON c.id = ci.catalog_id
WHERE ci.collection_id = $1
ORDER BY ci.added_at DESC
`), collectionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []oas.MediaItem
	for rows.Next() {
		var metaBytes []byte
		if err := rows.Scan(&metaBytes); err != nil {
			continue
		}
		var ci catalogsync.CatalogItem
		if err := json.Unmarshal(metaBytes, &ci); err != nil {
			continue
		}
		out = append(out, toOASMediaItem(catalogItemToVirtualMediaItem(&ci)))
	}
	return out, nil
}
