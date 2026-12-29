package api

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	gendb "github.com/divyam234/aether/gen/db"
	"github.com/divyam234/aether/gen/oas"
)

func (h *Handler) ResolveMediaStreams(ctx context.Context, params oas.ResolveMediaStreamsParams) (oas.ResolveMediaStreamsRes, error) {
	item, isVirtual, err := h.getMediaItemOrCatalog(ctx, params.MediaId)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			e := errEnv("not_found", "media item not found")
			return (*oas.ResolveMediaStreamsNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.ResolveMediaStreamsInternalServerError)(&e), nil
	}
	if !isVirtual && item.ContentRatingRank > h.maxRatingRankForProfile(ctx) {
		e := errEnv("forbidden", "media exceeds profile parental control limit")
		return (*oas.ResolveMediaStreamsForbidden)(&e), nil
	}

	var ep *gendb.Episode
	if params.EpisodeId.Set {
		epID := fromOasUUID(params.EpisodeId.Value)
		if _, sNum, eNum, ok := decodeCatalogEpisodeUUID(epID); ok {
			ep = &gendb.Episode{
				ID:            epID,
				MediaItemID:   item.ID,
				SeasonNumber:  int32(sNum),
				EpisodeNumber: int32(eNum),
			}
		} else {
			row, err := h.queries.GetEpisode(ctx, epID)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					e := errEnv("not_found", "episode not found")
					return (*oas.ResolveMediaStreamsNotFound)(&e), nil
				}
				e := errEnv("internal_error", err.Error())
				return (*oas.ResolveMediaStreamsInternalServerError)(&e), nil
			}
			ep = &row
		}
	}

	resolved, err := h.resolver.Resolve(ctx, item, ep)
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.ResolveMediaStreamsInternalServerError)(&e), nil
	}

	streams := make([]oas.StreamSource, 0, len(resolved))
	for _, s := range resolved {
		os := oas.StreamSource{
			ID:           s.ID,
			Origin:       oas.StreamOrigin(s.Origin),
			ProviderName: s.ProviderName,
			Title:        s.Title,
			URL:          s.URL,
			PlaybackMode: oas.PlaybackMode(s.PlaybackMode),
			Score:        s.Score,
		}
		if s.Cached != nil {
			os.Cached = oas.NewOptBool(*s.Cached)
		}
		if s.InfoHash != "" {
			os.InfoHash = oas.NewOptString(s.InfoHash)
		}
		if s.Container != "" {
			os.Container = oas.NewOptString(s.Container)
		}
		if s.Resolution != "" {
			os.Resolution = oas.NewOptString(s.Resolution)
		}
		if s.HDRFormat != "" {
			os.HdrFormat = oas.NewOptString(s.HDRFormat)
		}
		if s.VideoCodec != "" {
			os.VideoCodec = oas.NewOptString(s.VideoCodec)
		}
		if s.AudioCodec != "" {
			os.AudioCodec = oas.NewOptString(s.AudioCodec)
		}
		if s.Bitrate > 0 {
			os.Bitrate = oas.NewOptInt64(s.Bitrate)
		}
		if s.FileSize > 0 {
			os.FileSize = oas.NewOptInt64(s.FileSize)
		}
		if s.Edition != "" {
			os.Edition = oas.NewOptString(s.Edition)
		}
		streams = append(streams, os)
	}

	resp := &oas.StreamListResponse{
		MediaItemId: toOasUUID(item.ID),
		Streams:     streams,
	}
	if ep != nil {
		resp.EpisodeId = oas.NewOptUUID(toOasUUID(ep.ID))
	}
	return resp, nil
}

