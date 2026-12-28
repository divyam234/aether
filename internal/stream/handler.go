package stream

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	gendb "github.com/divyam234/aether/gen/db"
	"github.com/divyam234/aether/internal/auth"
	"github.com/divyam234/aether/internal/debrid"
	"github.com/divyam234/aether/internal/media"
	"github.com/divyam234/aether/internal/scanner"
	"github.com/divyam234/aether/internal/telemetry"
)

// Handler serves binary video streams (Direct Play Range + HLS playlists),
// signed remote/debrid HTTP proxies, cached media assets, and SSE events strictly on /stream/*.
type Handler struct {
	queries     *gendb.Queries
	cache       *media.Cache
	hub         *telemetry.Hub
	authSvc     *auth.Service
	debridMgr   *debrid.Manager
	signer      *TokenSigner
	proxyClient *http.Client
}

func NewHandler(queries *gendb.Queries, cache *media.Cache, hub *telemetry.Hub, authSvc *auth.Service) *Handler {
	return &Handler{
		queries:     queries,
		cache:       cache,
		hub:         hub,
		authSvc:     authSvc,
		proxyClient: &http.Client{},
	}
}

func (h *Handler) WithProxy(debridMgr *debrid.Manager, signer *TokenSigner) *Handler {
	h.debridMgr = debridMgr
	h.signer = signer
	return h
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /stream/direct/{fileId}", h.handleDirectPlay)
	mux.HandleFunc("HEAD /stream/direct/{fileId}", h.handleDirectPlay)
	mux.HandleFunc("GET /stream/hls/{fileId}/master.m3u8", h.handleHLSMaster)
	mux.HandleFunc("GET /stream/hls/{fileId}/index.m3u8", h.handleHLSMediaPlaylist)
	mux.HandleFunc("GET /stream/proxy/{token}", h.handleProxyStream)
	mux.HandleFunc("HEAD /stream/proxy/{token}", h.handleProxyStream)
	mux.HandleFunc("GET /stream/debrid/{token}", h.handleDebridStream)
	mux.HandleFunc("HEAD /stream/debrid/{token}", h.handleDebridStream)
	mux.HandleFunc("GET /stream/subtitles/{fileId}/{track}", h.handleSubtitleVTT)
	mux.HandleFunc("GET /stream/sub-proxy/{token}", h.handleSubtitleProxy)
	mux.HandleFunc("GET /stream/assets/{key...}", h.handleCachedAsset)
	mux.HandleFunc("GET /stream/events", h.handleSSE)
	return mux
}

func (h *Handler) authenticate(w http.ResponseWriter, r *http.Request) (*auth.Claims, bool) {
	if h.authSvc == nil {
		return nil, true
	}
	var tok string
	if hdr := r.Header.Get("Authorization"); strings.HasPrefix(hdr, "Bearer ") {
		tok = strings.TrimSpace(strings.TrimPrefix(hdr, "Bearer "))
	}
	if tok == "" {
		tok = strings.TrimSpace(r.URL.Query().Get("token"))
	}
	if tok == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return nil, false
	}
	claims, err := h.authSvc.ParseAccessToken(tok)
	if err != nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return nil, false
	}
	return claims, true
}

func (h *Handler) checkParentalControl(ctx context.Context, w http.ResponseWriter, claims *auth.Claims, mediaItemID uuid.NullUUID) bool {
	if claims == nil || claims.ProfileID == nil || !mediaItemID.Valid || h.queries == nil {
		return true
	}
	p, err := h.queries.GetProfileByID(ctx, *claims.ProfileID)
	if err != nil || !p.MaxContentRating.Valid || p.MaxContentRating.String == "" {
		return true
	}
	maxRank := scanner.ContentRatingRank(p.MaxContentRating.String)
	item, err := h.queries.GetMediaItem(ctx, mediaItemID.UUID)
	if err != nil {
		return true
	}
	if item.ContentRatingRank > maxRank {
		http.Error(w, "restricted by profile parental controls", http.StatusForbidden)
		return false
	}
	return true
}

func tokenQuerySuffix(r *http.Request) string {
	if tok := strings.TrimSpace(r.URL.Query().Get("token")); tok != "" {
		return "?token=" + tok
	}
	return ""
}

type countingWriter struct {
	http.ResponseWriter
	ctx     context.Context
	onWrite func(int64)
}

