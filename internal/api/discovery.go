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
	"github.com/divyam234/aether/internal/scanner"
)

func (h *Handler) GetHomeHub(ctx context.Context) (oas.GetHomeHubRes, error) {
	pid, err := h.requireProfileID(ctx)
	if err != nil {
		e := errEnv("unauthorized", err.Error())
		return (*oas.GetHomeHubUnauthorized)(&e), nil
	}
	maxRank := h.maxRatingRankForProfile(ctx)

	cwRows, err := h.queries.ListContinueWatching(ctx, gendb.ListContinueWatchingParams{
		ProfileID: pid,
		Limit:     12,
	})
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.GetHomeHubInternalServerError)(&e), nil
	}
	cwItems := make([]oas.ContinueWatchingItem, 0, len(cwRows))
	for _, r := range cwRows {
		m, mErr := h.queries.GetMediaItem(ctx, r.MediaItemID)
		if mErr != nil || m.ContentRatingRank > maxRank {
			continue
		}
		cwItems = append(cwItems, oas.ContinueWatchingItem{
			Progress: toOASProgress(r),
			Media:    toOASMediaItem(m),
		})
	}

	nextUpItems, err := h.computeNextUp(ctx, pid, maxRank, 12)
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.GetHomeHubInternalServerError)(&e), nil
	}

	recentMovies, err := h.queries.ListRecentlyAddedMedia(ctx, gendb.ListRecentlyAddedMediaParams{
		Kind:          "movie",
		Limit:         16,
		MaxRatingRank: maxRank,
	})
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.GetHomeHubInternalServerError)(&e), nil
	}
	recentSeries, err := h.queries.ListRecentlyAddedMedia(ctx, gendb.ListRecentlyAddedMediaParams{
		Kind:          "series",
		Limit:         16,
		MaxRatingRank: maxRank,
	})
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.GetHomeHubInternalServerError)(&e), nil
	}
	topRated, err := h.queries.ListTopRatedMedia(ctx, gendb.ListTopRatedMediaParams{
		Limit:         16,
		MaxRatingRank: maxRank,
	})
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.GetHomeHubInternalServerError)(&e), nil
	}

	res := &oas.HomeHubResponse{
		ContinueWatching:    cwItems,
		NextUp:              nextUpItems,
		RecentlyAddedMovies: toOASMediaSlice(recentMovies),
		RecentlyAddedSeries: toOASMediaSlice(recentSeries),
		TopRated:            toOASMediaSlice(topRated),
	}
	if len(res.TopRated) > 0 {
		res.Hero = oas.NewOptMediaItem(res.TopRated[0])
	} else if len(res.RecentlyAddedMovies) > 0 {
		res.Hero = oas.NewOptMediaItem(res.RecentlyAddedMovies[0])
	} else if len(res.RecentlyAddedSeries) > 0 {
		res.Hero = oas.NewOptMediaItem(res.RecentlyAddedSeries[0])
	}
	return res, nil
}

func (h *Handler) ListGenres(ctx context.Context) (oas.ListGenresRes, error) {
	rows, err := h.queries.ListGenresWithCounts(ctx, h.maxRatingRankForProfile(ctx))
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.ListGenresInternalServerError)(&e), nil
	}
	items := make([]oas.GenreSummary, 0, len(rows))
	for _, r := range rows {
		name, _ := r.Name.(string)
		if name == "" {
			name = fmt.Sprint(r.Name)
		}
		g := oas.GenreSummary{
			Name:      name,
			ItemCount: r.ItemCount,
		}
		if r.BackdropKey != "" {
			g.BackdropUrl = assetURL(r.BackdropKey)
		}
		items = append(items, g)
	}
	return &oas.GenreListResponse{Items: items}, nil
}

