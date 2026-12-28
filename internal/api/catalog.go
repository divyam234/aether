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
	"github.com/divyam234/aether/internal/auth"
	"github.com/divyam234/aether/internal/discovery"
	"github.com/divyam234/aether/internal/embeddings"
	"github.com/divyam234/aether/internal/resolver"
	"github.com/divyam234/aether/internal/scanner"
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
	seenKeys := make(map[string]bool, len(res.Items))
	canonicalCatalogKey := func(kind string, ext map[string]string, fallback string) string {
		if v := strings.ToLower(strings.TrimSpace(ext["imdb"])); v != "" {
			return "imdb:" + v
		}
		if v := strings.ToLower(strings.TrimSpace(ext["tmdb"])); v != "" {
			return "tmdb:" + strings.ToLower(kind) + ":" + v
		}
		return strings.ToLower(fallback)
	}

	if strings.TrimSpace(opts.Search) != "" && opts.AddonID == nil && h.catalogSync != nil {
		if localHits, sErr := h.catalogSync.SearchItems(ctx, opts.Kind, opts.Search, 0, 24); sErr == nil && len(localHits) > 0 {
			type presEntry struct {
				id       uuid.UUID
				hasLocal bool
			}
			localByExt := make(map[string]presEntry)
			if rows, rErr := h.queries.ListMediaExternalIDPresence(ctx); rErr == nil {
				for _, row := range rows {
					var ext map[string]string
					_ = json.Unmarshal(row.ExternalIds, &ext)
					ent := presEntry{id: row.ID, hasLocal: row.HasLocalFile}
					if v := strings.ToLower(strings.TrimSpace(ext["imdb"])); v != "" {
						localByExt["imdb:"+v] = ent
					}
					if v := strings.ToLower(strings.TrimSpace(ext["tmdb"])); v != "" {
						localByExt["tmdb:"+strings.ToLower(row.Kind)+":"+v] = ent
					}
				}
			}
			for _, ci := range localHits {
				extMap := ci.ExternalIDsMap()
				k := canonicalCatalogKey(ci.Kind, extMap, ci.ID)
				if seenKeys[k] {
					continue
				}
				seenKeys[k] = true
				ext := oas.ExternalIds{}
				if v := extMap["imdb"]; v != "" {
					ext.Imdb = oas.NewOptString(v)
				}
				if v := extMap["tmdb"]; v != "" {
					ext.Tmdb = oas.NewOptString(v)
				}
				if v := extMap["tvdb"]; v != "" {
					ext.Tvdb = oas.NewOptString(v)
				}
				genres := ci.GenreNames()
				if genres == nil {
					genres = []string{}
				}
				oi := oas.CatalogItem{
					ID:              ci.ID,
					Kind:            oas.MediaKind(ci.Kind),
					Title:           ci.Title,
					Genres:          genres,
					ExternalIds:     ext,
					SourceAddonName: "Local Catalog",
				}
				if ci.Overview != "" {
					oi.Overview = oas.NewOptString(ci.Overview)
				}
				if yr := ci.ReleaseYear(); yr > 0 {
					oi.ReleaseYear = oas.NewOptInt32(yr)
				}
				if ci.VoteAverage > 0 {
					oi.Rating = oas.NewOptFloat64(ci.VoteAverage)
				}
				if poster := ci.PosterURL(); poster != "" {
					oi.PosterUrl = oas.NewOptString(poster)
				}
				if backdrop := ci.BackdropURL(); backdrop != "" {
					oi.BackdropUrl = oas.NewOptString(backdrop)
				}
				if v := strings.ToLower(strings.TrimSpace(extMap["imdb"])); v != "" {
					if hit, ok := localByExt["imdb:"+v]; ok {
						oi.LocalMediaId = oas.NewOptUUID(toOasUUID(hit.id))
						oi.HasLocalFile = hit.hasLocal
					}
				}
				if !oi.LocalMediaId.Set {
					if v := strings.ToLower(strings.TrimSpace(extMap["tmdb"])); v != "" {
						if hit, ok := localByExt["tmdb:"+strings.ToLower(ci.Kind)+":"+v]; ok {
							oi.LocalMediaId = oas.NewOptUUID(toOasUUID(hit.id))
							oi.HasLocalFile = hit.hasLocal
						}
					}
				}
				items = append(items, oi)
			}
		}
	}

	for _, it := range res.Items {
		k := canonicalCatalogKey(it.Kind, it.ExternalIDs, it.ID)
		if seenKeys[k] {
			continue
		}
		seenKeys[k] = true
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

	kind := string(req.Kind)
	if imdbParam.Valid || tmdbParam.Valid || anilistParam.Valid {
		existing, err := h.queries.FindMediaItemByExternalID(ctx, gendb.FindMediaItemByExternalIDParams{
			Kind:    pgtype.Text{String: kind, Valid: kind != ""},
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

	var preferredAddon *uuid.UUID
	if req.AddonId.Set {
		id := fromOasUUID(req.AddonId.Value)
		preferredAddon = &id
	}

	meta, _ := h.resolver.FetchMeta(ctx, preferredAddon, kind, extID)

	title := ""
	originalTitle := ""
	overview := ""
	tagline := ""
	contentRating := ""
	var releaseYear int32
	var rating float64
	var runtimeSecs int32
	genres := []string{}
	studios := []string{}
	posterURL := ""
	backdropURL := ""
	var extraCredits []discovery.ResolvedCredit
	var extraSeasons []discovery.ResolvedSeason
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
	}
	if h.discovery != nil {
		if dMeta, dErr := h.discovery.ResolveMetadata(ctx, kind, extMap); dErr == nil && dMeta != nil {
			if title == "" {
				title = dMeta.Title
			}
			if originalTitle == "" {
				originalTitle = dMeta.OriginalTitle
			}
			if overview == "" {
				overview = dMeta.Overview
			}
			if tagline == "" {
				tagline = dMeta.Tagline
			}
			if contentRating == "" {
				contentRating = dMeta.ContentRating
			}
			if releaseYear == 0 {
				releaseYear = dMeta.ReleaseYear
			}
			if rating == 0 {
				rating = dMeta.Rating
			}
			if runtimeSecs == 0 {
				runtimeSecs = dMeta.RuntimeSecs
			}
			if len(genres) == 0 && len(dMeta.Genres) > 0 {
				genres = dMeta.Genres
			}
			if len(studios) == 0 && len(dMeta.Studios) > 0 {
				studios = dMeta.Studios
			}
			if posterURL == "" {
				posterURL = dMeta.PosterURL
			}
			if backdropURL == "" {
				backdropURL = dMeta.BackdropURL
			}
			for k, v := range dMeta.ExternalIDs {
				if v != "" {
					extMap[k] = v
				}
			}
			extraCredits = dMeta.Credits
			extraSeasons = dMeta.Seasons
			if len(extraVideos) == 0 {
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
		OriginalTitle:  pgtype.Text{String: originalTitle, Valid: originalTitle != ""},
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
	if tagline != "" || contentRating != "" || len(studios) > 0 {
		patchArg := gendb.PatchMediaItemParams{ID: item.ID}
		if tagline != "" {
			patchArg.Tagline = pgtype.Text{String: tagline, Valid: true}
		}
		if contentRating != "" {
			patchArg.ContentRating = pgtype.Text{String: contentRating, Valid: true}
			patchArg.ContentRatingRank = pgtype.Int2{Int16: scanner.ContentRatingRank(contentRating), Valid: true}
		}
		if len(studios) > 0 {
			patchArg.Studios = studios
		}
		if patched, pErr := h.queries.PatchMediaItem(ctx, patchArg); pErr == nil {
			item = patched
		}
	}
	var directors, castNames []string
	for _, c := range extraCredits {
		if strings.TrimSpace(c.Name) == "" {
			continue
		}
		switch c.Role {
		case "director":
			if len(directors) < 3 {
				directors = append(directors, c.Name)
			}
		case "actor":
			if len(castNames) < 6 {
				castNames = append(castNames, c.Name)
			}
		}
		personID, pErr := uuid.NewV7()
		if pErr != nil {
			continue
		}
		person, uErr := h.queries.UpsertPerson(ctx, gendb.UpsertPersonParams{
			ID:          personID,
			Name:        c.Name,
			ProfileKey:  pgtype.Text{String: c.ProfileURL, Valid: c.ProfileURL != ""},
			ExternalIds: []byte(`{}`),
		})
		if uErr != nil {
			continue
		}
		_ = h.queries.UpsertMediaCredit(ctx, gendb.UpsertMediaCreditParams{
			MediaItemID:   item.ID,
			PersonID:      person.ID,
			Role:          c.Role,
			CharacterName: pgtype.Text{String: c.CharacterName, Valid: c.CharacterName != ""},
			CreditOrder:   c.Order,
		})
	}
	_ = h.queries.RefreshMediaItemSearchVector(ctx, item.ID)

	copiedEmbedding := false
	catModel := ""
	if h.catalogSync != nil && extMap["tmdb"] != "" {
		if mName, dims, vec, ok, eErr := h.catalogSync.LookupEmbeddingByTMDBID(ctx, kind, extMap["tmdb"]); eErr == nil && ok {
			catModel = mName
			doc := embeddings.BuildMediaDocument(embeddings.MediaDoc{
				Kind:          item.Kind,
				Title:         item.Title,
				OriginalTitle: item.OriginalTitle.String,
				Overview:      item.Overview.String,
				Tagline:       item.Tagline.String,
				ReleaseYear:   item.ReleaseYear.Int32,
				Rating:        item.Rating.Float64,
				Genres:        item.Genres,
				Studios:       item.Studios,
				Directors:     directors,
				Cast:          castNames,
			})
			hash := embeddings.DocumentHash(mName + ":" + doc)
			if uErr := h.queries.UpsertMediaEmbedding(ctx, gendb.UpsertMediaEmbeddingParams{
				MediaItemID: item.ID,
				Model:       mName,
				Dimensions:  dims,
				TextHash:    hash,
				Embedding:   vec,
			}); uErr == nil {
				copiedEmbedding = true
			}
		}
	}
	if h.embeddings != nil {
		if !copiedEmbedding {
			h.embeddings.IndexMediaItemAsync(item)
		} else if st := h.embeddings.GetStatus(ctx); st.Enabled && st.Configured && st.Model != catModel {
			h.embeddings.IndexMediaItemAsync(item)
		}
	}

	// Populate seasons & episodes when materializing a series with local catalog or remote meta data.
	if kind == "series" && (len(extraSeasons) > 0 || len(extraVideos) > 0) {
		seasonIDs := make(map[int32]uuid.UUID)
		for _, s := range extraSeasons {
			newSID, err := uuid.NewV7()
			if err != nil {
				continue
			}
			sRow, sErr := h.queries.UpsertSeason(ctx, gendb.UpsertSeasonParams{
				ID:           newSID,
				MediaItemID:  item.ID,
				SeasonNumber: s.SeasonNumber,
				Title:        s.Title,
				Overview:     pgtype.Text{String: s.Overview, Valid: s.Overview != ""},
				PosterKey:    pgtype.Text{String: s.PosterURL, Valid: s.PosterURL != ""},
			})
			if sErr != nil {
				continue
			}
			seasonIDs[s.SeasonNumber] = sRow.ID
		}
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

func (h *Handler) GetCatalogSyncStatus(ctx context.Context) (oas.GetCatalogSyncStatusRes, error) {
	if h.catalogSync == nil {
		return &oas.CatalogSyncStatus{}, nil
	}
	st, err := h.catalogSync.GetStatus(ctx)
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.GetCatalogSyncStatusInternalServerError)(&e), nil
	}
	out := oas.CatalogSyncStatus{
		Epoch:              st.Epoch,
		Model:              st.Model,
		Dimensions:         st.Dimensions,
		ItemCount:          st.ItemCount,
		ShelfCount:         st.ShelfCount,
		CalendarCount:      st.CalendarCount,
		LastMode:           st.LastMode,
		LastRecordsApplied: st.LastRecordsApplied,
		LastBytesFetched:   st.LastBytesFetched,
		Syncing:            st.Syncing,
		BaseUrl:            st.BaseURL,
	}
	if !out.Syncing && h.pool != nil {
		var queued bool
		if qErr := h.pool.QueryRow(ctx, gendb.RenderSchema(`
SELECT EXISTS (
    SELECT 1 FROM /* TEMPLATE: schema */river_job
    WHERE kind = 'aether.sync_catalog' AND state = 'available'
)`)).Scan(&queued); qErr == nil && queued {
			out.Syncing = true
		}
	}
	if st.LastSyncedAt != nil {
		out.LastSyncedAt = oas.NewOptDateTime(*st.LastSyncedAt)
	}
	return &out, nil
}

func (h *Handler) TriggerCatalogSync(ctx context.Context) (oas.TriggerCatalogSyncRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.TriggerCatalogSyncUnauthorized)(&e), nil
	}
	if claims.Role != "admin" {
		e := errEnv("forbidden", "admin role required to sync catalog")
		return (*oas.TriggerCatalogSyncForbidden)(&e), nil
	}
	if h.jobsMgr == nil || h.catalogSync == nil {
		e := errEnv("internal_error", "catalog sync unavailable")
		return (*oas.TriggerCatalogSyncInternalServerError)(&e), nil
	}
	jobID, err := h.jobsMgr.EnqueueCatalogSync(ctx)
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.TriggerCatalogSyncInternalServerError)(&e), nil
	}
	return &oas.ScanTriggerResponse{
		JobId:  jobID,
		Status: "queued",
	}, nil
}
