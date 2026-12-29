package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	gendb "github.com/divyam234/aether/gen/db"
	"github.com/divyam234/aether/gen/oas"
	"github.com/divyam234/aether/internal/media"
)

func (h *Handler) GetPlaybackInfo(ctx context.Context, req *oas.PlaybackDecisionRequest, params oas.GetPlaybackInfoParams) (oas.GetPlaybackInfoRes, error) {
	item, _, err := h.getMediaItemOrCatalog(ctx, params.MediaId)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			e := errEnv("not_found", "media item not found")
			return (*oas.GetPlaybackInfoNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.GetPlaybackInfoInternalServerError)(&e), nil
	}
	mediaID := item.ID

	var files []gendb.MediaFile
	var epID uuid.NullUUID
	if req.EpisodeId.Set {
		epID = uuid.NullUUID{UUID: fromOasUUID(req.EpisodeId.Value), Valid: true}
		files, err = h.queries.ListMediaFilesByEpisode(ctx, epID)
	} else {
		files, err = h.queries.ListMediaFilesByMediaItem(ctx, uuid.NullUUID{UUID: mediaID, Valid: true})
	}
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.GetPlaybackInfoInternalServerError)(&e), nil
	}

	segRows, _ := h.queries.ListMediaSegments(ctx, gendb.ListMediaSegmentsParams{
		MediaItemID: mediaID,
		EpisodeID:   epID,
	})
	segments := make([]oas.MediaSegment, 0, len(segRows))
	for _, s := range segRows {
		segments = append(segments, toOASMediaSegment(s))
	}

	videoCaps := normalizeSet(req.SupportedVideoCodecs)
	audioCaps := normalizeSet(req.SupportedAudioCodecs)
	containerCaps := normalizeSet(req.SupportedContainers)

	options := make([]oas.PlaybackOption, 0, len(files))
	for _, f := range files {
		if f.MissingSince.Valid {
			continue
		}
		var vSpec media.VideoSpec
		_ = json.Unmarshal(f.VideoSpec, &vSpec)
		var aSpecs []media.AudioTrackSpec
		_ = json.Unmarshal(f.AudioTracks, &aSpecs)

		audioCodec := ""
		if len(aSpecs) > 0 {
			audioCodec = aSpecs[0].Codec
		}

		decision, reason := evaluatePlaybackDecision(f.Container, vSpec.Codec, audioCodec, f.Bitrate, videoCaps, audioCaps, containerCaps, req.MaxBitrate)
		oasFile := toOASMediaFile(f)

		opt := oas.PlaybackOption{
			MediaFileId:    toOasUUID(f.ID),
			Decision:       decision,
			Reason:         reason,
			StreamUrl:      fmt.Sprintf("/stream/direct/%s", f.ID.String()),
			HlsUrl:         fmt.Sprintf("/stream/hls/%s/master.m3u8", f.ID.String()),
			Container:      f.Container,
			VideoCodec:     vSpec.Codec,
			Bitrate:        f.Bitrate,
			AudioTracks:    oasFile.AudioTracks,
			SubtitleTracks: oasFile.SubtitleTracks,
		}
		if audioCodec != "" {
			opt.AudioCodec = oas.NewOptString(audioCodec)
		}
		if f.Resolution.Valid {
			opt.Resolution = oas.NewOptString(f.Resolution.String)
		}
		if f.HdrFormat.Valid {
			opt.HdrFormat = oas.NewOptString(f.HdrFormat.String)
		}
		if f.VttKey.Valid {
			opt.VttUrl = assetURL(f.VttKey.String)
		}
		if f.SpriteKey.Valid {
			opt.SpriteUrl = assetURL(f.SpriteKey.String)
		}
		options = append(options, opt)
	}

	// Rank options: Direct Play > Remux > HLS, then higher bitrate.
	slices.SortFunc(options, func(a, b oas.PlaybackOption) int {
		ra, rb := decisionRank(a.Decision), decisionRank(b.Decision)
		if ra != rb {
			return ra - rb
		}
		if a.Bitrate > b.Bitrate {
			return -1
		}
		if a.Bitrate < b.Bitrate {
			return 1
		}
		return 0
	})

	resp := &oas.PlaybackDecisionResponse{
		MediaItemId: toOasUUID(mediaID),
		Options:     options,
		Segments:    segments,
	}
	if req.EpisodeId.Set {
		resp.EpisodeId = req.EpisodeId
	}
	if len(options) > 0 {
		resp.Recommended = oas.NewOptPlaybackOption(options[0])
	}
	return resp, nil
}