func (h *Handler) GetPersonDetail(ctx context.Context, params oas.GetPersonDetailParams) (oas.GetPersonDetailRes, error) {
	p, err := h.queries.GetPerson(ctx, fromOasUUID(params.PersonId))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			e := errEnv("not_found", "person not found")
			return (*oas.GetPersonDetailNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.GetPersonDetailInternalServerError)(&e), nil
	}
	credits, err := h.queries.ListMediaItemsByPerson(ctx, gendb.ListMediaItemsByPersonParams{
		PersonID:      p.ID,
		MaxRatingRank: h.maxRatingRankForProfile(ctx),
	})
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.GetPersonDetailInternalServerError)(&e), nil
	}
	op := oas.Person{
		ID:   toOasUUID(p.ID),
		Name: p.Name,
	}
	if p.Bio.Valid {
		op.Bio = oas.NewOptString(p.Bio.String)
	}
	if p.ProfileKey.Valid {
		op.ProfileUrl = assetURL(p.ProfileKey.String)
	}
	return &oas.PersonDetailResponse{
		Person:  op,
		Credits: toOASMediaSlice(credits),
	}, nil
}

func (h *Handler) UpdateMediaMetadata(ctx context.Context, req *oas.UpdateMediaRequest, params oas.UpdateMediaMetadataParams) (oas.UpdateMediaMetadataRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.UpdateMediaMetadataUnauthorized)(&e), nil
	}
	if claims.Role != "admin" {
		e := errEnv("forbidden", "admin role required")
		return (*oas.UpdateMediaMetadataForbidden)(&e), nil
	}

	mediaUUID, err := uuid.Parse(params.MediaId)
	if err != nil {
		e := errEnv("not_found", "media item not found")
		return (*oas.UpdateMediaMetadataNotFound)(&e), nil
	}
	arg := gendb.PatchMediaItemParams{
		ID: mediaUUID,
	}
	if req.Title.Set {
		arg.Title = pgtype.Text{String: req.Title.Value, Valid: true}
	}
	if req.OriginalTitle.Set {
		arg.OriginalTitle = pgtype.Text{String: req.OriginalTitle.Value, Valid: true}
	}
	if req.Overview.Set {
		arg.Overview = pgtype.Text{String: req.Overview.Value, Valid: true}
	}
	if req.Tagline.Set {
		arg.Tagline = pgtype.Text{String: req.Tagline.Value, Valid: true}
	}
	if req.ReleaseYear.Set {
		arg.ReleaseYear = pgtype.Int4{Int32: req.ReleaseYear.Value, Valid: true}
	}
	if req.Rating.Set {
		arg.Rating = pgtype.Float8{Float64: req.Rating.Value, Valid: true}
	}
	if req.ContentRating.Set {
		arg.ContentRating = pgtype.Text{String: req.ContentRating.Value, Valid: true}
		arg.ContentRatingRank = pgtype.Int2{Int16: scanner.ContentRatingRank(req.ContentRating.Value), Valid: true}
	}
	if len(req.Genres) > 0 {
		arg.Genres = req.Genres
	}
	if len(req.Studios) > 0 {
		arg.Studios = req.Studios
	}
	if req.ExternalIds.Set {
		ext := make(map[string]string)
		if req.ExternalIds.Value.Tmdb.Set {
			ext["tmdb"] = req.ExternalIds.Value.Tmdb.Value
		}
		if req.ExternalIds.Value.Imdb.Set {
			ext["imdb"] = req.ExternalIds.Value.Imdb.Value
		}
		if req.ExternalIds.Value.Tvdb.Set {
			ext["tvdb"] = req.ExternalIds.Value.Tvdb.Value
		}
		if req.ExternalIds.Value.Anilist.Set {
			ext["anilist"] = req.ExternalIds.Value.Anilist.Value
		}
		arg.ExternalIds, _ = json.Marshal(ext)
	}
	if req.AccentColor.Set {
		arg.AccentColor = pgtype.Text{String: req.AccentColor.Value, Valid: true}
	}
	if req.MetadataLocked.Set {
		arg.MetadataLocked = pgtype.Bool{Bool: req.MetadataLocked.Value, Valid: true}
	}

	updated, err := h.queries.PatchMediaItem(ctx, arg)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			e := errEnv("not_found", "media item not found")
			return (*oas.UpdateMediaMetadataNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.UpdateMediaMetadataInternalServerError)(&e), nil
	}
	_ = h.queries.RefreshMediaItemSearchVector(ctx, updated.ID)
	if h.embeddings != nil {
		h.embeddings.IndexMediaItemAsync(updated)
	}
	out := toOASMediaItem(updated)
	return &out, nil
}

