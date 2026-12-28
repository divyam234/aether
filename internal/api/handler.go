package api

import (
	"context"
	"encoding/json"
	"fmt"

	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	gendb "github.com/divyam234/aether/gen/db"
	"github.com/divyam234/aether/gen/oas"
	"github.com/divyam234/aether/internal/auth"
	"github.com/divyam234/aether/internal/catalogsync"
	"github.com/divyam234/aether/internal/debrid"
	"github.com/divyam234/aether/internal/discovery"
	"github.com/divyam234/aether/internal/embeddings"
	"github.com/divyam234/aether/internal/jobs"
	"github.com/divyam234/aether/internal/media"
	"github.com/divyam234/aether/internal/resolver"
	"github.com/divyam234/aether/internal/scanner"
	"github.com/divyam234/aether/internal/telemetry"
	"github.com/divyam234/aether/internal/watchparty"
)

type Handler struct {
	pool       *pgxpool.Pool
	queries    *gendb.Queries
	authSvc    *auth.Service
	jobsMgr    *jobs.Manager
	resolver   *resolver.Resolver
	debridMgr  *debrid.Manager
	discovery   *discovery.Engine
	embeddings  *embeddings.Engine
	catalogSync *catalogsync.Syncer
	watcher     *scanner.Watcher
	hub         *telemetry.Hub
	watchParty  *watchparty.Manager
	version     string
}

type Deps struct {
	Pool        *pgxpool.Pool
	Queries     *gendb.Queries
	Auth        *auth.Service
	Jobs        *jobs.Manager
	Resolver    *resolver.Resolver
	Debrid      *debrid.Manager
	Discovery   *discovery.Engine
	Embeddings  *embeddings.Engine
	CatalogSync *catalogsync.Syncer
	Watcher     *scanner.Watcher
	Hub         *telemetry.Hub
	WatchParty  *watchparty.Manager
	Version     string
}

func NewHandler(d Deps) *Handler {
	ver := d.Version
	if ver == "" {
		ver = "1.0.0"
	}
	wp := d.WatchParty
	if wp == nil {
		wp = watchparty.NewManager(d.Hub)
	}
	return &Handler{
		pool:       d.Pool,
		queries:    d.Queries,
		authSvc:    d.Auth,
		jobsMgr:    d.Jobs,
		resolver:   d.Resolver,
		debridMgr:  d.Debrid,
		discovery:   d.Discovery,
		embeddings:  d.Embeddings,
		catalogSync: d.CatalogSync,
		watcher:     d.Watcher,
		hub:        d.Hub,
		watchParty: wp,
		version:    ver,
	}
}

var (
	_ oas.Handler         = (*Handler)(nil)
	_ oas.SecurityHandler = (*Handler)(nil)
)

func (h *Handler) HandleBearerAuth(ctx context.Context, _ oas.OperationName, t oas.BearerAuth) (context.Context, error) {
	claims, err := h.authSvc.ParseAccessToken(t.Token)
	if err != nil {
		return ctx, err
	}
	return auth.WithClaims(ctx, claims), nil
}

func toOasUUID(id uuid.UUID) oas.UUID {
	return oas.UUID(id)
}

func fromOasUUID(id oas.UUID) uuid.UUID {
	return uuid.UUID(id)
}

func errEnv(code, msg string) oas.ErrorEnvelope {
	return oas.ErrorEnvelope{
		Error: oas.ErrorDetail{
			Code:    code,
			Message: msg,
		},
	}
}

func assetURL(key string) oas.OptString {
	if key == "" {
		return oas.OptString{}
	}
	if strings.HasPrefix(key, "http://") || strings.HasPrefix(key, "https://") {
		return oas.NewOptString(key)
	}
	return oas.NewOptString("/stream/assets/" + key)
}

func toOASUser(u gendb.User) oas.User {
	return oas.User{
		ID:        toOasUUID(u.ID),
		Username:  u.Username,
		Email:     u.Email,
		Role:      oas.UserRole(u.Role),
		CreatedAt: u.CreatedAt.Time,
	}
}

func toOASProfile(p gendb.Profile) oas.Profile {
	out := oas.Profile{
		ID:          toOasUUID(p.ID),
		UserId:      toOasUUID(p.UserID),
		Name:        p.Name,
		AccentColor: p.AccentColor,
		HasPin:      p.PinHash.Valid && p.PinHash.String != "",
		IsKids:      p.IsKids,
		CreatedAt:   p.CreatedAt.Time,
	}
	if p.AvatarUrl.Valid {
		out.AvatarUrl = oas.NewOptString(p.AvatarUrl.String)
	}
	if p.MaxContentRating.Valid && p.MaxContentRating.String != "" {
		out.MaxContentRating = oas.NewOptString(p.MaxContentRating.String)
	}
	if len(p.PreferencesJson) > 0 && string(p.PreferencesJson) != "{}" {
		var prefs oas.ProfilePreferences
		if err := prefs.UnmarshalJSON(p.PreferencesJson); err == nil {
			out.Preferences = oas.NewOptProfilePreferences(prefs)
		}
	}
	return out
}

