package api

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	gendb "github.com/divyam234/aether/gen/db"
	"github.com/divyam234/aether/internal/catalogsync"
)

// parseCatalogRef parses a catalog ID such as "tmdb:movie:603" or "tmdb:series:1399".
func parseCatalogRef(raw string) (kind, tmdbID string, ok bool) {
	parts := strings.Split(strings.TrimSpace(raw), ":")
	if len(parts) != 3 || parts[0] != "tmdb" {
		return "", "", false
	}
	if parts[1] != "movie" && parts[1] != "series" {
		return "", "", false
	}
	if parts[2] == "" {
		return "", "", false
	}
	return parts[1], parts[2], true
}

func catalogItemToVirtualMediaItem(ci *catalogsync.CatalogItem) gendb.MediaItem {
	extBytes, _ := json.Marshal(ci.ExternalIDsMap())
	genres := ci.GenreNames()
	if genres == nil {
		genres = []string{}
	}
	mi := gendb.MediaItem{
		ID:          uuid.NewSHA1(uuid.NameSpaceURL, []byte(ci.ID)),
		Kind:        ci.Kind,
		Title:       ci.Title,
		Genres:      genres,
		ExternalIds: extBytes,
		AccentColor: "oklch(1 0 0)",
	}
	if ci.OriginalTitle != "" {
		mi.OriginalTitle = pgtype.Text{String: ci.OriginalTitle, Valid: true}
	}
	if ci.Overview != "" {
		mi.Overview = pgtype.Text{String: ci.Overview, Valid: true}
	}
	if ci.Tagline != "" {
		mi.Tagline = pgtype.Text{String: ci.Tagline, Valid: true}
	}
	if ry := ci.ReleaseYear(); ry > 0 {
		mi.ReleaseYear = pgtype.Int4{Int32: ry, Valid: true}
	}
	if ci.VoteAverage > 0 {
		mi.Rating = pgtype.Float8{Float64: ci.VoteAverage, Valid: true}
	}
	if ci.Runtime > 0 {
		mi.RuntimeSeconds = pgtype.Int4{Int32: int32(ci.Runtime * 60), Valid: true}
	}
	if p := ci.PosterURL(); p != "" {
		mi.PosterKey = pgtype.Text{String: p, Valid: true}
	}
	if b := ci.BackdropURL(); b != "" {
		mi.BackdropKey = pgtype.Text{String: b, Valid: true}
	}
	return mi
}

// getMediaItemOrCatalog resolves a media item either read-only from catalog_items
// (for "tmdb:movie:603" / "tmdb:series:1399") or from local media_items (for UUIDs).
func (h *Handler) getMediaItemOrCatalog(ctx context.Context, rawID string) (gendb.MediaItem, bool, error) {
	if kind, tmdbID, ok := parseCatalogRef(rawID); ok {
		if h.catalogSync == nil {
			return gendb.MediaItem{}, true, pgx.ErrNoRows
		}
		ci, err := h.catalogSync.LookupByTMDBID(ctx, kind, tmdbID)
		if err != nil {
			return gendb.MediaItem{}, true, err
		}
		return catalogItemToVirtualMediaItem(ci), true, nil
	}
	id, err := uuid.Parse(strings.TrimSpace(rawID))
	if err != nil {
		return gendb.MediaItem{}, false, pgx.ErrNoRows
	}
	item, err := h.queries.GetMediaItem(ctx, id)
	return item, false, err
}

func encodeCatalogEpisodeUUID(tmdbID string, season, episode int) (uuid.UUID, bool) {
	n, err := strconv.ParseUint(strings.TrimSpace(tmdbID), 10, 48)
	if err != nil || n == 0 || season < 0 || season > 0xffff || episode < 0 || episode > 0xffff {
		return uuid.Nil, false
	}
	raw := fmt.Sprintf("c0000003-%04x-%04x-0000-%012x", season, episode, n)
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, false
	}
	return id, true
}

func decodeCatalogEpisodeUUID(id uuid.UUID) (tmdbID string, season, episode int, ok bool) {
	s := id.String()
	if !strings.HasPrefix(s, "c0000003-") {
		return "", 0, 0, false
	}
	parts := strings.Split(s, "-")
	if len(parts) != 5 || parts[3] != "0000" {
		return "", 0, 0, false
	}
	sNum, err1 := strconv.ParseUint(parts[1], 16, 16)
	eNum, err2 := strconv.ParseUint(parts[2], 16, 16)
	n, err3 := strconv.ParseUint(parts[4], 16, 48)
	if err1 != nil || err2 != nil || err3 != nil || n == 0 {
		return "", 0, 0, false
	}
	return strconv.FormatUint(n, 10), int(sNum), int(eNum), true
}