func (h *Handler) IdentifyMedia(ctx context.Context, req *oas.IdentifyMediaRequest, params oas.IdentifyMediaParams) (oas.IdentifyMediaRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.IdentifyMediaUnauthorized)(&e), nil
	}
	if claims.Role != "admin" {
		e := errEnv("forbidden", "admin role required")
		return (*oas.IdentifyMediaForbidden)(&e), nil
	}

	mediaUUID, err := uuid.Parse(params.MediaId)
	if err != nil {
		e := errEnv("not_found", "media item not found")
		return (*oas.IdentifyMediaNotFound)(&e), nil
	}
	item, err := h.queries.GetMediaItem(ctx, mediaUUID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			e := errEnv("not_found", "media item not found")
			return (*oas.IdentifyMediaNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.IdentifyMediaInternalServerError)(&e), nil
	}

	ext := make(map[string]string)
	_ = json.Unmarshal(item.ExternalIds, &ext)
	if req.TmdbId.Set && req.TmdbId.Value != "" {
		ext["tmdb"] = req.TmdbId.Value
	}
	if req.ImdbId.Set && req.ImdbId.Value != "" {
		ext["imdb"] = req.ImdbId.Value
	}
	if req.TvdbId.Set && req.TvdbId.Value != "" {
		ext["tvdb"] = req.TvdbId.Value
	}
	if req.AnilistId.Set && req.AnilistId.Value != "" {
		ext["anilist"] = req.AnilistId.Value
	}
	extBytes, _ := json.Marshal(ext)
	_, _ = h.queries.PatchMediaItem(ctx, gendb.PatchMediaItemParams{
		ID:             item.ID,
		ExternalIds:    extBytes,
		MetadataLocked: pgtype.Bool{Bool: false, Valid: true},
	})

	queryTitle := item.Title
	if req.Query.Set && req.Query.Value != "" {
		queryTitle = req.Query.Value
	}
	year := int(item.ReleaseYear.Int32)
	if req.Year.Set {
		year = int(req.Year.Value)
	}

	var fileID uuid.UUID
	if files, fErr := h.queries.ListMediaFilesByMediaItem(ctx, uuid.NullUUID{UUID: item.ID, Valid: true}); fErr == nil && len(files) > 0 {
		fileID = files[0].ID
	}

	if err := h.jobsMgr.EnrichMediaItem(ctx, item.ID, fileID, item.Kind, queryTitle, year); err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.IdentifyMediaInternalServerError)(&e), nil
	}
	return &oas.ScanTriggerResponse{
		JobId:  0,
		Status: "completed",
	}, nil
}

func (h *Handler) RefreshMedia(ctx context.Context, params oas.RefreshMediaParams) (oas.RefreshMediaRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.RefreshMediaUnauthorized)(&e), nil
	}
	if claims.Role != "admin" {
		e := errEnv("forbidden", "admin role required")
		return (*oas.RefreshMediaForbidden)(&e), nil
	}

	mediaUUID, err := uuid.Parse(params.MediaId)
	if err != nil {
		e := errEnv("not_found", "media item not found")
		return (*oas.RefreshMediaNotFound)(&e), nil
	}
	item, err := h.queries.GetMediaItem(ctx, mediaUUID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			e := errEnv("not_found", "media item not found")
			return (*oas.RefreshMediaNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.RefreshMediaInternalServerError)(&e), nil
	}

	var fileID uuid.UUID
	if files, fErr := h.queries.ListMediaFilesByMediaItem(ctx, uuid.NullUUID{UUID: item.ID, Valid: true}); fErr == nil && len(files) > 0 {
		fileID = files[0].ID
	}

	if err := h.jobsMgr.EnrichMediaItem(ctx, item.ID, fileID, item.Kind, item.Title, int(item.ReleaseYear.Int32)); err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.RefreshMediaInternalServerError)(&e), nil
	}
	return &oas.ScanTriggerResponse{
		JobId:  0,
		Status: "completed",
	}, nil
}