func toOASAuthResponse(b *auth.AuthBundle) *oas.AuthResponse {
	res := &oas.AuthResponse{
		AccessToken:  b.AccessToken,
		RefreshToken: b.RefreshToken,
		ExpiresIn:    b.ExpiresIn,
		User:         toOASUser(b.User),
	}
	if b.Profile != nil {
		res.ActiveProfile = oas.NewOptProfile(toOASProfile(*b.Profile))
	}
	return res
}

func toOASLibrary(l gendb.Library) oas.Library {
	out := oas.Library{
		ID:        toOasUUID(l.ID),
		Name:      l.Name,
		Kind:      oas.LibraryKind(l.Kind),
		Paths:     l.Paths,
		AutoScan:  l.AutoScan,
		CreatedAt: l.CreatedAt.Time,
	}
	if l.LastScannedAt.Valid {
		out.LastScannedAt = oas.NewOptDateTime(l.LastScannedAt.Time)
	}
	return out
}

func toOASMediaItem(m gendb.MediaItem) oas.MediaItem {
	var extMap map[string]string
	_ = json.Unmarshal(m.ExternalIds, &extMap)
	ext := oas.ExternalIds{}
	if v := extMap["tmdb"]; v != "" {
		ext.Tmdb = oas.NewOptString(v)
	}
	if v := extMap["imdb"]; v != "" {
		ext.Imdb = oas.NewOptString(v)
	}
	if v := extMap["tvdb"]; v != "" {
		ext.Tvdb = oas.NewOptString(v)
	}
	if v := extMap["anilist"]; v != "" {
		ext.Anilist = oas.NewOptString(v)
	}

	genres := m.Genres
	if genres == nil {
		genres = []string{}
	}

	studios := m.Studios
	if studios == nil {
		studios = []string{}
	}

	out := oas.MediaItem{
		ID:             toOasUUID(m.ID),
		Kind:           oas.MediaKind(m.Kind),
		Title:          m.Title,
		Genres:         genres,
		Studios:        studios,
		ExternalIds:    ext,
		AccentColor:    m.AccentColor,
		MetadataLocked: m.MetadataLocked,
		CreatedAt:      m.CreatedAt.Time,
		UpdatedAt:      m.UpdatedAt.Time,
	}
	if m.OriginalTitle.Valid {
		out.OriginalTitle = oas.NewOptString(m.OriginalTitle.String)
	}
	if m.Overview.Valid {
		out.Overview = oas.NewOptString(m.Overview.String)
	}
	if m.Tagline.Valid {
		out.Tagline = oas.NewOptString(m.Tagline.String)
	}
	if m.ContentRating.Valid {
		out.ContentRating = oas.NewOptString(m.ContentRating.String)
	}
	if m.ReleaseYear.Valid {
		out.ReleaseYear = oas.NewOptInt32(m.ReleaseYear.Int32)
	}
	if m.Rating.Valid {
		out.Rating = oas.NewOptFloat64(m.Rating.Float64)
	}
	if m.RuntimeSeconds.Valid {
		out.RuntimeSeconds = oas.NewOptInt32(m.RuntimeSeconds.Int32)
	}
	if m.PosterKey.Valid {
		out.PosterUrl = assetURL(m.PosterKey.String)
	}
	if m.BackdropKey.Valid {
		out.BackdropUrl = assetURL(m.BackdropKey.String)
	}
	return out
}