func (cw *countingWriter) Write(p []byte) (int, error) {
	if cw.ctx != nil {
		if err := cw.ctx.Err(); err != nil {
			return 0, err
		}
	}
	n, err := cw.ResponseWriter.Write(p)
	if n > 0 && cw.onWrite != nil {
		cw.onWrite(int64(n))
	}
	return n, err
}

func (h *Handler) handleDirectPlay(w http.ResponseWriter, r *http.Request) {
	claims, ok := h.authenticate(w, r)
	if !ok {
		return
	}
	fileID, err := uuid.Parse(r.PathValue("fileId"))
	if err != nil {
		http.Error(w, "invalid fileId", http.StatusBadRequest)
		return
	}

	mf, err := h.queries.GetMediaFile(r.Context(), fileID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "media file not found", http.StatusNotFound)
			return
		}
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if !h.checkParentalControl(r.Context(), w, claims, mf.MediaItemID) {
		return
	}

	f, err := os.Open(mf.FilePath)
	if err != nil {
		http.Error(w, "media file unavailable on disk", http.StatusNotFound)
		return
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		http.Error(w, "stat failed", http.StatusInternalServerError)
		return
	}

	if r.Method == http.MethodGet && (r.URL.Query().Get("remux") == "1" || r.URL.Query().Get("audio") != "") {
		_ = f.Close()
		h.serveRemuxedStream(w, r, mf.FilePath, false, nil, filepath.Base(mf.FilePath), "local_remux")
		return
	}

	if ct := contentTypeForExt(filepath.Ext(mf.FilePath)); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.Header().Set("Accept-Ranges", "bytes")

	streamCtx, cancel := context.WithCancel(r.Context())
	defer cancel()

	streamID := uuid.NewString()
	var onBytes func(int64)
	if h.hub != nil && r.Method == http.MethodGet {
		onBytes = h.hub.RegisterStreamWithCancel(streamID, mf.ID, filepath.Base(mf.FilePath), r.RemoteAddr, "direct_play", cancel)
		defer h.hub.UnregisterStream(streamID)
	}

	cw := &countingWriter{ResponseWriter: w, ctx: streamCtx, onWrite: onBytes}
	http.ServeContent(cw, r.WithContext(streamCtx), filepath.Base(mf.FilePath), st.ModTime(), f)
}

func (h *Handler) handleHLSMaster(w http.ResponseWriter, r *http.Request) {
	claims, ok := h.authenticate(w, r)
	if !ok {
		return
	}
	fileID, err := uuid.Parse(r.PathValue("fileId"))
	if err != nil {
		http.Error(w, "invalid fileId", http.StatusBadRequest)
		return
	}
	mf, err := h.queries.GetMediaFile(r.Context(), fileID)
	if err != nil {
		http.Error(w, "media file not found", http.StatusNotFound)
		return
	}
	if !h.checkParentalControl(r.Context(), w, claims, mf.MediaItemID) {
		return
	}
	bw := mf.Bitrate
	if bw <= 0 {
		bw = 4_000_000
	}
	w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
	_, _ = fmt.Fprintf(w, "#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-STREAM-INF:BANDWIDTH=%d\n/stream/hls/%s/index.m3u8%s\n", bw, mf.ID.String(), tokenQuerySuffix(r))
}

func (h *Handler) handleHLSMediaPlaylist(w http.ResponseWriter, r *http.Request) {
	claims, ok := h.authenticate(w, r)
	if !ok {
		return
	}
	fileID, err := uuid.Parse(r.PathValue("fileId"))
	if err != nil {
		http.Error(w, "invalid fileId", http.StatusBadRequest)
		return
	}
	mf, err := h.queries.GetMediaFile(r.Context(), fileID)
	if err != nil {
		http.Error(w, "media file not found", http.StatusNotFound)
		return
	}

	if !h.checkParentalControl(r.Context(), w, claims, mf.MediaItemID) {
		return
	}

	dur := mf.DurationSecs
	if dur <= 0 {
		dur = 6.0
	}
	targetDur := int(math.Ceil(dur))
	w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
	_, _ = fmt.Fprintf(w,
		"#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-TARGETDURATION:%d\n#EXT-X-MEDIA-SEQUENCE:0\n#EXT-X-PLAYLIST-TYPE:VOD\n#EXTINF:%.3f,\n/stream/direct/%s%s\n#EXT-X-ENDLIST\n",
		targetDur, dur, mf.ID.String(), tokenQuerySuffix(r),
	)
}