func (h *Handler) GetSimilarMedia(ctx context.Context, params oas.GetSimilarMediaParams) (oas.GetSimilarMediaRes, error) {
	item, _, err := h.getMediaItemOrCatalog(ctx, params.MediaId)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			e := errEnv("not_found", "media item not found")
			return (*oas.GetSimilarMediaNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.GetSimilarMediaInternalServerError)(&e), nil
	}
	limit := int32(12)
	if params.Limit.Set {
		limit = params.Limit.Value
	}

	// Always prefer the 84k local TMDB catalog's pre-computed 768-D embeddings
	// (vchordrq cosine similarity) as the single source of truth for "More Like This".
	if h.catalogSync != nil && len(item.ExternalIds) > 0 {
		var extMap map[string]string
		if json.Unmarshal(item.ExternalIds, &extMap) == nil {
			if tmdbID := strings.TrimSpace(extMap["tmdb"]); tmdbID != "" {
				if recs, rErr := h.catalogSync.RecommendByTMDBID(ctx, item.Kind, tmdbID, int(limit)); rErr == nil && len(recs) > 0 {
					out := make([]oas.MediaItem, 0, len(recs))
					for _, ci := range recs {
						ciExt := ci.ExternalIDsMap()
						ext := oas.ExternalIds{}
						if v := ciExt["imdb"]; v != "" {
							ext.Imdb = oas.NewOptString(v)
						}
						if v := ciExt["tmdb"]; v != "" {
							ext.Tmdb = oas.NewOptString(v)
						}
						if v := ciExt["tvdb"]; v != "" {
							ext.Tvdb = oas.NewOptString(v)
						}
						genres := ci.GenreNames()
						if genres == nil {
							genres = []string{}
						}
						mi := oas.MediaItem{
							ID:          toOasUUID(uuid.NewSHA1(uuid.NameSpaceURL, []byte(ci.ID))),
							Kind:        oas.MediaKind(ci.Kind),
							Title:       ci.Title,
							Genres:      genres,
							AccentColor: "oklch(1 0 0)",
							ExternalIds: ext,
						}
						if ci.Overview != "" {
							mi.Overview = oas.NewOptString(ci.Overview)
						}
						if ry := ci.ReleaseYear(); ry > 0 {
							mi.ReleaseYear = oas.NewOptInt32(ry)
						}
						if ci.VoteAverage > 0 {
							mi.Rating = oas.NewOptFloat64(ci.VoteAverage)
						}
						if ci.PosterURL() != "" {
							mi.PosterUrl = oas.NewOptString(ci.PosterURL())
						}
						if ci.BackdropURL() != "" {
							mi.BackdropUrl = oas.NewOptString(ci.BackdropURL())
						}
						out = append(out, mi)
					}
					return &oas.MediaListResponse{
						Items:  out,
						Total:  int64(len(out)),
						Limit:  limit,
						Offset: 0,
					}, nil
				}
			}
		}
	}

	return &oas.MediaListResponse{
		Items:  []oas.MediaItem{},
		Total:  0,
		Limit:  limit,
		Offset: 0,
	}, nil
}

