package api

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/google/uuid"

	gendb "github.com/divyam234/aether/gen/db"
	"github.com/divyam234/aether/gen/oas"
	"github.com/divyam234/aether/internal/auth"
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