func (h *Handler) handleCachedAsset(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	fullPath := h.cache.Path(key)
	if fullPath == "" {
		http.Error(w, "invalid asset key", http.StatusBadRequest)
		return
	}
	f, err := os.Open(fullPath)
	if err != nil {
		http.Error(w, "asset not found", http.StatusNotFound)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		http.Error(w, "asset not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeContent(w, r, st.Name(), st.ModTime(), f)
}

var srtTimeArrowRe = regexp.MustCompile(`(\d{2}:\d{2}:\d{2}),(\d{3})\s*-->\s*(\d{2}:\d{2}:\d{2}),(\d{3})`)

// ConvertSRTToWebVTT converts a SubRip (.srt) subtitle payload into WebVTT on the fly
// for native HTML5 <track> playback without ffmpeg transcoding.
func ConvertSRTToWebVTT(raw string) string {
	cleaned := strings.TrimPrefix(raw, "\xef\xbb\xbf")
	cleaned = strings.ReplaceAll(cleaned, "\r\n", "\n")
	cleaned = strings.ReplaceAll(cleaned, "\r", "\n")
	trimmed := strings.TrimSpace(cleaned)
	if strings.HasPrefix(trimmed, "WEBVTT") {
		return trimmed + "\n"
	}
	converted := srtTimeArrowRe.ReplaceAllString(trimmed, "$1.$2 --> $3.$4")
	return "WEBVTT\n\n" + converted + "\n"
}

func (h *Handler) handleSubtitleVTT(w http.ResponseWriter, r *http.Request) {
	claims, ok := h.authenticate(w, r)
	if !ok {
		return
	}
	fileID, err := uuid.Parse(r.PathValue("fileId"))
	if err != nil {
		http.Error(w, "invalid fileId", http.StatusBadRequest)
		return
	}
	trackRaw := strings.TrimSuffix(r.PathValue("track"), ".vtt")
	trackIdx, err := strconv.Atoi(trackRaw)
	if err != nil || trackIdx < 0 {
		http.Error(w, "invalid subtitle track index", http.StatusBadRequest)
		return
	}

	mf, err := h.queries.GetMediaFile(r.Context(), fileID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "media file not found", http.StatusNotFound)
			return
		}
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if !h.checkParentalControl(r.Context(), w, claims, mf.MediaItemID) {
		return
	}

	var tracks []media.SubtitleTrackSpec
	if err := json.Unmarshal(mf.SubtitleTracks, &tracks); err != nil {
		http.Error(w, "subtitle metadata unavailable", http.StatusNotFound)
		return
	}

	var chosen *media.SubtitleTrackSpec
	for i := range tracks {
		if tracks[i].Index == trackIdx {
			chosen = &tracks[i]
			break
		}
	}
	if chosen == nil && trackIdx < len(tracks) {
		chosen = &tracks[trackIdx]
	}
	if chosen == nil || chosen.CacheKey == "" {
		http.Error(w, "subtitle track not found", http.StatusNotFound)
		return
	}

	subPath := h.cache.Path(chosen.CacheKey)
	if subPath == "" {
		subPath = chosen.CacheKey
	}
	raw, err := os.ReadFile(subPath)
	if err != nil {
		http.Error(w, "subtitle file unavailable", http.StatusNotFound)
		return
	}

	vtt := ConvertSRTToWebVTT(string(raw))
	w.Header().Set("Content-Type", "text/vtt; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write([]byte(vtt))
}

func (h *Handler) handleSSE(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.authenticate(w, r); !ok {
		return
	}
	if h.hub == nil {
		http.Error(w, "events unavailable", http.StatusServiceUnavailable)
		return
	}
	h.hub.ServeSSE(w, r)
}

func contentTypeForExt(ext string) string {
	switch strings.ToLower(ext) {
	case ".mp4", ".m4v":
		return "video/mp4"
	case ".mkv":
		return "video/x-matroska"
	case ".webm":
		return "video/webm"
	case ".mov":
		return "video/quicktime"
	case ".ts", ".m2ts":
		return "video/mp2t"
	case ".vtt":
		return "text/vtt; charset=utf-8"
	case ".srt":
		return "application/x-subrip; charset=utf-8"
	default:
		return ""
	}
}