func (h *Handler) ListMediaSegments(ctx context.Context, params oas.ListMediaSegmentsParams) (oas.ListMediaSegmentsRes, error) {
	if _, _, ok := parseCatalogRef(params.MediaId); ok {
		return &oas.SegmentListResponse{Items: []oas.MediaSegment{}}, nil
	}
	mediaID, err := uuid.Parse(params.MediaId)
	if err != nil {
		e := errEnv("not_found", "media item not found")
		return (*oas.ListMediaSegmentsNotFound)(&e), nil
	}
	if _, err := h.queries.GetMediaItem(ctx, mediaID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			e := errEnv("not_found", "media item not found")
			return (*oas.ListMediaSegmentsNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.ListMediaSegmentsInternalServerError)(&e), nil
	}
	var epID uuid.NullUUID
	if params.EpisodeId.Set {
		epID = uuid.NullUUID{UUID: fromOasUUID(params.EpisodeId.Value), Valid: true}
	}
	rows, err := h.queries.ListMediaSegments(ctx, gendb.ListMediaSegmentsParams{
		MediaItemID: mediaID,
		EpisodeID:   epID,
	})
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.ListMediaSegmentsInternalServerError)(&e), nil
	}
	items := make([]oas.MediaSegment, 0, len(rows))
	for _, s := range rows {
		items = append(items, toOASMediaSegment(s))
	}
	return &oas.SegmentListResponse{Items: items}, nil
}

func (h *Handler) ReplaceMediaSegments(ctx context.Context, req *oas.UpsertSegmentsRequest, params oas.ReplaceMediaSegmentsParams) (oas.ReplaceMediaSegmentsRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.ReplaceMediaSegmentsUnauthorized)(&e), nil
	}
	if claims.Role != "admin" {
		e := errEnv("forbidden", "admin role required to modify media segments")
		return (*oas.ReplaceMediaSegmentsForbidden)(&e), nil
	}
	mediaID, err := uuid.Parse(params.MediaId)
	if err != nil {
		e := errEnv("not_found", "media item not found")
		return (*oas.ReplaceMediaSegmentsNotFound)(&e), nil
	}
	if _, err := h.queries.GetMediaItem(ctx, mediaID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			e := errEnv("not_found", "media item not found")
			return (*oas.ReplaceMediaSegmentsNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.ReplaceMediaSegmentsInternalServerError)(&e), nil
	}
	var epID uuid.NullUUID
	if req.EpisodeId.Set {
		epID = uuid.NullUUID{UUID: fromOasUUID(req.EpisodeId.Value), Valid: true}
	}

	tx, err := h.pool.Begin(ctx)
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.ReplaceMediaSegmentsInternalServerError)(&e), nil
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := h.queries.WithTx(tx)

	if err := qtx.DeleteMediaSegments(ctx, gendb.DeleteMediaSegmentsParams{
		MediaItemID: mediaID,
		EpisodeID:   epID,
	}); err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.ReplaceMediaSegmentsInternalServerError)(&e), nil
	}

	items := make([]oas.MediaSegment, 0, len(req.Segments))
	for _, s := range req.Segments {
		if s.EndSeconds <= s.StartSeconds || s.StartSeconds < 0 {
			e := errEnv("invalid_input", "segment endSeconds must be greater than startSeconds >= 0")
			return (*oas.ReplaceMediaSegmentsBadRequest)(&e), nil
		}
		segID, _ := uuid.NewV7()
		var title pgtype.Text
		if s.Title.Set && s.Title.Value != "" {
			title = pgtype.Text{String: s.Title.Value, Valid: true}
		}
		src := "manual"
		if s.Source.Set && s.Source.Value != "" {
			src = s.Source.Value
		}
		created, err := qtx.InsertMediaSegment(ctx, gendb.InsertMediaSegmentParams{
			ID:           segID,
			MediaItemID:  mediaID,
			EpisodeID:    epID,
			Kind:         string(s.Kind),
			Title:        title,
			StartSeconds: s.StartSeconds,
			EndSeconds:   s.EndSeconds,
			Source:       src,
		})
		if err != nil {
			e := errEnv("internal_error", err.Error())
			return (*oas.ReplaceMediaSegmentsInternalServerError)(&e), nil
		}
		items = append(items, toOASMediaSegment(created))
	}

	if err := tx.Commit(ctx); err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.ReplaceMediaSegmentsInternalServerError)(&e), nil
	}
	return &oas.SegmentListResponse{Items: items}, nil
}

func toOASMediaSlice(rows []gendb.MediaItem) []oas.MediaItem {
	items := make([]oas.MediaItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, toOASMediaItem(r))
	}
	return items
}
