package resolver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	gendb "github.com/divyam234/aether/gen/db"
	"github.com/divyam234/aether/internal/debrid"
	"github.com/divyam234/aether/internal/media"
	"github.com/divyam234/aether/internal/stream"
)

type StreamSource struct {
	ID           string
	Origin       string // "local" | "addon" | "debrid"
	ProviderName string
	Title        string
	URL          string
	Cached       *bool
	InfoHash     string
	PlaybackMode string // "direct_play" | "hls" | "external"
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

type ManifestExtra struct {
	Name       string   `json:"name"`
	Options    []string `json:"options"`
	IsRequired bool     `json:"isRequired"`
}

type ManifestCatalog struct {
	Type   string          `json:"type"`
	ID     string          `json:"id"`
	Name   string          `json:"name"`
	Extra  []ManifestExtra `json:"extra"`
	Genres []string        `json:"-"`
}

type StremioManifest struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Version      string            `json:"version"`
	Description  string            `json:"description"`
	Resources    []string          `json:"-"`
	Types        []string          `json:"types"`
	Catalogs     []ManifestCatalog `json:"catalogs"`
	IDPrefixes   []string          `json:"idPrefixes"`
	Configurable bool              `json:"-"`
	ConfigureURL string            `json:"-"`
	Raw          []byte            `json:"-"`
}

type CatalogSourceSummary struct {
	AddonID   uuid.UUID
	AddonName string
	Type      string
	CatalogID string
	Name      string
	Genres    []string
}

type CatalogItem struct {
	ID              string
	Kind            string
	Title           string
	Overview        string
	ReleaseYear     int32
	Rating          float64
	Genres          []string
	PosterURL       string
	BackdropURL     string
	ExternalIDs     map[string]string
	SourceAddonID   *uuid.UUID
	SourceAddonName string
	LocalMediaID    *uuid.UUID
	HasLocalFile    bool
}

type CatalogBrowseOptions struct {
	Kind      string
	AddonID   *uuid.UUID
	CatalogID string
	Genre     string
	Search    string
	Skip      int32
}

type CatalogBrowseResult struct {
	Items    []CatalogItem
	Catalogs []CatalogSourceSummary
}

type MetaVideo struct {
	ID       string
	Title    string
	Season   int32
	Episode  int32
	Overview string
	StillURL string
}

type RemoteMeta struct {
	ID          string
	Kind        string
	Title       string
	Overview    string
	ReleaseYear int32
	Rating      float64
	RuntimeSecs int32
	Genres      []string
	PosterURL   string
	BackdropURL string
	ExternalIDs map[string]string
	Cast        []string
	Director    []string
	Videos      []MetaVideo
}

type RemoteSubtitle struct {
	Index    int
	Language string
	Title    string
	Codec    string
	URL      string
}

type cacheEntry[T any] struct {
	val       T
	expiresAt time.Time
}

type Resolver struct {
	queries      *gendb.Queries
	httpClient   *http.Client
	addonTimeout time.Duration
	cacheTTL     time.Duration
	debridMgr    *debrid.Manager
	signer       *stream.TokenSigner

	mu           sync.RWMutex
	streamCache  map[string]cacheEntry[[]StreamSource]
	catalogCache map[string]cacheEntry[[]CatalogItem]
	metaCache    map[string]cacheEntry[*RemoteMeta]
	subCache     map[string]cacheEntry[[]RemoteSubtitle]
}

func New(queries *gendb.Queries, addonTimeout, cacheTTL time.Duration) *Resolver {
	if addonTimeout <= 0 {
		addonTimeout = 2500 * time.Millisecond
	}
	if cacheTTL <= 0 {
		cacheTTL = 10 * time.Minute
	}
	return &Resolver{
		queries:      queries,
		httpClient:   &http.Client{},
		addonTimeout: addonTimeout,
		cacheTTL:     cacheTTL,
		streamCache:  make(map[string]cacheEntry[[]StreamSource]),
		catalogCache: make(map[string]cacheEntry[[]CatalogItem]),
		metaCache:    make(map[string]cacheEntry[*RemoteMeta]),
		subCache:     make(map[string]cacheEntry[[]RemoteSubtitle]),
	}
}

func (r *Resolver) WithProxyAndDebrid(debridMgr *debrid.Manager, signer *stream.TokenSigner) *Resolver {
	r.debridMgr = debridMgr
	r.signer = signer
	return r
}