func (h *Handler) ListMediaSubtitles(ctx context.Context, params oas.ListMediaSubtitlesParams) (oas.ListMediaSubtitlesRes, error) {
	item, isVirtual, err := h.getMediaItemOrCatalog(ctx, params.MediaId)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			e := errEnv("not_found", "media item not found")
			return (*oas.ListMediaSubtitlesNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.ListMediaSubtitlesInternalServerError)(&e), nil
	}
	if !isVirtual && item.ContentRatingRank > h.maxRatingRankForProfile(ctx) {
		e := errEnv("forbidden", "media exceeds profile parental control limit")
		return (*oas.ListMediaSubtitlesForbidden)(&e), nil
	}

	var ep *gendb.Episode
	var files []gendb.MediaFile
	if params.EpisodeId.Set {
		row, err := h.queries.GetEpisode(ctx, fromOasUUID(params.EpisodeId.Value))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				e := errEnv("not_found", "episode not found")
				return (*oas.ListMediaSubtitlesNotFound)(&e), nil
			}
			e := errEnv("internal_error", err.Error())
			return (*oas.ListMediaSubtitlesInternalServerError)(&e), nil
		}
		ep = &row
		files, _ = h.queries.ListMediaFilesByEpisode(ctx, uuid.NullUUID{UUID: row.ID, Valid: true})
	} else {
		files, _ = h.queries.ListMediaFilesByMediaItem(ctx, uuid.NullUUID{UUID: item.ID, Valid: true})
	}

	tracks := make([]oas.SubtitleTrack, 0, 8)
	for _, f := range files {
		oasFile := toOASMediaFile(f)
		tracks = append(tracks, oasFile.SubtitleTracks...)
	}

	if h.resolver != nil {
		remote := h.resolver.ResolveSubtitles(ctx, item, ep)
		for _, rs := range remote {
			st := oas.SubtitleTrack{
				Index: int32(rs.Index),
				Codec: rs.Codec,
				URL:   oas.NewOptString(rs.URL),
			}
			if rs.Language != "" {
				st.Language = oas.NewOptString(rs.Language)
			}
			if rs.Title != "" {
				st.Title = oas.NewOptString(rs.Title)
			}
			tracks = append(tracks, st)
		}
	}

	return &oas.MediaSubtitleListResponse{Items: tracks}, nil
}

func (h *Handler) UpdatePlaybackProgress(ctx context.Context, req *oas.UpdatePlaybackProgressRequest) (oas.UpdatePlaybackProgressRes, error) {
	pid, err := h.requireProfileID(ctx)
	if err != nil {
		e := errEnv("unauthorized", err.Error())
		return (*oas.UpdatePlaybackProgressUnauthorized)(&e), nil
	}
	if req.PositionSeconds < 0 || req.DurationSeconds < 0 {
		e := errEnv("invalid_input", "positionSeconds and durationSeconds must be >= 0")
		return (*oas.UpdatePlaybackProgressBadRequest)(&e), nil
	}

	completed := req.Completed.Value
	if !req.Completed.Set && req.DurationSeconds > 0 && req.PositionSeconds/req.DurationSeconds >= 0.92 {
		completed = true
	}

	if _, _, ok := parseCatalogRef(req.MediaItemId); ok {
		seasonNum, epNum := 0, 0
		if req.EpisodeId.Set {
			if _, s, e, okEp := decodeCatalogEpisodeUUID(fromOasUUID(req.EpisodeId.Value)); okEp {
				seasonNum, epNum = s, e
			}
		}
		if err := h.upsertCatalogProgress(ctx, pid, req.MediaItemId, seasonNum, epNum, req.PositionSeconds, req.DurationSeconds, completed); err != nil {
			e := errEnv("internal_error", err.Error())
			return (*oas.UpdatePlaybackProgressInternalServerError)(&e), nil
		}
		out := oas.PlaybackProgress{
			ProfileId:       toOasUUID(pid),
			MediaItemId:     toOasUUID(uuid.NewSHA1(uuid.NameSpaceURL, []byte(req.MediaItemId))),
			PositionSeconds: req.PositionSeconds,
			DurationSeconds: req.DurationSeconds,
			Completed:       completed,
		}
		if req.EpisodeId.Set {
			out.EpisodeId = oas.NewOptUUID(req.EpisodeId.Value)
		}
		return &out, nil
	}

	mediaUUID, err := uuid.Parse(req.MediaItemId)
	if err != nil {
		e := errEnv("invalid_input", "invalid mediaItemId")
		return (*oas.UpdatePlaybackProgressInternalServerError)(&e), nil
	}

	progID, err := uuid.NewV7()
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.UpdatePlaybackProgressInternalServerError)(&e), nil
	}

	var row gendb.PlaybackProgress
	if req.EpisodeId.Set {
		row, err = h.queries.UpsertEpisodePlaybackProgress(ctx, gendb.UpsertEpisodePlaybackProgressParams{
			ID:              progID,
			ProfileID:       pid,
			MediaItemID:     mediaUUID,
			EpisodeID:       uuid.NullUUID{UUID: fromOasUUID(req.EpisodeId.Value), Valid: true},
			PositionSeconds: req.PositionSeconds,
			DurationSeconds: req.DurationSeconds,
			Completed:       completed,
		})
	} else {
		row, err = h.queries.UpsertMoviePlaybackProgress(ctx, gendb.UpsertMoviePlaybackProgressParams{
			ID:              progID,
			ProfileID:       pid,
			MediaItemID:     mediaUUID,
			PositionSeconds: req.PositionSeconds,
			DurationSeconds: req.DurationSeconds,
			Completed:       completed,
		})
	}
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.UpdatePlaybackProgressInternalServerError)(&e), nil
	}
	out := toOASProgress(row)
	return &out, nil
}

