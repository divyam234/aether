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
	"github.com/divyam234/aether/internal/catalogsync"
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
	item, isVirtual, err := h.getMediaItemOrCatalog(ctx, params.MediaId)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			e := errEnv("not_found", "media item not found")
			return (*oas.GetMediaDetailNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.GetMediaDetailInternalServerError)(&e), nil
	}
	if !isVirtual && item.ContentRatingRank > h.maxRatingRankForProfile(ctx) {
		e := errEnv("forbidden", "media exceeds profile parental control limit")
		return (*oas.GetMediaDetailForbidden)(&e), nil
	}

	oasFiles := []oas.MediaFile{}
	filesByEp := make(map[uuid.UUID][]oas.MediaFile)
	if !isVirtual {
		files, err := h.queries.ListMediaFilesByMediaItem(ctx, uuid.NullUUID{UUID: item.ID, Valid: true})
		if err != nil {
			e := errEnv("internal_error", err.Error())
			return (*oas.GetMediaDetailInternalServerError)(&e), nil
		}
		for _, f := range files {
			mf := toOASMediaFile(f)
			oasFiles = append(oasFiles, mf)
			if f.EpisodeID.Valid {
				filesByEp[f.EpisodeID.UUID] = append(filesByEp[f.EpisodeID.UUID], mf)
			}
		}
	}

	var (
		latestProgress oas.OptPlaybackProgress
		epProgress     = make(map[uuid.UUID]oas.PlaybackProgress)
	)
	if pid, err := h.requireProfileID(ctx); err == nil {
		if isVirtual {
			_, tmdbID, _ := parseCatalogRef(params.MediaId)
			latestProgress, epProgress = h.listCatalogProgressForItem(ctx, pid, params.MediaId, item.ID, tmdbID)
		} else if progs, err := h.queries.ListPlaybackProgressByMediaItem(ctx, gendb.ListPlaybackProgressByMediaItemParams{
			ProfileID:   pid,
			MediaItemID: item.ID,
		}); err == nil && len(progs) > 0 {
			latestProgress = oas.NewOptPlaybackProgress(toOASProgress(progs[0]))
			for _, prog := range progs {
				if prog.EpisodeID.Valid {
					epProgress[prog.EpisodeID.UUID] = toOASProgress(prog)
				}
			}
		}
	}

	var catalogMeta *catalogsync.CatalogItem
	if h.catalogSync != nil {
		var ext map[string]string
		if err := json.Unmarshal(item.ExternalIds, &ext); err == nil {
			if tmdbID := strings.TrimSpace(ext["tmdb"]); tmdbID != "" {
				if ci, cErr := h.catalogSync.LookupByTMDBID(ctx, item.Kind, tmdbID); cErr == nil && ci != nil {
					catalogMeta = ci
				}
			}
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
			if p, ok := epProgress[ep.ID]; ok {
				oep.Progress = oas.NewOptPlaybackProgress(p)
			}
			if catalogMeta != nil {
				for _, metaEp := range []*catalogsync.Episode{catalogMeta.LastEpisodeToAir, catalogMeta.NextEpisodeToAir} {
					if metaEp == nil || int32(metaEp.SeasonNumber) != ep.SeasonNumber || int32(metaEp.EpisodeNumber) != ep.EpisodeNumber {
						continue
					}
					if name := strings.TrimSpace(metaEp.Name); name != "" && (oep.Title == "" || oep.Title == fmt.Sprintf("Episode %d", ep.EpisodeNumber)) {
						oep.Title = name
					}
					if !oep.Overview.Set && strings.TrimSpace(metaEp.Overview) != "" {
						oep.Overview = oas.NewOptString(metaEp.Overview)
					}
					if !oep.RuntimeSeconds.Set && metaEp.Runtime > 0 {
						oep.RuntimeSeconds = oas.NewOptInt32(int32(metaEp.Runtime * 60))
					}
					if !oep.StillUrl.Set && strings.TrimSpace(metaEp.StillPath) != "" {
						oep.StillUrl = assetURL(catalogsync.ImageURL("w500", metaEp.StillPath))
					}
				}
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

		if len(oasSeasons) == 0 && catalogMeta != nil && len(catalogMeta.Seasons) > 0 {
			extMap := catalogMeta.ExternalIDsMap()
			tmdbID := extMap["tmdb"]
			cinemetaEps := fetchCinemetaEpisodes(ctx, extMap["imdb"])
			for _, s := range catalogMeta.Seasons {
				if s.SeasonNumber <= 0 || s.EpisodeCount <= 0 {
					continue
				}
				seasonID := uuid.NewSHA1(uuid.NameSpaceURL, []byte(fmt.Sprintf("%s:s%d", catalogMeta.ID, s.SeasonNumber)))
				eps := make([]oas.Episode, 0, s.EpisodeCount)
				for epNum := 1; epNum <= s.EpisodeCount; epNum++ {
					epID, ok := encodeCatalogEpisodeUUID(tmdbID, s.SeasonNumber, epNum)
					if !ok {
						epID = uuid.NewSHA1(uuid.NameSpaceURL, []byte(fmt.Sprintf("%s:s%de%d", catalogMeta.ID, s.SeasonNumber, epNum)))
					}
					oep := oas.Episode{
						ID:            toOasUUID(epID),
						SeasonId:      toOasUUID(seasonID),
						MediaItemId:   toOasUUID(item.ID),
						SeasonNumber:  int32(s.SeasonNumber),
						EpisodeNumber: int32(epNum),
						Title:         fmt.Sprintf("Episode %d", epNum),
						Files:         []oas.MediaFile{},
					}
					if p, ok := epProgress[epID]; ok {
						oep.Progress = oas.NewOptPlaybackProgress(p)
					}
					if ce, ok := cinemetaEps[fmt.Sprintf("%d:%d", s.SeasonNumber, epNum)]; ok {
						if t := strings.TrimSpace(ce.Title); t != "" {
							oep.Title = t
						} else if n := strings.TrimSpace(ce.Name); n != "" {
							oep.Title = n
						}
						if ov := strings.TrimSpace(ce.Overview); ov != "" {
							oep.Overview = oas.NewOptString(ov)
						}
						if th := strings.TrimSpace(ce.Thumbnail); th != "" {
							oep.StillUrl = assetURL(th)
						}
						if rel := strings.TrimSpace(ce.Released); len(rel) >= 10 {
							oep.AirDate = oas.NewOptString(rel[:10])
						}
					}
					for _, metaEp := range []*catalogsync.Episode{catalogMeta.LastEpisodeToAir, catalogMeta.NextEpisodeToAir} {
						if metaEp == nil || metaEp.SeasonNumber != s.SeasonNumber || metaEp.EpisodeNumber != epNum {
							continue
						}
						if name := strings.TrimSpace(metaEp.Name); name != "" {
							oep.Title = name
						}
						if strings.TrimSpace(metaEp.Overview) != "" {
							oep.Overview = oas.NewOptString(metaEp.Overview)
						}
						if metaEp.Runtime > 0 {
							oep.RuntimeSeconds = oas.NewOptInt32(int32(metaEp.Runtime * 60))
						}
						if ad := strings.TrimSpace(metaEp.AirDate); ad != "" {
							oep.AirDate = oas.NewOptString(ad)
						}
						if strings.TrimSpace(metaEp.StillPath) != "" {
							oep.StillUrl = assetURL(catalogsync.ImageURL("w500", metaEp.StillPath))
						}
					}
					eps = append(eps, oep)
				}
				title := strings.TrimSpace(s.Name)
				if title == "" {
					title = fmt.Sprintf("Season %d", s.SeasonNumber)
				}
				os := oas.Season{
					ID:           toOasUUID(seasonID),
					MediaItemId:  toOasUUID(item.ID),
					SeasonNumber: int32(s.SeasonNumber),
					Title:        title,
					Episodes:     eps,
				}
				if strings.TrimSpace(s.Overview) != "" {
					os.Overview = oas.NewOptString(s.Overview)
				}
				if strings.TrimSpace(s.PosterPath) != "" {
					os.PosterUrl = assetURL(catalogsync.ImageURL("w500", s.PosterPath))
				}
				oasSeasons = append(oasSeasons, os)
			}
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

	if len(oasCredits) == 0 && catalogMeta != nil && catalogMeta.Credits != nil {
		for idx, c := range catalogMeta.Credits.Cast {
			if idx >= 20 {
				break
			}
			p := oas.Person{
				ID:   toOasUUID(uuid.NewSHA1(uuid.NameSpaceURL, []byte("person:"+c.Name))),
				Name: c.Name,
			}
			if c.ProfilePath != "" {
				p.ProfileUrl = assetURL(catalogsync.ImageURL("w185", c.ProfilePath))
			}
			mc := oas.MediaCredit{
				Person: p,
				Role:   "actor",
				Order:  int32(idx),
			}
			if c.Character != "" {
				mc.CharacterName = oas.NewOptString(c.Character)
			}
			oasCredits = append(oasCredits, mc)
		}
		for idx, c := range catalogMeta.Credits.Crew {
			if c.Job != "Director" && c.Job != "Writer" && c.Job != "Creator" {
				continue
			}
			p := oas.Person{
				ID:   toOasUUID(uuid.NewSHA1(uuid.NameSpaceURL, []byte("person:"+c.Name))),
				Name: c.Name,
			}
			if c.ProfilePath != "" {
				p.ProfileUrl = assetURL(catalogsync.ImageURL("w185", c.ProfilePath))
			}
			oasCredits = append(oasCredits, oas.MediaCredit{
				Person: p,
				Role:   strings.ToLower(c.Job),
				Order:  int32(100 + idx),
			})
		}
	}

	segRows, _ := h.queries.ListMediaSegments(ctx, gendb.ListMediaSegmentsParams{
		MediaItemID: item.ID,
	})
	oasSegments := make([]oas.MediaSegment, 0, len(segRows))
	for _, s := range segRows {
		oasSegments = append(oasSegments, toOASMediaSegment(s))
	}

	oasItem := toOASMediaItem(item)
	detail := &oas.MediaDetail{
		Item:     oasItem,
		Files:    oasFiles,
		Seasons:  oasSeasons,
		Credits:  oasCredits,
		Segments: oasSegments,
		Progress: latestProgress,
		Networks: []string{},
		Creators: []string{},
		Videos:   []oas.MediaVideo{},
	}
	if catalogMeta != nil {
		if logo := catalogMeta.LogoURL(); logo != "" {
			detail.LogoUrl = oas.NewOptString(logo)
		}
		if st := strings.TrimSpace(catalogMeta.Status); st != "" {
			detail.Status = oas.NewOptString(st)
		}
		if lang := strings.TrimSpace(catalogMeta.OriginalLanguage); lang != "" {
			detail.OriginalLanguage = oas.NewOptString(lang)
		}
		if catalogMeta.VoteCount > 0 {
			detail.VoteCount = oas.NewOptInt32(catalogMeta.VoteCount)
		}
		detail.Networks = catalogMeta.NetworkNames()
		detail.Creators = catalogMeta.CreatorNames()
		if len(detail.Item.Studios) == 0 {
			if st := catalogMeta.StudioNames(); len(st) > 0 {
				detail.Item.Studios = st
			}
		}
		bestVideos := catalogMeta.BestVideos(6)
		if len(bestVideos) > 0 {
			outVideos := make([]oas.MediaVideo, 0, len(bestVideos))
			for _, v := range bestVideos {
				outVideos = append(outVideos, oas.MediaVideo{
					Name:     v.Name,
					Key:      v.Key,
					Site:     v.Site,
					Type:     v.Type,
					Official: v.Official,
				})
			}
			detail.Videos = outVideos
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
	mediaUUID, err := uuid.Parse(params.MediaId)
	if err != nil {
		e := errEnv("not_found", "media item not found")
		return (*oas.DeleteMediaItemNotFound)(&e), nil
	}
	n, err := h.queries.DeleteMediaItem(ctx, mediaUUID)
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