func (r *Resolver) InvalidateCache() {
	r.mu.Lock()
	r.streamCache = make(map[string]cacheEntry[[]StreamSource])
	r.catalogCache = make(map[string]cacheEntry[[]CatalogItem])
	r.metaCache = make(map[string]cacheEntry[*RemoteMeta])
	r.subCache = make(map[string]cacheEntry[[]RemoteSubtitle])
	r.mu.Unlock()
}

const defaultUserAgent = "AETHER/1.0"

func newAddonRequest(ctx context.Context, endpoint string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", defaultUserAgent)
	req.Header.Set("Accept", "application/json")
	return req, nil
}

// NormalizeManifestURL turns stremio:// URLs into https:// URLs and rewrites trailing /configure to /manifest.json.
func NormalizeManifestURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(strings.ToLower(trimmed), "stremio://") {
		trimmed = "https://" + trimmed[len("stremio://"):]
	}
	trimmedNoSlash := strings.TrimRight(trimmed, "/")
	if strings.HasSuffix(strings.ToLower(trimmedNoSlash), "/configure") {
		trimmed = trimmedNoSlash[:len(trimmedNoSlash)-len("/configure")] + "/manifest.json"
	}
	return trimmed
}

func addonBaseURL(manifestURL string) string {
	base := strings.TrimSuffix(NormalizeManifestURL(manifestURL), "/manifest.json")
	return strings.TrimRight(base, "/")
}