func (h *Handler) GetContinueWatching(ctx context.Context, params oas.GetContinueWatchingParams) (oas.GetContinueWatchingRes, error) {
	pid, err := h.requireProfileID(ctx)
	if err != nil {
		e := errEnv("unauthorized", err.Error())
		return (*oas.GetContinueWatchingUnauthorized)(&e), nil
	}
	limit := int32(20)
	if params.Limit.Set {
		limit = params.Limit.Value
	}
	rows, err := h.queries.ListContinueWatching(ctx, gendb.ListContinueWatchingParams{
		ProfileID: pid,
		Limit:     limit,
	})
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.GetContinueWatchingInternalServerError)(&e), nil
	}

	items := make([]oas.ContinueWatchingItem, 0, len(rows))
	if catItems, cErr := h.listCatalogContinueWatching(ctx, pid, int(limit)); cErr == nil && len(catItems) > 0 {
		items = append(items, catItems...)
	}
	for _, r := range rows {
		mi, err := h.queries.GetMediaItem(ctx, r.MediaItemID)
		if err != nil {
			continue
		}
		cw := oas.ContinueWatchingItem{
			Media:    toOASMediaItem(mi),
			Progress: toOASProgress(r),
		}
		if r.EpisodeID.Valid {
			if ep, err := h.queries.GetEpisode(ctx, r.EpisodeID.UUID); err == nil {
				oep := oas.Episode{
					ID:            toOasUUID(ep.ID),
					SeasonId:      toOasUUID(ep.SeasonID),
					MediaItemId:   toOasUUID(ep.MediaItemID),
					SeasonNumber:  ep.SeasonNumber,
					EpisodeNumber: ep.EpisodeNumber,
					Title:         ep.Title,
					Files:         []oas.MediaFile{},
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
				cw.Episode = oas.NewOptEpisode(oep)
			}
		}
		items = append(items, cw)
	}
	return &oas.ContinueWatchingResponse{Items: items}, nil
}

func (h *Handler) GetHealth(ctx context.Context) (oas.GetHealthRes, error) {
	dbStatus := "ok"
	if err := h.pool.Ping(ctx); err != nil {
		dbStatus = "degraded"
	}
	return &oas.HealthResponse{
		Status:        "ok",
		Version:       h.version,
		Database:      dbStatus,
		UptimeSeconds: h.hub.UptimeSeconds(),
	}, nil
}

func (h *Handler) GetServerTelemetry(ctx context.Context) (oas.GetServerTelemetryRes, error) {
	snap := h.hub.Collect(ctx)
	streams := make([]oas.ActiveStream, 0, len(snap.ActiveStreams))
	for _, s := range snap.ActiveStreams {
		streams = append(streams, oas.ActiveStream{
			StreamId:     s.StreamID,
			MediaFileId:  toOasUUID(s.MediaFileID),
			Title:        s.Title,
			ClientIp:     s.ClientIP,
			PlaybackMode: s.PlaybackMode,
			BytesServed:  s.BytesServed,
			StartedAt:    s.StartedAt,
		})
	}
	return &oas.ServerTelemetry{
		CpuPercent:       snap.CPUPercent,
		MemoryUsedBytes:  snap.MemoryUsedBytes,
		MemoryTotalBytes: snap.MemoryTotalBytes,
		MemoryPercent:    snap.MemoryPercent,
		Goroutines:       snap.Goroutines,
		ActiveStreams:    streams,
		UptimeSeconds:    snap.UptimeSeconds,
		Timestamp:        snap.Timestamp,
	}, nil
}
