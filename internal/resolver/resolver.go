package resolver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	gendb "github.com/divyam234/aether/gen/db"
	"github.com/divyam234/aether/internal/media"
)

type StreamSource struct {
	ID           string
	Origin       string // "local" | "addon"
	ProviderName string
	Title        string
	URL          string
	PlaybackMode string // "direct_play" | "remux" | "hls" | "external"
	Container    string
	Resolution   string
	HDRFormat    string
	VideoCodec   string
	AudioCodec   string
	Bitrate      int64
	FileSize     int64
	Edition      string
	Score        int32
}

type StremioManifest struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
	Raw         []byte `json:"-"`
}

type addonCacheEntry struct {
	streams   []StreamSource
	expiresAt time.Time
}

type Resolver struct {
	queries      *gendb.Queries
	httpClient   *http.Client
	addonTimeout time.Duration
	cacheTTL     time.Duration

	mu    sync.RWMutex
	cache map[string]addonCacheEntry
}

func New(queries *gendb.Queries, addonTimeout, cacheTTL time.Duration) *Resolver {
	if addonTimeout <= 0 {
		addonTimeout = 2500 * time.Millisecond
	}
	if cacheTTL <= 0 {
		cacheTTL = 10 * time.Minute
	}
	return &Resolver{
		queries: queries,
		httpClient:   &http.Client{},
		addonTimeout: addonTimeout,
		cacheTTL:     cacheTTL,
		cache:        make(map[string]addonCacheEntry),
	}
}

// FetchManifest fetches and validates a Stremio-compatible HTTP manifest.json.
func (r *Resolver) FetchManifest(ctx context.Context, manifestURL string) (*StremioManifest, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, manifestURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := r.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("addon manifest returned status %d", resp.StatusCode)
	}
	var raw json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, err
	}
	var m StremioManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	if m.ID == "" || m.Name == "" {
		return nil, fmt.Errorf("invalid stremio manifest: missing id or name")
	}
	if m.Version == "" {
		m.Version = "1.0.0"
	}
	m.Raw = raw
	return &m, nil
}

// Resolve aggregates local NAS media_files and enabled Stremio HTTP addons in parallel
// (strict 2.5s timeout per add-on, 10-min in-memory cache) and returns a ranked list.
func (r *Resolver) Resolve(ctx context.Context, item gendb.MediaItem, episode *gendb.Episode) ([]StreamSource, error) {
	var localFiles []gendb.MediaFile
	var err error
	if episode != nil {
		localFiles, err = r.queries.ListMediaFilesByEpisode(ctx, uuid.NullUUID{UUID: episode.ID, Valid: true})
	} else {
		localFiles, err = r.queries.ListMediaFilesByMediaItem(ctx, uuid.NullUUID{UUID: item.ID, Valid: true})
	}
	if err != nil {
		return nil, err
	}

	streams := make([]StreamSource, 0, len(localFiles)+8)
	for _, f := range localFiles {
		var vSpec media.VideoSpec
		_ = json.Unmarshal(f.VideoSpec, &vSpec)
		var aTracks []media.AudioTrackSpec
		_ = json.Unmarshal(f.AudioTracks, &aTracks)
		audioCodec := ""
		if len(aTracks) > 0 {
			audioCodec = aTracks[0].Codec
		}

		res := f.Resolution.String
		hdr := f.HdrFormat.String
		edition := f.Edition.String

		titleParts := []string{"Direct Play"}
		if res != "" {
			titleParts = append(titleParts, res)
		}
		if hdr != "" {
			titleParts = append(titleParts, hdr)
		}
		if vSpec.Codec != "" {
			titleParts = append(titleParts, strings.ToUpper(vSpec.Codec))
		}
		if edition != "" {
			titleParts = append(titleParts, edition)
		}

		streams = append(streams, StreamSource{
			ID:           "local:" + f.ID.String(),
			Origin:       "local",
			ProviderName: "Local NAS",
			Title:        strings.Join(titleParts, " · "),
			URL:          fmt.Sprintf("/stream/direct/%s", f.ID.String()),
			PlaybackMode: "direct_play",
			Container:    f.Container,
			Resolution:   res,
			HDRFormat:    hdr,
			VideoCodec:   vSpec.Codec,
			AudioCodec:   audioCodec,
			Bitrate:      f.Bitrate,
			FileSize:     f.FileSize,
			Edition:      edition,
			Score:        scoreStream("local", res, hdr, f.Bitrate, 0),
		})
	}

	// Query enabled Stremio HTTP addons in parallel if an IMDb/TMDB external ID exists.
	var extIDs map[string]string
	_ = json.Unmarshal(item.ExternalIds, &extIDs)
	stremioID := extIDs["imdb"]
	if stremioID == "" && extIDs["tmdb"] != "" {
		stremioID = "tmdb:" + extIDs["tmdb"]
	}

	if stremioID != "" {
		stremioType := "movie"
		if item.Kind == "series" {
			stremioType = "series"
			if episode != nil {
				stremioID = fmt.Sprintf("%s:%d:%d", stremioID, episode.SeasonNumber, episode.EpisodeNumber)
			}
		}

		addons, err := r.queries.ListEnabledAddons(ctx)
		if err == nil && len(addons) > 0 {
			addonStreams := r.queryAddonsParallel(ctx, addons, stremioType, stremioID)
			streams = append(streams, addonStreams...)
		}
	}

	sort.SliceStable(streams, func(i, j int) bool {
		return streams[i].Score > streams[j].Score
	})
	return streams, nil
}