// ParseManifest decodes a Stremio manifest.json supporting both string and object resources.
func ParseManifest(raw []byte, manifestURL string) (*StremioManifest, error) {
	var envelope struct {
		ID            string            `json:"id"`
		Name          string            `json:"name"`
		Version       string            `json:"version"`
		Description   string            `json:"description"`
		Resources     []json.RawMessage `json:"resources"`
		Types         []string          `json:"types"`
		Catalogs      []ManifestCatalog `json:"catalogs"`
		IDPrefixes    []string          `json:"idPrefixes"`
		BehaviorHints struct {
			Configurable bool `json:"configurable"`
		} `json:"behaviorHints"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, err
	}
	if envelope.ID == "" || envelope.Name == "" {
		return nil, fmt.Errorf("invalid stremio manifest: missing id or name")
	}
	if envelope.Version == "" {
		envelope.Version = "1.0.0"
	}

	resources := make([]string, 0, len(envelope.Resources))
	seenRes := make(map[string]bool)
	for _, entry := range envelope.Resources {
		var name string
		if err := json.Unmarshal(entry, &name); err != nil {
			var obj struct {
				Name string `json:"name"`
			}
			if err2 := json.Unmarshal(entry, &obj); err2 == nil {
				name = obj.Name
			}
		}
		name = strings.TrimSpace(name)
		if name != "" && !seenRes[name] {
			seenRes[name] = true
			resources = append(resources, name)
		}
	}

	catalogs := make([]ManifestCatalog, 0, len(envelope.Catalogs))
	for _, cat := range envelope.Catalogs {
		genres := make([]string, 0)
		for _, ex := range cat.Extra {
			if ex.Name == "genre" && len(ex.Options) > 0 {
				genres = append(genres, ex.Options...)
			}
		}
		cat.Genres = genres
		catalogs = append(catalogs, cat)
	}

	types := envelope.Types
	if types == nil {
		types = []string{}
	}
	m := &StremioManifest{
		ID:           envelope.ID,
		Name:         envelope.Name,
		Version:      envelope.Version,
		Description:  envelope.Description,
		Resources:    resources,
		Types:        types,
		Catalogs:     catalogs,
		IDPrefixes:   envelope.IDPrefixes,
		Configurable: envelope.BehaviorHints.Configurable,
		Raw:          raw,
	}
	if m.Configurable && manifestURL != "" {
		m.ConfigureURL = addonBaseURL(manifestURL) + "/configure"
	}
	return m, nil
}

func manifestHasResource(m *StremioManifest, resource string) bool {
	if m == nil {
		return false
	}
	if len(m.Resources) == 0 {
		// Legacy manifests omitting resources default to stream if no catalogs declared.
		return resource == "stream"
	}
	for _, res := range m.Resources {
		if res == resource {
			return true
		}
	}
	return false
}

// FetchManifest fetches and validates a Stremio-compatible HTTP manifest.json.
func (r *Resolver) FetchManifest(ctx context.Context, manifestURL string) (*StremioManifest, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	normalized := NormalizeManifestURL(manifestURL)
	req, err := newAddonRequest(ctx, normalized)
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
	return ParseManifest(raw, normalized)
}

func externalIDForItem(item gendb.MediaItem) (stremioID string, ok bool) {
	var extIDs map[string]string
	_ = json.Unmarshal(item.ExternalIds, &extIDs)
	if id := strings.TrimSpace(extIDs["imdb"]); id != "" {
		return id, true
	}
	if id := strings.TrimSpace(extIDs["tmdb"]); id != "" {
		return "tmdb:" + id, true
	}
	return "", false
}

// Resolve aggregates local NAS media_files and enabled Stremio HTTP / Debrid addons in parallel
// and returns a ranked list. infoHash streams are minted as two-phase /stream/debrid/{token} URLs.
func (r *Resolver) Resolve(ctx context.Context, item gendb.MediaItem, episode *gendb.Episode) ([]StreamSource, error) {
	var localFiles []gendb.MediaFile
	var err error
	if r.queries != nil {
		if episode != nil {
			localFiles, err = r.queries.ListMediaFilesByEpisode(ctx, uuid.NullUUID{UUID: episode.ID, Valid: true})
		} else {
			localFiles, err = r.queries.ListMediaFilesByMediaItem(ctx, uuid.NullUUID{UUID: item.ID, Valid: true})
		}
		if err != nil {
			return nil, err
		}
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
			Score:        scoreStream("local", res, hdr, f.Bitrate, 0, false),
		})
	}

	stremioID, hasID := externalIDForItem(item)
	if hasID && r.queries != nil {
		stremioType := "movie"
		if item.Kind == "series" {
			stremioType = "series"
			if episode != nil {
				stremioID = fmt.Sprintf("%s:%d:%d", stremioID, episode.SeasonNumber, episode.EpisodeNumber)
			}
		}
		addons, err := r.queries.ListEnabledAddons(ctx)
		if err == nil && len(addons) > 0 {
			addonStreams := r.QueryAddonsParallel(ctx, addons, stremioType, stremioID)
			streams = append(streams, addonStreams...)
		}
	}

	sort.SliceStable(streams, func(i, j int) bool {
		return streams[i].Score > streams[j].Score
	})
	return streams, nil
}

func (r *Resolver) QueryAddonsParallel(ctx context.Context, addons []gendb.Addon, stremioType, stremioID string) []StreamSource {
	hasDebrid := false
	if r.debridMgr != nil {
		hasDebrid, _ = r.debridMgr.HasEnabledAccounts(ctx)
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	var results []StreamSource

	for _, addon := range addons {
		manifest, err := ParseManifest(addon.ManifestJson, addon.ManifestUrl)
		if err != nil || !manifestHasResource(manifest, "stream") {
			continue
		}
		wg.Add(1)
		go func(a gendb.Addon) {
			defer wg.Done()
			cacheKey := fmt.Sprintf("%s|%s|%s|%t", a.ID.String(), stremioType, stremioID, hasDebrid)
			if cached, ok := getCacheEntry(&r.mu, r.streamCache, cacheKey); ok {
				mu.Lock()
				results = append(results, cached...)
				mu.Unlock()
				return
			}
			addonCtx, cancel := context.WithTimeout(ctx, r.addonTimeout)
			defer cancel()

			fetched := r.fetchAddonStreams(addonCtx, a, stremioType, stremioID, hasDebrid)
			setCacheEntry(&r.mu, r.streamCache, cacheKey, fetched, r.cacheTTL, 500)

			mu.Lock()
			results = append(results, fetched...)
			mu.Unlock()
		}(addon)
	}
	wg.Wait()

	// Optionally mark debrid cache hits in one fast parallel batch.
	if hasDebrid && r.debridMgr != nil {
		seen := make(map[string]bool)
		var hashes []string
		for _, s := range results {
			if s.InfoHash != "" && !seen[s.InfoHash] {
				seen[s.InfoHash] = true
				hashes = append(hashes, s.InfoHash)
			}
		}
		if len(hashes) > 0 {
			hits := r.debridMgr.CheckCachedAny(ctx, hashes)
			for i := range results {
				if results[i].InfoHash != "" {
					if prov, ok := hits[results[i].InfoHash]; ok {
						yes := true
						results[i].Cached = &yes
						results[i].Score += 150
						if !strings.Contains(strings.ToLower(results[i].ProviderName), prov) {
							results[i].ProviderName = results[i].ProviderName + " · " + prov
						}
					}
				}
			}
		}
	}
	return results
}

func (r *Resolver) fetchAddonStreams(ctx context.Context, addon gendb.Addon, stremioType, stremioID string, hasDebrid bool) []StreamSource {
	endpoint := fmt.Sprintf("%s/stream/%s/%s.json", addonBaseURL(addon.ManifestUrl), stremioType, stremioID)
	req, err := newAddonRequest(ctx, endpoint)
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
			Name          string `json:"name"`
			Title         string `json:"title"`
			Description   string `json:"description"`
			URL           string `json:"url"`
			ExternalURL   string `json:"externalUrl"`
			InfoHash      string `json:"infoHash"`
			FileIdx       *int   `json:"fileIdx"`
			BehaviorHints struct {
				Filename     string `json:"filename"`
				VideoSize    int64  `json:"videoSize"`
				NotWebReady  bool   `json:"notWebReady"`
				ProxyHeaders struct {
					Request map[string]string `json:"request"`
				} `json:"proxyHeaders"`
			} `json:"behaviorHints"`
		} `json:"streams"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil
	}

	out := make([]StreamSource, 0, len(payload.Streams))
	for i, s := range payload.Streams {
		title := firstNonEmpty(s.Title, s.Description, s.Name, addon.Name)
		res := inferQuality(title + " " + s.Name)
		hdr := inferHDR(title + " " + s.Name)
		container := inferContainer(s.URL, s.BehaviorHints.Filename, title)
		headers := s.BehaviorHints.ProxyHeaders.Request

		if s.URL != "" {
			streamURL := s.URL
			if r.signer != nil {
				if tok, signErr := r.signer.Sign(stream.ProxyTokenPayload{
					Kind:    "url",
					URL:     s.URL,
					Headers: headers,
					Title:   title,
				}, 6*time.Hour); signErr == nil {
					streamURL = "/stream/proxy/" + tok
				}
			}
			out = append(out, StreamSource{
				ID:           fmt.Sprintf("addon:%s:%d", addon.ID.String(), i),
				Origin:       "addon",
				ProviderName: addon.Name,
				Title:        title,
				URL:          streamURL,
				PlaybackMode: "direct_play",
				Container:    container,
				Resolution:   res,
				HDRFormat:    hdr,
				FileSize:     s.BehaviorHints.VideoSize,
				Score:        scoreStream("addon", res, hdr, 0, int(addon.Priority), false),
			})
			continue
		}

		if s.InfoHash != "" && hasDebrid && r.signer != nil {
			fileIdx := -1
			if s.FileIdx != nil {
				fileIdx = *s.FileIdx
			}
			tok, signErr := r.signer.Sign(stream.ProxyTokenPayload{
				Kind:     "debrid",
				InfoHash: strings.ToLower(strings.TrimSpace(s.InfoHash)),
				FileIdx:  fileIdx,
				Filename: s.BehaviorHints.Filename,
				Title:    title,
			}, 6*time.Hour)
			if signErr != nil {
				continue
			}
			debridURL := "/stream/debrid/" + tok
			out = append(out, StreamSource{
				ID:           fmt.Sprintf("debrid:%s:%d", addon.ID.String(), i),
				Origin:       "debrid",
				ProviderName: addon.Name,
				Title:        title,
				URL:          debridURL,
				InfoHash:     strings.ToLower(strings.TrimSpace(s.InfoHash)),
				PlaybackMode: "direct_play",
				Container:    container,
				Resolution:   res,
				HDRFormat:    hdr,
				FileSize:     s.BehaviorHints.VideoSize,
				Score:        scoreStream("debrid", res, hdr, 0, int(addon.Priority), false),
			})
			continue
		}

		if s.ExternalURL != "" {
			out = append(out, StreamSource{
				ID:           fmt.Sprintf("addon:%s:%d", addon.ID.String(), i),
				Origin:       "addon",
				ProviderName: addon.Name,
				Title:        title,
				URL:          s.ExternalURL,
				PlaybackMode: "external",
				Resolution:   res,
				HDRFormat:    hdr,
				Score:        scoreStream("addon", res, hdr, 0, int(addon.Priority), false) - 200,
			})
		}
	}
	return out
}

