package api

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	gendb "github.com/divyam234/aether/gen/db"
	"github.com/divyam234/aether/gen/oas"
	"github.com/divyam234/aether/internal/auth"
)

func (h *Handler) ListMedia(ctx context.Context, params oas.ListMediaParams) (oas.ListMediaRes, error) {
	limit := int32(40)
	if params.Limit.Set {
		limit = params.Limit.Value
	}
	offset := int32(0)
	if params.Offset.Set {
		offset = params.Offset.Value
	}
	var kindArg, genreArg pgtype.Text
	if params.Kind.Set {
		kindArg = pgtype.Text{String: string(params.Kind.Value), Valid: true}
	}
	if params.Genre.Set && params.Genre.Value != "" {
		genreArg = pgtype.Text{String: params.Genre.Value, Valid: true}
	}
	var libArg uuid.NullUUID
	if params.LibraryId.Set {
		libArg = uuid.NullUUID{UUID: fromOasUUID(params.LibraryId.Value), Valid: true}
	}
	sortBy := "recent"
	if params.Sort.Set && params.Sort.Value != "" {
		sortBy = params.Sort.Value
	}

	maxRank := h.maxRatingRankForProfile(ctx)
	rows, err := h.queries.ListMediaItems(ctx, gendb.ListMediaItemsParams{
		Limit:         limit,
		Offset:        offset,
		Kind:          kindArg,
		Genre:         genreArg,
		LibraryID:     libArg,
		SortBy:        sortBy,
		MaxRatingRank: maxRank,
	})
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.ListMediaInternalServerError)(&e), nil
	}
	total, err := h.queries.CountMediaItems(ctx, gendb.CountMediaItemsParams{
		Kind:          kindArg,
		Genre:         genreArg,
		LibraryID:     libArg,
		MaxRatingRank: maxRank,
	})
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.ListMediaInternalServerError)(&e), nil
	}

	items := make([]oas.MediaItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, toOASMediaItem(r))
	}
	return &oas.MediaListResponse{
		Items:  items,
		Total:  total,
		Limit:  limit,
		Offset: offset,
	}, nil
}