func (h *Handler) GetNextUp(ctx context.Context, params oas.GetNextUpParams) (oas.GetNextUpRes, error) {
	pid, err := h.requireProfileID(ctx)
	if err != nil {
		e := errEnv("unauthorized", err.Error())
		return (*oas.GetNextUpUnauthorized)(&e), nil
	}
	limit := 20
	if params.Limit.Set && params.Limit.Value > 0 {
		limit = int(params.Limit.Value)
	}
	items, err := h.computeNextUp(ctx, pid, h.maxRatingRankForProfile(ctx), limit)
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.GetNextUpInternalServerError)(&e), nil
	}
	return &oas.NextUpResponse{Items: items}, nil
}

func (h *Handler) computeNextUp(ctx context.Context, profileID uuid.UUID, maxRatingRank int16, limit int) ([]oas.NextUpItem, error) {
	completedSeries, err := h.queries.ListCompletedSeriesProgress(ctx, gendb.ListCompletedSeriesProgressParams{
		ProfileID:     profileID,
		MaxRatingRank: maxRatingRank,
	})
	if err != nil {
		return nil, err
	}

	items := make([]oas.NextUpItem, 0, len(completedSeries))
	for _, row := range completedSeries {
		if len(items) >= limit {
			break
		}
		nextEp, err := h.queries.GetNextEpisodeAfter(ctx, gendb.GetNextEpisodeAfterParams{
			MediaItemID:   row.MediaItemID,
			SeasonNumber:  row.SeasonNumber,
			EpisodeNumber: row.EpisodeNumber,
			ProfileID:     profileID,
		})
		if err != nil {
			continue
		}
		mediaItem, err := h.queries.GetMediaItem(ctx, row.MediaItemID)
		if err != nil {
			continue
		}
		epFilesRaw, _ := h.queries.ListMediaFilesByEpisode(ctx, uuid.NullUUID{UUID: nextEp.ID, Valid: true})
		epFiles := make([]oas.MediaFile, 0, len(epFilesRaw))
		for _, f := range epFilesRaw {
			epFiles = append(epFiles, toOASMediaFile(f))
		}
		items = append(items, oas.NextUpItem{
			Media:         toOASMediaItem(mediaItem),
			Episode:       toOASEpisode(nextEp, epFiles),
			LastWatchedAt: row.LastWatchedAt.Time,
		})
	}
	return items, nil
}