// BrowseCatalogs fans out across enabled Stremio add-ons exposing catalog resources,
// deduplicates by canonical ID, and marks local library / file presence.
func (r *Resolver) BrowseCatalogs(ctx context.Context, opts CatalogBrowseOptions) (*CatalogBrowseResult, error) {
	if r.queries == nil {
		return &CatalogBrowseResult{Items: []CatalogItem{}, Catalogs: []CatalogSourceSummary{}}, nil
	}
	addons, err := r.queries.ListEnabledAddons(ctx)
	if err != nil {
		return nil, err
	}
	return r.BrowseAddonsCatalogs(ctx, addons, opts)
}

func (r *Resolver) BrowseAddonsCatalogs(ctx context.Context, addons []gendb.Addon, opts CatalogBrowseOptions) (*CatalogBrowseResult, error) {
	var summaries []CatalogSourceSummary
	type target struct {
		addon gendb.Addon
		cat   ManifestCatalog
	}
	var targets []target
	for _, a := range addons {
		m, err := ParseManifest(a.ManifestJson, a.ManifestUrl)
		if err != nil || !manifestHasResource(m, "catalog") {
			continue
		}
		for _, cat := range m.Catalogs {
			if cat.Type != "movie" && cat.Type != "series" {
				continue
			}
			summaries = append(summaries, CatalogSourceSummary{
				AddonID:   a.ID,
				AddonName: a.Name,
				Type:      cat.Type,
				CatalogID: cat.ID,
				Name:      firstNonEmpty(cat.Name, cat.ID),
				Genres:    cat.Genres,
			})
			if opts.AddonID != nil && a.ID != *opts.AddonID {
				continue
			}
			if opts.Kind != "" && cat.Type != opts.Kind {
				continue
			}
			if opts.CatalogID != "" && cat.ID != opts.CatalogID {
				continue
			}
			targets = append(targets, target{addon: a, cat: cat})
		}
	}

	if len(targets) > 6 && opts.CatalogID == "" {
		targets = targets[:6]
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	var rawItems []CatalogItem

	for _, t := range targets {
		wg.Add(1)
		go func(tgt target) {
			defer wg.Done()
			items := r.fetchCatalogItems(ctx, tgt.addon, tgt.cat, opts)
			mu.Lock()
			rawItems = append(rawItems, items...)
			mu.Unlock()
		}(t)
	}
	wg.Wait()

	// Deduplicate by canonical external ID (preferring items with poster/overview).
	dedup := make([]CatalogItem, 0, len(rawItems))
	indexByKey := make(map[string]int, len(rawItems))
	for _, item := range rawItems {
		key := strings.ToLower(item.ID)
		if v := strings.ToLower(strings.TrimSpace(item.ExternalIDs["imdb"])); v != "" {
			key = "imdb:" + v
		} else if v := strings.ToLower(strings.TrimSpace(item.ExternalIDs["tmdb"])); v != "" {
			key = "tmdb:" + strings.ToLower(item.Kind) + ":" + v
		}
		if idx, exists := indexByKey[key]; exists {
			if dedup[idx].PosterURL == "" && item.PosterURL != "" {
				dedup[idx].PosterURL = item.PosterURL
			}
			if dedup[idx].Overview == "" && item.Overview != "" {
				dedup[idx].Overview = item.Overview
			}
			continue
		}
		indexByKey[key] = len(dedup)
		dedup = append(dedup, item)
	}

	// Enrich with local media_items / media_files presence.
	if r.queries != nil && len(dedup) > 0 {
		if rows, err := r.queries.ListMediaExternalIDPresence(ctx); err == nil {
			localByExt := make(map[string]struct {
				id       uuid.UUID
				hasLocal bool
			}, len(rows))
			for _, row := range rows {
				var ext map[string]string
				_ = json.Unmarshal(row.ExternalIds, &ext)
				entry := struct {
					id       uuid.UUID
					hasLocal bool
				}{id: row.ID, hasLocal: row.HasLocalFile}
				if v := strings.ToLower(ext["imdb"]); v != "" {
					localByExt[v] = entry
				}
				if v := strings.ToLower(ext["tmdb"]); v != "" {
					localByExt["tmdb:"+strings.ToLower(row.Kind)+":"+v] = entry
				}
			}
			for i := range dedup {
				if v := strings.ToLower(dedup[i].ExternalIDs["imdb"]); v != "" {
					if hit, ok := localByExt[v]; ok {
						id := hit.id
						dedup[i].LocalMediaID = &id
						dedup[i].HasLocalFile = hit.hasLocal
						continue
					}
				}
				if v := strings.ToLower(dedup[i].ExternalIDs["tmdb"]); v != "" {
					if hit, ok := localByExt["tmdb:"+strings.ToLower(dedup[i].Kind)+":"+v]; ok {
						id := hit.id
						dedup[i].LocalMediaID = &id
						dedup[i].HasLocalFile = hit.hasLocal
					}
				}
			}
		}
	}

	if summaries == nil {
		summaries = []CatalogSourceSummary{}
	}
	return &CatalogBrowseResult{Items: dedup, Catalogs: summaries}, nil
}

func (r *Resolver) fetchCatalogItems(ctx context.Context, addon gendb.Addon, cat ManifestCatalog, opts CatalogBrowseOptions) []CatalogItem {
	var extras []string
	if strings.TrimSpace(opts.Search) != "" {
		extras = append(extras, "search="+url.PathEscape(strings.TrimSpace(opts.Search)))
	}
	if strings.TrimSpace(opts.Genre) != "" {
		extras = append(extras, "genre="+url.PathEscape(strings.TrimSpace(opts.Genre)))
	}
	if opts.Skip > 0 {
		extras = append(extras, fmt.Sprintf("skip=%d", opts.Skip))
	}
	pathSuffix := ""
	if len(extras) > 0 {
		pathSuffix = "/" + strings.Join(extras, "&")
	}
	endpoint := fmt.Sprintf("%s/catalog/%s/%s%s.json", addonBaseURL(addon.ManifestUrl), cat.Type, url.PathEscape(cat.ID), pathSuffix)

	if cached, ok := getCacheEntry(&r.mu, r.catalogCache, endpoint); ok {
		return cached
	}

	reqCtx, cancel := context.WithTimeout(ctx, r.addonTimeout)
	defer cancel()

	req, err := newAddonRequest(reqCtx, endpoint)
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
		Metas []struct {
			ID          string   `json:"id"`
			Type        string   `json:"type"`
			Name        string   `json:"name"`
			Poster      string   `json:"poster"`
			Background  string   `json:"background"`
			Description string   `json:"description"`
			ReleaseInfo string   `json:"releaseInfo"`
			ImdbRating  any      `json:"imdbRating"`
			Genres      []string `json:"genres"`
		} `json:"metas"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil
	}

	items := make([]CatalogItem, 0, len(payload.Metas))
	for _, m := range payload.Metas {
		if m.ID == "" || m.Name == "" {
			continue
		}
		aid := addon.ID
		ext := parseExternalIDsFromStremioID(m.ID)
		genres := m.Genres
		if genres == nil {
			genres = []string{}
		}
		kind := cat.Type
		if m.Type == "movie" || m.Type == "series" {
			kind = m.Type
		}
		items = append(items, CatalogItem{
			ID:              m.ID,
			Kind:            kind,
			Title:           m.Name,
			Overview:        m.Description,
			ReleaseYear:     parseYear(m.ReleaseInfo),
			Rating:          parseFloatAny(m.ImdbRating),
			Genres:          genres,
			PosterURL:       m.Poster,
			BackdropURL:     m.Background,
			ExternalIDs:     ext,
			SourceAddonID:   &aid,
			SourceAddonName: addon.Name,
		})
	}
	setCacheEntry(&r.mu, r.catalogCache, endpoint, items, 5*time.Minute, 250)
	return items
}

// FetchMeta fetches rich metadata from a Stremio meta add-on (specific or first matching enabled add-on).
func (r *Resolver) FetchMeta(ctx context.Context, preferredAddonID *uuid.UUID, kind, externalID string) (*RemoteMeta, error) {
	if r.queries == nil {
		return nil, fmt.Errorf("store not configured")
	}
	addons, err := r.queries.ListEnabledAddons(ctx)
	if err != nil {
		return nil, err
	}
	return r.FetchMetaFromAddons(ctx, addons, preferredAddonID, kind, externalID)
}

func (r *Resolver) FetchMetaFromAddons(ctx context.Context, addons []gendb.Addon, preferredAddonID *uuid.UUID, kind, externalID string) (*RemoteMeta, error) {
	cacheKey := fmt.Sprintf("%s|%s", kind, externalID)
	if cached, ok := getCacheEntry(&r.mu, r.metaCache, cacheKey); ok {
		return cached, nil
	}

	ordered := make([]gendb.Addon, 0, len(addons))
	for _, a := range addons {
		if preferredAddonID != nil && a.ID == *preferredAddonID {
			ordered = append([]gendb.Addon{a}, ordered...)
		} else {
			ordered = append(ordered, a)
		}
	}

	for _, a := range ordered {
		m, err := ParseManifest(a.ManifestJson, a.ManifestUrl)
		if err != nil || !manifestHasResource(m, "meta") {
			continue
		}
		endpoint := fmt.Sprintf("%s/meta/%s/%s.json", addonBaseURL(a.ManifestUrl), kind, url.PathEscape(externalID))
		reqCtx, cancel := context.WithTimeout(ctx, r.addonTimeout)
		req, err := newAddonRequest(reqCtx, endpoint)
		if err != nil {
			cancel()
			continue
		}
		resp, err := r.httpClient.Do(req)
		if err != nil {
			cancel()
			continue
		}
		if resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			cancel()
			continue
		}
		var payload struct {
			Meta struct {
				ID          string   `json:"id"`
				Type        string   `json:"type"`
				Name        string   `json:"name"`
				Description string   `json:"description"`
				ReleaseInfo string   `json:"releaseInfo"`
				ImdbRating  any      `json:"imdbRating"`
				Runtime     string   `json:"runtime"`
				Genres      []string `json:"genres"`
				Poster      string   `json:"poster"`
				Background  string   `json:"background"`
				Cast        []string `json:"cast"`
				Director    []string `json:"director"`
				Videos      []struct {
					ID        string `json:"id"`
					Title     string `json:"title"`
					Name      string `json:"name"`
					Season    int32  `json:"season"`
					Episode   int32  `json:"episode"`
					Overview  string `json:"overview"`
					Thumbnail string `json:"thumbnail"`
				} `json:"videos"`
			} `json:"meta"`
		}
		decErr := json.NewDecoder(resp.Body).Decode(&payload)
		_ = resp.Body.Close()
		cancel()
		if decErr != nil || payload.Meta.Name == "" {
			continue
		}

		videos := make([]MetaVideo, 0, len(payload.Meta.Videos))
		for _, v := range payload.Meta.Videos {
			if v.Season <= 0 || v.Episode <= 0 {
				continue
			}
			videos = append(videos, MetaVideo{
				ID:       v.ID,
				Title:    firstNonEmpty(v.Title, v.Name, fmt.Sprintf("Episode %d", v.Episode)),
				Season:   v.Season,
				Episode:  v.Episode,
				Overview: v.Overview,
				StillURL: v.Thumbnail,
			})
		}
		genres := payload.Meta.Genres
		if genres == nil {
			genres = []string{}
		}
		result := &RemoteMeta{
			ID:          firstNonEmpty(payload.Meta.ID, externalID),
			Kind:        firstNonEmpty(payload.Meta.Type, kind),
			Title:       payload.Meta.Name,
			Overview:    payload.Meta.Description,
			ReleaseYear: parseYear(payload.Meta.ReleaseInfo),
			Rating:      parseFloatAny(payload.Meta.ImdbRating),
			RuntimeSecs: parseRuntimeSeconds(payload.Meta.Runtime),
			Genres:      genres,
			PosterURL:   payload.Meta.Poster,
			BackdropURL: payload.Meta.Background,
			ExternalIDs: parseExternalIDsFromStremioID(firstNonEmpty(payload.Meta.ID, externalID)),
			Cast:        payload.Meta.Cast,
			Director:    payload.Meta.Director,
			Videos:      videos,
		}
		setCacheEntry(&r.mu, r.metaCache, cacheKey, result, r.cacheTTL, 250)
		return result, nil
	}
	return nil, fmt.Errorf("no meta addon resolved %s/%s", kind, externalID)
}

// ResolveSubtitles queries enabled Stremio subtitles add-ons and signs proxy URLs.
func (r *Resolver) ResolveSubtitles(ctx context.Context, item gendb.MediaItem, episode *gendb.Episode) []RemoteSubtitle {
	if r.queries == nil {
		return nil
	}
	stremioID, hasID := externalIDForItem(item)
	if !hasID {
		return nil
	}
	stremioType := "movie"
	if item.Kind == "series" {
		stremioType = "series"
		if episode != nil {
			stremioID = fmt.Sprintf("%s:%d:%d", stremioID, episode.SeasonNumber, episode.EpisodeNumber)
		}
	}
	addons, err := r.queries.ListEnabledAddons(ctx)
	if err != nil {
		return nil
	}
	return r.ResolveSubtitlesFromAddons(ctx, addons, stremioType, stremioID)
}

func (r *Resolver) ResolveSubtitlesFromAddons(ctx context.Context, addons []gendb.Addon, stremioType, stremioID string) []RemoteSubtitle {
	var wg sync.WaitGroup
	var mu sync.Mutex
	var out []RemoteSubtitle

	for _, a := range addons {
		m, err := ParseManifest(a.ManifestJson, a.ManifestUrl)
		if err != nil || !manifestHasResource(m, "subtitles") {
			continue
		}
		wg.Add(1)
		go func(addon gendb.Addon) {
			defer wg.Done()
			cacheKey := fmt.Sprintf("%s|%s|%s", addon.ID.String(), stremioType, stremioID)
			if cached, ok := getCacheEntry(&r.mu, r.subCache, cacheKey); ok {
				mu.Lock()
				out = append(out, cached...)
				mu.Unlock()
				return
			}
			endpoint := fmt.Sprintf("%s/subtitles/%s/%s.json", addonBaseURL(addon.ManifestUrl), stremioType, stremioID)
			reqCtx, cancel := context.WithTimeout(ctx, r.addonTimeout)
			defer cancel()

			req, err := newAddonRequest(reqCtx, endpoint)
			if err != nil {
				return
			}
			resp, err := r.httpClient.Do(req)
			if err != nil {
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				return
			}
			var payload struct {
				Subtitles []struct {
					ID   string `json:"id"`
					URL  string `json:"url"`
					Lang string `json:"lang"`
				} `json:"subtitles"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
				return
			}
			fetched := make([]RemoteSubtitle, 0, len(payload.Subtitles))
			for i, s := range payload.Subtitles {
				if s.URL == "" {
					continue
				}
				subURL := s.URL
				codec := inferSubCodec(s.URL)
				if r.signer != nil {
					if tok, signErr := r.signer.Sign(stream.ProxyTokenPayload{
						Kind: "sub",
						URL:  s.URL,
					}, 6*time.Hour); signErr == nil {
						subURL = "/stream/sub-proxy/" + tok
					}
				}
				lang := firstNonEmpty(s.Lang, "und")
				fetched = append(fetched, RemoteSubtitle{
					Index:    1000 + i,
					Language: lang,
					Title:    fmt.Sprintf("%s · %s", addon.Name, strings.ToUpper(lang)),
					Codec:    codec,
					URL:      subURL,
				})
			}
			setCacheEntry(&r.mu, r.subCache, cacheKey, fetched, r.cacheTTL, 250)
			mu.Lock()
			out = append(out, fetched...)
			mu.Unlock()
		}(a)
	}
	wg.Wait()
	return out
}