func (r *Resolver) queryAddonsParallel(ctx context.Context, addons []gendb.Addon, stremioType, stremioID string) []StreamSource {
	var wg sync.WaitGroup
	var mu sync.Mutex
	var results []StreamSource

	for _, addon := range addons {
		wg.Add(1)
		go func(a gendb.Addon) {
			defer wg.Done()
			cacheKey := fmt.Sprintf("%s|%s|%s", a.ID.String(), stremioType, stremioID)
			if cached, ok := r.getCached(cacheKey); ok {
				mu.Lock()
				results = append(results, cached...)
				mu.Unlock()
				return
			}

			addonCtx, cancel := context.WithTimeout(ctx, r.addonTimeout)
			defer cancel()

			fetched := r.fetchAddonStreams(addonCtx, a, stremioType, stremioID)
			r.setCached(cacheKey, fetched)

			mu.Lock()
			results = append(results, fetched...)
			mu.Unlock()
		}(addon)
	}
	wg.Wait()
	return results
}

func (r *Resolver) fetchAddonStreams(ctx context.Context, addon gendb.Addon, stremioType, stremioID string) []StreamSource {
	base := strings.TrimSuffix(addon.ManifestUrl, "/manifest.json")
	base = strings.TrimRight(base, "/")
	endpoint := fmt.Sprintf("%s/stream/%s/%s.json", base, stremioType, stremioID)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil
	}
	resp, err := r.httpClient.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}

	var payload struct {
		Streams []struct {
			Name        string `json:"name"`
			Title       string `json:"title"`
			Description string `json:"description"`
			URL         string `json:"url"`
			ExternalURL string `json:"externalUrl"`
		} `json:"streams"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil
	}

	out := make([]StreamSource, 0, len(payload.Streams))
	for i, s := range payload.Streams {
		u := s.URL
		mode := "direct_play"
		if u == "" {
			u = s.ExternalURL
			mode = "external"
		}
		if u == "" {
			continue
		}
		title := s.Title
		if title == "" {
			title = s.Description
		}
		if title == "" {
			title = s.Name
		}
		res := inferQuality(title + " " + s.Name)
		hdr := inferHDR(title + " " + s.Name)
		out = append(out, StreamSource{
			ID:           fmt.Sprintf("addon:%s:%d", addon.ID.String(), i),
			Origin:       "addon",
			ProviderName: addon.Name,
			Title:        title,
			URL:          u,
			PlaybackMode: mode,
			Resolution:   res,
			HDRFormat:    hdr,
			Score:        scoreStream("addon", res, hdr, 0, int(addon.Priority)),
		})
	}
	return out
}

func (r *Resolver) getCached(key string) ([]StreamSource, bool) {
	r.mu.RLock()
	entry, ok := r.cache[key]
	r.mu.RUnlock()
	if !ok || time.Now().After(entry.expiresAt) {
		return nil, false
	}
	cp := make([]StreamSource, len(entry.streams))
	copy(cp, entry.streams)
	return cp, true
}

func (r *Resolver) setCached(key string, streams []StreamSource) {
	cp := make([]StreamSource, len(streams))
	copy(cp, streams)
	now := time.Now()
	r.mu.Lock()
	if len(r.cache) >= 500 {
		for k, v := range r.cache {
			if now.After(v.expiresAt) {
				delete(r.cache, k)
			}
		}
		if len(r.cache) >= 500 {
			for k := range r.cache {
				delete(r.cache, k)
				if len(r.cache) < 400 {
					break
				}
			}
		}
	}
	r.cache[key] = addonCacheEntry{
		streams:   cp,
		expiresAt: now.Add(r.cacheTTL),
	}
	r.mu.Unlock()
}

func scoreStream(origin, res, hdr string, bitrate int64, addonPriority int) int32 {
	var score int32
	if origin == "local" {
		score += 1000
	} else {
		score += max(int32(100), int32(600-addonPriority))
	}
	switch strings.ToLower(res) {
	case "2160p", "4k":
		score += 300
	case "1080p":
		score += 200
	case "720p":
		score += 100
	}
	if hdr != "" {
		score += 50
	}
	if bitrate > 0 {
		score += int32(min(bitrate/1_000_000, 100))
	}
	return score
}

func inferQuality(s string) string {
	u := strings.ToUpper(s)
	switch {
	case strings.Contains(u, "2160P") || strings.Contains(u, "4K"):
		return "2160p"
	case strings.Contains(u, "1080P"):
		return "1080p"
	case strings.Contains(u, "720P"):
		return "720p"
	case strings.Contains(u, "480P"):
		return "480p"
	default:
		return ""
	}
}

func inferHDR(s string) string {
	u := strings.ToUpper(s)
	switch {
	case strings.Contains(u, "DV") || strings.Contains(u, "DOLBY VISION"):
		return "Dolby Vision"
	case strings.Contains(u, "HDR10+"):
		return "HDR10+"
	case strings.Contains(u, "HDR"):
		return "HDR10"
	default:
		return ""
	}
}
