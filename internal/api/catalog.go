package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	gendb "github.com/divyam234/aether/gen/db"
	"github.com/divyam234/aether/gen/oas"
	"github.com/divyam234/aether/internal/resolver"
)

func (h *Handler) BrowseCatalogs(ctx context.Context, params oas.BrowseCatalogsParams) (oas.BrowseCatalogsRes, error) {
	opts := resolver.CatalogBrowseOptions{}
	if params.Kind.Set {
		opts.Kind = string(params.Kind.Value)
	}
	if params.AddonId.Set {
		id := fromOasUUID(params.AddonId.Value)
		opts.AddonID = &id
	}
	if params.CatalogId.Set {
		opts.CatalogID = params.CatalogId.Value
	}
	if params.Genre.Set {
		opts.Genre = params.Genre.Value
	}
	if params.Search.Set {
		opts.Search = params.Search.Value
	}
	if params.Skip.Set {
		opts.Skip = params.Skip.Value
	}

	res, err := h.resolver.BrowseCatalogs(ctx, opts)
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.BrowseCatalogsInternalServerError)(&e), nil
	}

	catalogs := make([]oas.CatalogSourceSummary, 0, len(res.Catalogs))
	for _, c := range res.Catalogs {
		genres := c.Genres
		if genres == nil {
			genres = []string{}
		}
		catalogs = append(catalogs, oas.CatalogSourceSummary{
			AddonId:   toOasUUID(c.AddonID),
			AddonName: c.AddonName,
			Type:      c.Type,
			CatalogId: c.CatalogID,
			Name:      c.Name,
			Genres:    genres,
		})
	}

	items := make([]oas.CatalogItem, 0, len(res.Items))
	for _, it := range res.Items {
		genres := it.Genres
		if genres == nil {
			genres = []string{}
		}
		ext := oas.ExternalIds{}
		if v := it.ExternalIDs["imdb"]; v != "" {
			ext.Imdb = oas.NewOptString(v)
		}
		if v := it.ExternalIDs["tmdb"]; v != "" {
			ext.Tmdb = oas.NewOptString(v)
		}
		if v := it.ExternalIDs["tvdb"]; v != "" {
			ext.Tvdb = oas.NewOptString(v)
		}
		if v := it.ExternalIDs["anilist"]; v != "" {
			ext.Anilist = oas.NewOptString(v)
		}
		oi := oas.CatalogItem{
			ID:              it.ID,
			Kind:            oas.MediaKind(it.Kind),
			Title:           it.Title,
			Genres:          genres,
			ExternalIds:     ext,
			SourceAddonName: it.SourceAddonName,
			HasLocalFile:    it.HasLocalFile,
		}
		if it.Overview != "" {
			oi.Overview = oas.NewOptString(it.Overview)
		}
		if it.ReleaseYear > 0 {
			oi.ReleaseYear = oas.NewOptInt32(it.ReleaseYear)
		}
		if it.Rating > 0 {
			oi.Rating = oas.NewOptFloat64(it.Rating)
		}
		if it.PosterURL != "" {
			oi.PosterUrl = oas.NewOptString(it.PosterURL)
		}
		if it.BackdropURL != "" {
			oi.BackdropUrl = oas.NewOptString(it.BackdropURL)
		}
		if it.SourceAddonID != nil {
			oi.SourceAddonId = oas.NewOptUUID(toOasUUID(*it.SourceAddonID))
		}
		if it.LocalMediaID != nil {
			oi.LocalMediaId = oas.NewOptUUID(toOasUUID(*it.LocalMediaID))
		}
		items = append(items, oi)
	}
	return &oas.CatalogBrowseResponse{Items: items, Catalogs: catalogs}, nil
}