func getCacheEntry[T any](mu *sync.RWMutex, store map[string]cacheEntry[T], key string) (T, bool) {
	mu.RLock()
	entry, ok := store[key]
	mu.RUnlock()
	if !ok || time.Now().After(entry.expiresAt) {
		var zero T
		return zero, false
	}
	return entry.val, true
}

func setCacheEntry[T any](mu *sync.RWMutex, store map[string]cacheEntry[T], key string, val T, ttl time.Duration, maxEntries int) {
	now := time.Now()
	mu.Lock()
	if len(store) >= maxEntries {
		for k, v := range store {
			if now.After(v.expiresAt) {
				delete(store, k)
			}
		}
		if len(store) >= maxEntries {
			for k := range store {
				delete(store, k)
				if len(store) < maxEntries*4/5 {
					break
				}
			}
		}
	}
	store[key] = cacheEntry[T]{val: val, expiresAt: now.Add(ttl)}
	mu.Unlock()
}

func scoreStream(origin, res, hdr string, bitrate int64, addonPriority int, cached bool) int32 {
	var score int32
	switch origin {
	case "local":
		score += 1000
	case "debrid":
		score += max(int32(250), int32(750-addonPriority))
	default:
		score += max(int32(100), int32(600-addonPriority))
	}
	if cached {
		score += 150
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

func inferContainer(rawURL, filename, title string) string {
	lower := strings.ToLower(rawURL + " " + filename + " " + title)
	switch {
	case strings.Contains(lower, ".mkv"):
		return "mkv"
	case strings.Contains(lower, ".mp4"):
		return "mp4"
	case strings.Contains(lower, ".webm"):
		return "webm"
	case strings.Contains(lower, ".m3u8"):
		return "hls"
	default:
		return ""
	}
}

func inferSubCodec(rawURL string) string {
	lower := strings.ToLower(rawURL)
	switch {
	case strings.Contains(lower, ".ass"):
		return "ass"
	case strings.Contains(lower, ".ssa"):
		return "ssa"
	case strings.Contains(lower, ".vtt"):
		return "webvtt"
	default:
		return "srt"
	}
}

func parseExternalIDsFromStremioID(id string) map[string]string {
	out := make(map[string]string)
	if strings.HasPrefix(id, "tt") {
		out["imdb"] = id
	} else if strings.HasPrefix(id, "tmdb:") {
		out["tmdb"] = strings.TrimPrefix(id, "tmdb:")
	}
	return out
}

var yearRe = regexp.MustCompile(`\b(19\d{2}|20\d{2})\b`)

func parseYear(s string) int32 {
	m := yearRe.FindString(s)
	if m == "" {
		return 0
	}
	y, err := strconv.Atoi(m)
	if err != nil {
		return 0
	}
	return int32(y)
}

var runtimeRe = regexp.MustCompile(`(\d+)\s*min`)

func parseRuntimeSeconds(s string) int32 {
	m := runtimeRe.FindStringSubmatch(strings.ToLower(s))
	if len(m) < 2 {
		return 0
	}
	mins, err := strconv.Atoi(m[1])
	if err != nil {
		return 0
	}
	return int32(mins * 60)
}

func parseFloatAny(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f
	default:
		return 0
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}