func toOASMediaFile(f gendb.MediaFile) oas.MediaFile {
	var vSpec media.VideoSpec
	_ = json.Unmarshal(f.VideoSpec, &vSpec)
	var aSpecs []media.AudioTrackSpec
	_ = json.Unmarshal(f.AudioTracks, &aSpecs)
	var sSpecs []media.SubtitleTrackSpec
	_ = json.Unmarshal(f.SubtitleTracks, &sSpecs)

	audioTracks := make([]oas.AudioTrack, 0, len(aSpecs))
	for _, a := range aSpecs {
		at := oas.AudioTrack{
			Index:    int32(a.Index),
			Codec:    a.Codec,
			Channels: int32(a.Channels),
		}
		if a.Language != "" {
			at.Language = oas.NewOptString(a.Language)
		}
		if a.Title != "" {
			at.Title = oas.NewOptString(a.Title)
		}
		audioTracks = append(audioTracks, at)
	}

	subTracks := make([]oas.SubtitleTrack, 0, len(sSpecs))
	for _, s := range sSpecs {
		st := oas.SubtitleTrack{
			Index: int32(s.Index),
			Codec: s.Codec,
		}
		if s.Language != "" {
			st.Language = oas.NewOptString(s.Language)
		}
		if s.Title != "" {
			st.Title = oas.NewOptString(s.Title)
		}
		if s.CacheKey != "" {
			st.URL = oas.NewOptString(fmt.Sprintf("/stream/subtitles/%s/%d.vtt", f.ID.String(), s.Index))
		}
		subTracks = append(subTracks, st)
	}

	vt := oas.VideoTrack{
		Codec:   vSpec.Codec,
		Width:   int32(vSpec.Width),
		Height:  int32(vSpec.Height),
		Fps:     vSpec.FPS,
		Bitrate: vSpec.Bitrate,
	}
	if vSpec.HDRFormat != "" {
		vt.HdrFormat = oas.NewOptString(vSpec.HDRFormat)
	}

	out := oas.MediaFile{
		ID:              toOasUUID(f.ID),
		LibraryId:       toOasUUID(f.LibraryID),
		FilePath:        f.FilePath,
		FileSize:        f.FileSize,
		FileHash:        f.FileHash,
		Container:       f.Container,
		Bitrate:         f.Bitrate,
		DurationSeconds: f.DurationSecs,
		Video:           vt,
		AudioTracks:     audioTracks,
		SubtitleTracks:  subTracks,
		CreatedAt:       f.CreatedAt.Time,
	}
	if f.MediaItemID.Valid {
		out.MediaItemId = oas.NewOptUUID(toOasUUID(f.MediaItemID.UUID))
	}
	if f.EpisodeID.Valid {
		out.EpisodeId = oas.NewOptUUID(toOasUUID(f.EpisodeID.UUID))
	}
	if f.Resolution.Valid {
		out.Resolution = oas.NewOptString(f.Resolution.String)
	}
	if f.HdrFormat.Valid {
		out.HdrFormat = oas.NewOptString(f.HdrFormat.String)
	}
	if f.Edition.Valid {
		out.Edition = oas.NewOptString(f.Edition.String)
	}
	if f.ThumbnailKey.Valid {
		out.ThumbnailUrl = assetURL(f.ThumbnailKey.String)
	}
	if f.SpriteKey.Valid {
		out.SpriteUrl = assetURL(f.SpriteKey.String)
	}
	if f.VttKey.Valid {
		out.VttUrl = assetURL(f.VttKey.String)
	}
	if f.MissingSince.Valid {
		out.MissingSince = oas.NewOptDateTime(f.MissingSince.Time)
	}
	return out
}

func toOASProgress(p gendb.PlaybackProgress) oas.PlaybackProgress {
	out := oas.PlaybackProgress{
		ProfileId:       toOasUUID(p.ProfileID),
		MediaItemId:     toOasUUID(p.MediaItemID),
		PositionSeconds: p.PositionSeconds,
		DurationSeconds: p.DurationSeconds,
		Completed:       p.Completed,
		UpdatedAt:       p.UpdatedAt.Time,
	}
	if p.EpisodeID.Valid {
		out.EpisodeId = oas.NewOptUUID(toOasUUID(p.EpisodeID.UUID))
	}
	return out
}

func (h *Handler) requireProfileID(ctx context.Context) (uuid.UUID, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		return uuid.Nil, fmt.Errorf("unauthorized")
	}
	if claims.ProfileID != nil {
		return *claims.ProfileID, nil
	}
	profiles, err := h.queries.ListProfilesByUser(ctx, claims.UserID)
	if err != nil || len(profiles) == 0 {
		return uuid.Nil, fmt.Errorf("no profile found")
	}
	return profiles[0].ID, nil
}

func (h *Handler) maxRatingRankForProfile(ctx context.Context) int16 {
	pid, err := h.requireProfileID(ctx)
	if err != nil {
		return scanner.MaxUnrestrictedRatingRank
	}
	p, err := h.queries.GetProfileByID(ctx, pid)
	if err != nil {
		return scanner.MaxUnrestrictedRatingRank
	}
	if p.MaxContentRating.Valid && p.MaxContentRating.String != "" {
		return scanner.ContentRatingRank(p.MaxContentRating.String)
	}
	if p.IsKids {
		return 10
	}
	return scanner.MaxUnrestrictedRatingRank
}

func toOASMediaSegment(s gendb.MediaSegment) oas.MediaSegment {
	out := oas.MediaSegment{
		ID:           toOasUUID(s.ID),
		MediaItemId:  toOasUUID(s.MediaItemID),
		Kind:         oas.SegmentKind(s.Kind),
		StartSeconds: s.StartSeconds,
		EndSeconds:   s.EndSeconds,
		Source:       s.Source,
	}
	if s.EpisodeID.Valid {
		out.EpisodeId = oas.NewOptUUID(toOasUUID(s.EpisodeID.UUID))
	}
	if s.Title.Valid {
		out.Title = oas.NewOptString(s.Title.String)
	}
	return out
}

func toOASEpisode(ep gendb.Episode, files []oas.MediaFile) oas.Episode {
	if files == nil {
		files = []oas.MediaFile{}
	}
	oep := oas.Episode{
		ID:            toOasUUID(ep.ID),
		SeasonId:      toOasUUID(ep.SeasonID),
		MediaItemId:   toOasUUID(ep.MediaItemID),
		SeasonNumber:  ep.SeasonNumber,
		EpisodeNumber: ep.EpisodeNumber,
		Title:         ep.Title,
		Files:         files,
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
	return oep
}