func (h *Handler) MaterializeCatalogItem(ctx context.Context, req *oas.MaterializeCatalogRequest) (oas.MaterializeCatalogItemRes, error) {
	extID := strings.TrimSpace(req.ExternalId)
	if extID == "" {
		e := errEnv("invalid_input", "externalId is required")
		return (*oas.MaterializeCatalogItemBadRequest)(&e), nil
	}

	var imdbParam, tmdbParam, anilistParam pgtype.Text
	extMap := make(map[string]string)
	if req.ExternalIds.Set {
		if req.ExternalIds.Value.Imdb.Set && strings.TrimSpace(req.ExternalIds.Value.Imdb.Value) != "" {
			extMap["imdb"] = strings.TrimSpace(req.ExternalIds.Value.Imdb.Value)
		}
		if req.ExternalIds.Value.Tmdb.Set && strings.TrimSpace(req.ExternalIds.Value.Tmdb.Value) != "" {
			extMap["tmdb"] = strings.TrimSpace(req.ExternalIds.Value.Tmdb.Value)
		}
		if req.ExternalIds.Value.Tvdb.Set && strings.TrimSpace(req.ExternalIds.Value.Tvdb.Value) != "" {
			extMap["tvdb"] = strings.TrimSpace(req.ExternalIds.Value.Tvdb.Value)
		}
		if req.ExternalIds.Value.Anilist.Set && strings.TrimSpace(req.ExternalIds.Value.Anilist.Value) != "" {
			extMap["anilist"] = strings.TrimSpace(req.ExternalIds.Value.Anilist.Value)
		}
	}
	if strings.HasPrefix(extID, "tt") {
		extMap["imdb"] = extID
	} else if strings.HasPrefix(extID, "tmdb:") {
		parts := strings.Split(extID, ":")
		extMap["tmdb"] = parts[len(parts)-1]
	} else if strings.HasPrefix(extID, "anilist:") {
		extMap["anilist"] = strings.TrimPrefix(extID, "anilist:")
	}

	if v := extMap["imdb"]; v != "" {
		imdbParam = pgtype.Text{String: v, Valid: true}
	}
	if v := extMap["tmdb"]; v != "" {
		tmdbParam = pgtype.Text{String: v, Valid: true}
	}
	if v := extMap["anilist"]; v != "" {
		anilistParam = pgtype.Text{String: v, Valid: true}
	}

	if imdbParam.Valid || tmdbParam.Valid || anilistParam.Valid {
		existing, err := h.queries.FindMediaItemByExternalID(ctx, gendb.FindMediaItemByExternalIDParams{
			Imdb:    imdbParam,
			Tmdb:    tmdbParam,
			Anilist: anilistParam,
		})
		if err == nil {
			out := toOASMediaItem(existing)
			return &out, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			e := errEnv("internal_error", err.Error())
			return (*oas.MaterializeCatalogItemInternalServerError)(&e), nil
		}
	}

	kind := string(req.Kind)
	var preferredAddon *uuid.UUID
	if req.AddonId.Set {
		id := fromOasUUID(req.AddonId.Value)
		preferredAddon = &id
	}

	meta, _ := h.resolver.FetchMeta(ctx, preferredAddon, kind, extID)

	title := ""
	overview := ""
	var releaseYear int32
	var rating float64
	var runtimeSecs int32
	genres := []string{}
	posterURL := ""
	backdropURL := ""
	var extraVideos []resolver.MetaVideo

	if meta != nil {
		title = meta.Title
		overview = meta.Overview
		releaseYear = meta.ReleaseYear
		rating = meta.Rating
		runtimeSecs = meta.RuntimeSecs
		if len(meta.Genres) > 0 {
			genres = meta.Genres
		}
		posterURL = meta.PosterURL
		backdropURL = meta.BackdropURL
		for k, v := range meta.ExternalIDs {
			if v != "" {
				extMap[k] = v
			}
		}
		extraVideos = meta.Videos
	} else if h.discovery != nil {
		if dMeta, dErr := h.discovery.ResolveMetadata(ctx, kind, extMap); dErr == nil && dMeta != nil {
			title = dMeta.Title
			overview = dMeta.Overview
			releaseYear = dMeta.ReleaseYear
			rating = dMeta.Rating
			runtimeSecs = dMeta.RuntimeSecs
			if len(dMeta.Genres) > 0 {
				genres = dMeta.Genres
			}
			posterURL = dMeta.PosterURL
			backdropURL = dMeta.BackdropURL
			for k, v := range dMeta.ExternalIDs {
				if v != "" {
					extMap[k] = v
				}
			}
			for _, ep := range dMeta.Episodes {
				extraVideos = append(extraVideos, resolver.MetaVideo{
					Season:   ep.Season,
					Episode:  ep.Episode,
					Title:    ep.Title,
					Overview: ep.Overview,
					StillURL: ep.StillURL,
				})
			}
		}
	}
	if title == "" && req.Title.Set {
		title = strings.TrimSpace(req.Title.Value)
	}
	if title == "" {
		e := errEnv("invalid_input", "could not resolve metadata title for catalog item")
		return (*oas.MaterializeCatalogItemBadRequest)(&e), nil
	}
	if overview == "" && req.Overview.Set {
		overview = req.Overview.Value
	}
	if releaseYear == 0 && req.ReleaseYear.Set {
		releaseYear = req.ReleaseYear.Value
	}
	if rating == 0 && req.Rating.Set {
		rating = req.Rating.Value
	}
	if len(genres) == 0 && len(req.Genres) > 0 {
		genres = req.Genres
	}
	if posterURL == "" && req.PosterUrl.Set {
		posterURL = req.PosterUrl.Value
	}
	if backdropURL == "" && req.BackdropUrl.Set {
		backdropURL = req.BackdropUrl.Value
	}

	extBytes, _ := json.Marshal(extMap)
	mediaID, err := uuid.NewV7()
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.MaterializeCatalogItemInternalServerError)(&e), nil
	}

	item, err := h.queries.CreateMediaItem(ctx, gendb.CreateMediaItemParams{
		ID:             mediaID,
		Kind:           kind,
		Title:          title,
		Overview:       pgtype.Text{String: overview, Valid: overview != ""},
		ReleaseYear:    pgtype.Int4{Int32: releaseYear, Valid: releaseYear > 0},
		Rating:         pgtype.Float8{Float64: rating, Valid: rating > 0},
		RuntimeSeconds: pgtype.Int4{Int32: runtimeSecs, Valid: runtimeSecs > 0},
		Genres:         genres,
		ExternalIds:    extBytes,
		PosterKey:      pgtype.Text{String: posterURL, Valid: posterURL != ""},
		BackdropKey:    pgtype.Text{String: backdropURL, Valid: backdropURL != ""},
		AccentColor:    "oklch(1 0 0)",
	})
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.MaterializeCatalogItemInternalServerError)(&e), nil
	}
	_ = h.queries.RefreshMediaItemSearchVector(ctx, item.ID)
	if h.embeddings != nil {
		h.embeddings.IndexMediaItemAsync(item)
	}

	// Populate seasons & episodes when materializing a series with remote meta videos.
	if kind == "series" && len(extraVideos) > 0 {
		seasonIDs := make(map[int32]uuid.UUID)
		for _, v := range extraVideos {
			sid, exists := seasonIDs[v.Season]
			if !exists {
				newSID, err := uuid.NewV7()
				if err != nil {
					continue
				}
				sRow, sErr := h.queries.UpsertSeason(ctx, gendb.UpsertSeasonParams{
					ID:           newSID,
					MediaItemID:  item.ID,
					SeasonNumber: v.Season,
					Title:        fmt.Sprintf("Season %d", v.Season),
				})
				if sErr != nil {
					continue
				}
				sid = sRow.ID
				seasonIDs[v.Season] = sid
			}
			epID, err := uuid.NewV7()
			if err != nil {
				continue
			}
			_, _ = h.queries.UpsertEpisode(ctx, gendb.UpsertEpisodeParams{
				ID:            epID,
				SeasonID:      sid,
				MediaItemID:   item.ID,
				SeasonNumber:  v.Season,
				EpisodeNumber: v.Episode,
				Title:         v.Title,
				Overview:      pgtype.Text{String: v.Overview, Valid: v.Overview != ""},
				StillKey:      pgtype.Text{String: v.StillURL, Valid: v.StillURL != ""},
			})
		}
	}

	out := toOASMediaItem(item)
	return &out, nil
}