func (h *Handler) MarkPlayed(ctx context.Context, req *oas.MarkPlayedRequest) (oas.MarkPlayedRes, error) {
	pid, err := h.requireProfileID(ctx)
	if err != nil {
		e := errEnv("unauthorized", err.Error())
		return (*oas.MarkPlayedUnauthorized)(&e), nil
	}
	if _, _, ok := parseCatalogRef(req.MediaItemId); ok {
		seasonNum, epNum := 0, 0
		if req.EpisodeId.Set {
			if _, s, e, okEp := decodeCatalogEpisodeUUID(fromOasUUID(req.EpisodeId.Value)); okEp {
				seasonNum, epNum = s, e
			}
		}
		if err := h.upsertCatalogProgress(ctx, pid, req.MediaItemId, seasonNum, epNum, 0, 0, req.Played); err != nil {
			e := errEnv("internal_error", err.Error())
			return (*oas.MarkPlayedInternalServerError)(&e), nil
		}
		return &oas.MarkPlayedNoContent{}, nil
	}
	mediaID, err := uuid.Parse(req.MediaItemId)
	if err != nil {
		e := errEnv("not_found", "media item not found")
		return (*oas.MarkPlayedNotFound)(&e), nil
	}
	item, err := h.queries.GetMediaItem(ctx, mediaID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			e := errEnv("not_found", "media item not found")
			return (*oas.MarkPlayedNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.MarkPlayedInternalServerError)(&e), nil
	}

	if req.EpisodeId.Set {
		id, _ := uuid.NewV7()
		_, err = h.queries.MarkEpisodePlayed(ctx, gendb.MarkEpisodePlayedParams{
			ID:          id,
			ProfileID:   pid,
			MediaItemID: mediaID,
			EpisodeID:   uuid.NullUUID{UUID: fromOasUUID(req.EpisodeId.Value), Valid: true},
			Completed:   req.Played,
		})
		if err != nil {
			e := errEnv("internal_error", err.Error())
			return (*oas.MarkPlayedInternalServerError)(&e), nil
		}
		return &oas.MarkPlayedNoContent{}, nil
	}

	if item.Kind == "series" {
		episodes, err := h.queries.ListEpisodesByMediaItem(ctx, mediaID)
		if err != nil {
			e := errEnv("internal_error", err.Error())
			return (*oas.MarkPlayedInternalServerError)(&e), nil
		}
		for _, ep := range episodes {
			if req.SeasonNumber.Set && ep.SeasonNumber != req.SeasonNumber.Value {
				continue
			}
			id, _ := uuid.NewV7()
			if _, err := h.queries.MarkEpisodePlayed(ctx, gendb.MarkEpisodePlayedParams{
				ID:          id,
				ProfileID:   pid,
				MediaItemID: mediaID,
				EpisodeID:   uuid.NullUUID{UUID: ep.ID, Valid: true},
				Completed:   req.Played,
			}); err != nil {
				e := errEnv("internal_error", err.Error())
				return (*oas.MarkPlayedInternalServerError)(&e), nil
			}
		}
		return &oas.MarkPlayedNoContent{}, nil
	}

	id, _ := uuid.NewV7()
	if _, err := h.queries.MarkMoviePlayed(ctx, gendb.MarkMoviePlayedParams{
		ID:          id,
		ProfileID:   pid,
		MediaItemID: mediaID,
		Completed:   req.Played,
	}); err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.MarkPlayedInternalServerError)(&e), nil
	}
	return &oas.MarkPlayedNoContent{}, nil
}

func normalizeSet(vals []string) map[string]struct{} {
	m := make(map[string]struct{}, len(vals))
	for _, v := range vals {
		v = strings.ToLower(strings.TrimSpace(v))
		if v != "" {
			m[v] = struct{}{}
		}
	}
	return m
}

func matchesCodec(codec string, supported map[string]struct{}) bool {
	if len(supported) == 0 || codec == "" {
		return true
	}
	c := strings.ToLower(strings.TrimSpace(codec))
	if _, ok := supported[c]; ok {
		return true
	}
	aliases := map[string][]string{
		"h264": {"avc", "avc1", "x264"},
		"hevc": {"h265", "hvc1", "hev1", "x265"},
		"aac":  {"mp4a"},
	}
	for canonical, list := range aliases {
		if c == canonical || slices.Contains(list, c) {
			if _, ok := supported[canonical]; ok {
				return true
			}
			for _, a := range list {
				if _, ok := supported[a]; ok {
					return true
				}
			}
		}
	}
	return false
}

func evaluatePlaybackDecision(container, videoCodec, audioCodec string, bitrate int64, videoCaps, audioCaps, containerCaps map[string]struct{}, maxBitrate oas.OptInt64) (oas.PlaybackMode, string) {
	if maxBitrate.Set && maxBitrate.Value > 0 && bitrate > maxBitrate.Value {
		return oas.PlaybackModeHls, fmt.Sprintf("File bitrate (%d bps) exceeds client maxBitrate (%d bps); adaptive HLS recommended", bitrate, maxBitrate.Value)
	}
	vOK := matchesCodec(videoCodec, videoCaps)
	aOK := matchesCodec(audioCodec, audioCaps)
	cOK := len(containerCaps) == 0 || matchesCodec(container, containerCaps)

	if vOK && aOK && cOK {
		return oas.PlaybackModeDirectPlay, fmt.Sprintf("Direct Play: container (%s), video (%s), and audio (%s) natively supported", container, videoCodec, audioCodec)
	}
	if vOK {
		return oas.PlaybackModeDirectPlay, fmt.Sprintf("Direct Play: video codec (%s) supported; container (%s) / audio (%s) handled client-side in browser", videoCodec, container, audioCodec)
	}
	return oas.PlaybackModeHls, fmt.Sprintf("HLS fallback: video codec (%s) not listed in client capabilities", videoCodec)
}

func decisionRank(m oas.PlaybackMode) int {
	if m == oas.PlaybackModeDirectPlay {
		return 0
	}
	return 1
}