func (h *Handler) GetMediaDetail(ctx context.Context, params oas.GetMediaDetailParams) (oas.GetMediaDetailRes, error) {
	item, err := h.queries.GetMediaItem(ctx, fromOasUUID(params.MediaId))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			e := errEnv("not_found", "media item not found")
			return (*oas.GetMediaDetailNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.GetMediaDetailInternalServerError)(&e), nil
	}
	if item.ContentRatingRank > h.maxRatingRankForProfile(ctx) {
		e := errEnv("forbidden", "media exceeds profile parental control limit")
		return (*oas.GetMediaDetailForbidden)(&e), nil
	}

	files, err := h.queries.ListMediaFilesByMediaItem(ctx, uuid.NullUUID{UUID: item.ID, Valid: true})
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.GetMediaDetailInternalServerError)(&e), nil
	}
	oasFiles := make([]oas.MediaFile, 0, len(files))
	filesByEp := make(map[uuid.UUID][]oas.MediaFile)
	for _, f := range files {
		mf := toOASMediaFile(f)
		oasFiles = append(oasFiles, mf)
		if f.EpisodeID.Valid {
			filesByEp[f.EpisodeID.UUID] = append(filesByEp[f.EpisodeID.UUID], mf)
		}
	}

	oasSeasons := []oas.Season{}
	if item.Kind == "series" {
		seasons, _ := h.queries.ListSeasonsByMediaItem(ctx, item.ID)
		episodes, _ := h.queries.ListEpisodesByMediaItem(ctx, item.ID)
		epsBySeason := make(map[uuid.UUID][]oas.Episode)
		for _, ep := range episodes {
			epFiles := filesByEp[ep.ID]
			if epFiles == nil {
				epFiles = []oas.MediaFile{}
			}
			oep := oas.Episode{
				ID:            toOasUUID(ep.ID),
				SeasonId:      toOasUUID(ep.SeasonID),
				MediaItemId:   toOasUUID(ep.MediaItemID),
				SeasonNumber:  ep.SeasonNumber,
				EpisodeNumber: ep.EpisodeNumber,
				Title:         ep.Title,
				Files:         epFiles,
			}
			if ep.AbsoluteNumber.Valid {
				oep.AbsoluteNumber = oas.NewOptInt32(ep.AbsoluteNumber.Int32)
			}
			if ep.Overview.Valid {
				oep.Overview = oas.NewOptString(ep.Overview.String)
			}
			if ep.RuntimeSeconds.Valid {
				oep.RuntimeSeconds = oas.NewOptInt32(ep.RuntimeSeconds.Int32)
			}
			if ep.StillKey.Valid {
				oep.StillUrl = assetURL(ep.StillKey.String)
			}
			epsBySeason[ep.SeasonID] = append(epsBySeason[ep.SeasonID], oep)
		}
		for _, s := range seasons {
			eps := epsBySeason[s.ID]
			if eps == nil {
				eps = []oas.Episode{}
			}
			os := oas.Season{
				ID:           toOasUUID(s.ID),
				MediaItemId:  toOasUUID(s.MediaItemID),
				SeasonNumber: s.SeasonNumber,
				Title:        s.Title,
				Episodes:     eps,
			}
			if s.Overview.Valid {
				os.Overview = oas.NewOptString(s.Overview.String)
			}
			if s.PosterKey.Valid {
				os.PosterUrl = assetURL(s.PosterKey.String)
			}
			oasSeasons = append(oasSeasons, os)
		}
	}

	creditRows, _ := h.queries.ListCreditsByMediaItem(ctx, item.ID)
	oasCredits := make([]oas.MediaCredit, 0, len(creditRows))
	for _, c := range creditRows {
		p := oas.Person{
			ID:   toOasUUID(c.ID),
			Name: c.Name,
		}
		if c.Bio.Valid {
			p.Bio = oas.NewOptString(c.Bio.String)
		}
		if c.ProfileKey.Valid {
			p.ProfileUrl = assetURL(c.ProfileKey.String)
		}
		mc := oas.MediaCredit{
			Person: p,
			Role:   c.Role,
			Order:  c.CreditOrder,
		}
		if c.CharacterName.Valid {
			mc.CharacterName = oas.NewOptString(c.CharacterName.String)
		}
		oasCredits = append(oasCredits, mc)
	}

	segRows, _ := h.queries.ListMediaSegments(ctx, gendb.ListMediaSegmentsParams{
		MediaItemID: item.ID,
	})
	oasSegments := make([]oas.MediaSegment, 0, len(segRows))
	for _, s := range segRows {
		oasSegments = append(oasSegments, toOASMediaSegment(s))
	}

	detail := &oas.MediaDetail{
		Item:     toOASMediaItem(item),
		Files:    oasFiles,
		Seasons:  oasSeasons,
		Credits:  oasCredits,
		Segments: oasSegments,
	}
	if pid, err := h.requireProfileID(ctx); err == nil {
		if prog, err := h.queries.GetLatestPlaybackProgress(ctx, gendb.GetLatestPlaybackProgressParams{
			ProfileID:   pid,
			MediaItemID: item.ID,
		}); err == nil {
			detail.Progress = oas.NewOptPlaybackProgress(toOASProgress(prog))
		}
	}
	return detail, nil
}

func (h *Handler) SearchMedia(ctx context.Context, params oas.SearchMediaParams) (oas.SearchMediaRes, error) {
	q := strings.TrimSpace(params.Q)
	if q == "" {
		e := errEnv("invalid_input", "search query q is required")
		return (*oas.SearchMediaBadRequest)(&e), nil
	}
	limit := int32(25)
	if params.Limit.Set {
		limit = params.Limit.Value
	}
	var kindArg pgtype.Text
	if params.Kind.Set {
		kindArg = pgtype.Text{String: string(params.Kind.Value), Valid: true}
	}
	rows, err := h.queries.SearchMediaItems(ctx, gendb.SearchMediaItemsParams{
		Limit:         limit,
		Kind:          kindArg,
		Query:         q,
		MaxRatingRank: h.maxRatingRankForProfile(ctx),
	})
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.SearchMediaInternalServerError)(&e), nil
	}
	items := make([]oas.MediaItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, toOASMediaItem(r))
	}
	return &oas.SearchResponse{
		Query: q,
		Items: items,
		Total: int64(len(items)),
	}, nil
}

func (h *Handler) DeleteMediaItem(ctx context.Context, params oas.DeleteMediaItemParams) (oas.DeleteMediaItemRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.DeleteMediaItemUnauthorized)(&e), nil
	}
	if claims.Role != "admin" {
		e := errEnv("forbidden", "admin role required to delete media items")
		return (*oas.DeleteMediaItemForbidden)(&e), nil
	}
	n, err := h.queries.DeleteMediaItem(ctx, fromOasUUID(params.MediaId))
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.DeleteMediaItemInternalServerError)(&e), nil
	}
	if n == 0 {
		e := errEnv("not_found", "media item not found")
		return (*oas.DeleteMediaItemNotFound)(&e), nil
	}
	return &oas.DeleteMediaItemNoContent{}, nil
}
