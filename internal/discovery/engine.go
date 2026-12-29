package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	gendb "github.com/divyam234/aether/gen/db"
	"github.com/divyam234/aether/internal/catalogsync"
	"github.com/divyam234/aether/internal/debrid"
)

const (
	defaultCacheTTL       = 12 * time.Hour
	defaultForYouCacheTTL = 5 * time.Minute
	partialCacheBackoff   = 2 * time.Minute
)

type cacheEntry[T any] struct {
	value     T
	expiresAt time.Time
}

type localPresence struct {
	ID           uuid.UUID
	HasLocalFile bool
}

type tasteSeed struct {
	Title     string
	Kind      string
	TMDBID    string
	AniListID string
}

type SeedSignal struct {
	ID     uuid.UUID
	Weight float32
}

type SemanticPick struct {
	ID           uuid.UUID
	Score        float64
	MatchPercent int32
	SeedMediaID  *uuid.UUID
}

type SemanticRecommenderFunc func(ctx context.Context, posSeeds []SeedSignal, negIDs []uuid.UUID, exclude map[uuid.UUID]bool, limit int) []SemanticPick

type Engine struct {
	queries             *gendb.Queries
	cipher              *debrid.KeyCipher
	offline             bool
	cacheTTL            time.Duration
	semanticRecommender SemanticRecommenderFunc

	catalog *catalogsync.Syncer
	anilist *AniListClient

	mu           sync.RWMutex
	shelfCache   map[string]cacheEntry[[]Shelf]
	forYouCache  map[string]cacheEntry[*Shelf]
	calCache     map[string]cacheEntry[[]CalendarEntry]
	detailCache  map[string]cacheEntry[*ResolvedMetadata]
}

func NewEngine(queries *gendb.Queries, jwtSecret string) (*Engine, error) {
	cipher, err := debrid.NewKeyCipher(jwtSecret)
	if err != nil {
		return nil, err
	}
	httpClient := &http.Client{Timeout: 3500 * time.Millisecond}
	offline := strings.TrimSpace(os.Getenv("AETHER_OFFLINE_DISCOVERY")) == "1"
	return &Engine{
		queries:     queries,
		cipher:      cipher,
		offline:     offline,
		cacheTTL:    defaultCacheTTL,
		anilist:     NewAniListClient(httpClient),
		shelfCache:  make(map[string]cacheEntry[[]Shelf]),
		forYouCache: make(map[string]cacheEntry[*Shelf]),
		calCache:    make(map[string]cacheEntry[[]CalendarEntry]),
		detailCache: make(map[string]cacheEntry[*ResolvedMetadata]),
	}, nil
}

// SetCatalogSyncer wires the local Postgres catalog store used for shelves, search,
// recommendations, calendar, and metadata lookups without external TMDB API calls.
func (e *Engine) SetCatalogSyncer(s *catalogsync.Syncer) {
	e.mu.Lock()
	e.catalog = s
	e.mu.Unlock()
}

// WithEndpoints overrides upstream base URLs for deterministic testing.
func (e *Engine) WithEndpoints(anilistEndpoint string) *Engine {
	if anilistEndpoint != "" {
		e.anilist.endpoint = anilistEndpoint
	}
	return e
}

func (e *Engine) SetSemanticRecommender(fn SemanticRecommenderFunc) {
	e.mu.Lock()
	e.semanticRecommender = fn
	e.mu.Unlock()
}

func (e *Engine) InvalidateCache() {
	e.mu.Lock()
	e.shelfCache = make(map[string]cacheEntry[[]Shelf])
	e.forYouCache = make(map[string]cacheEntry[*Shelf])
	e.calCache = make(map[string]cacheEntry[[]CalendarEntry])
	e.detailCache = make(map[string]cacheEntry[*ResolvedMetadata])
	e.mu.Unlock()
}

// InvalidateForYouCache clears cached personalized "For You" shelves for a profile
// without flushing the shared 12-hour global catalog shelf cache.
func (e *Engine) InvalidateForYouCache(profileID uuid.UUID) {
	prefix := profileID.String() + "|"
	e.mu.Lock()
	for k := range e.forYouCache {
		if strings.HasPrefix(k, prefix) {
			delete(e.forYouCache, k)
		}
	}
	e.mu.Unlock()
}

type providerState struct {
	Config ProviderConfig
	APIKey string
}

func (e *Engine) loadProviderStates(ctx context.Context) map[string]providerState {
	rowsMap := make(map[string]gendb.DiscoveryProvider)
	if e.queries != nil {
		if rows, err := e.queries.ListDiscoveryProviders(ctx); err == nil {
			for _, r := range rows {
				rowsMap[r.Provider] = r
			}
		}
	}

	out := make(map[string]providerState, 1)
	row, hasRow := rowsMap[ProviderAniList]
	st := providerState{
		Config: ProviderConfig{
			Provider:    ProviderAniList,
			RequiresKey: false,
			Configured:  true,
			Enabled:     true,
		},
	}
	if hasRow {
		st.Config.Enabled = row.Enabled
		t := row.UpdatedAt.Time
		st.Config.UpdatedAt = &t
	}
	out[ProviderAniList] = st
	return out
}

func (e *Engine) ListProviders(ctx context.Context) []ProviderConfig {
	states := e.loadProviderStates(ctx)
	return []ProviderConfig{states[ProviderAniList].Config}
}

func (e *Engine) UpsertProvider(ctx context.Context, provider string, apiKey *string, enabled *bool) (ProviderConfig, error) {
	if !IsValidProvider(provider) {
		return ProviderConfig{}, fmt.Errorf("unsupported discovery provider %q", provider)
	}
	if e.queries == nil {
		return ProviderConfig{}, errors.New("database unavailable")
	}

	existingEnabled := provider == ProviderAniList
	if row, err := e.queries.GetDiscoveryProvider(ctx, provider); err == nil {
		existingEnabled = row.Enabled
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return ProviderConfig{}, err
	}

	var encKey []byte
	preview := ""
	nextEnabled := existingEnabled
	if apiKey != nil && strings.TrimSpace(*apiKey) != "" {
		rawKey := strings.TrimSpace(*apiKey)
		if provider != ProviderAniList {
			enc, err := e.cipher.Encrypt(rawKey)
			if err != nil {
				return ProviderConfig{}, err
			}
			encKey = enc
			preview = debrid.MaskKey(rawKey)
			nextEnabled = true
		}
	}
	if enabled != nil {
		nextEnabled = *enabled
	}

	if _, err := e.queries.UpsertDiscoveryProvider(ctx, gendb.UpsertDiscoveryProviderParams{
		Provider:        provider,
		ApiKeyEncrypted: encKey,
		KeyPreview:      preview,
		Enabled:         nextEnabled,
	}); err != nil {
		return ProviderConfig{}, err
	}

	e.InvalidateCache()
	states := e.loadProviderStates(ctx)
	return states[provider].Config, nil
}

func (e *Engine) TestProvider(ctx context.Context, provider string) (*TestResult, error) {
	if !IsValidProvider(provider) {
		return &TestResult{Ok: false, Status: "invalid_provider", Message: "unsupported provider"}, nil
	}
	return e.anilist.Test(ctx)
}

func (e *Engine) loadPresenceIndex(ctx context.Context) (byIMDB map[string]localPresence, byTMDB map[string]localPresence, byAniList map[string]localPresence) {
	byIMDB = make(map[string]localPresence)
	byTMDB = make(map[string]localPresence)
	byAniList = make(map[string]localPresence)
	if e.queries == nil {
		return
	}
	rows, err := e.queries.ListMediaExternalIDPresence(ctx)
	if err != nil {
		return
	}
	for _, r := range rows {
		var ext map[string]string
		_ = json.Unmarshal(r.ExternalIds, &ext)
		pres := localPresence{ID: r.ID, HasLocalFile: r.HasLocalFile}
		if v := strings.TrimSpace(ext["imdb"]); v != "" {
			byIMDB[v] = pres
		}
		if v := strings.TrimSpace(ext["tmdb"]); v != "" {
			byTMDB[r.Kind+":"+v] = pres
		}
		if v := strings.TrimSpace(ext["anilist"]); v != "" {
			byAniList[v] = pres
		}
	}
	return
}

func matchPresence(kind string, ext map[string]string, byIMDB, byTMDB, byAniList map[string]localPresence) (localPresence, bool) {
	if ext == nil {
		return localPresence{}, false
	}
	if v := strings.TrimSpace(ext["imdb"]); v != "" {
		if p, ok := byIMDB[v]; ok {
			return p, true
		}
	}
	if v := strings.TrimSpace(ext["tmdb"]); v != "" {
		if p, ok := byTMDB[kind+":"+v]; ok {
			return p, true
		}
	}
	if v := strings.TrimSpace(ext["anilist"]); v != "" {
		if p, ok := byAniList[v]; ok {
			return p, true
		}
	}
	return localPresence{}, false
}

func (e *Engine) hydrateShelves(ctx context.Context, shelves []Shelf) []Shelf {
	byIMDB, byTMDB, byAniList := e.loadPresenceIndex(ctx)
	out := make([]Shelf, 0, len(shelves))
	for _, sh := range shelves {
		items := make([]Item, 0, len(sh.Items))
		for _, it := range sh.Items {
			cp := it
			if pres, ok := matchPresence(cp.Kind, cp.ExternalIDs, byIMDB, byTMDB, byAniList); ok {
				id := pres.ID
				cp.LocalMediaID = &id
				cp.HasLocalFile = pres.HasLocalFile
			}
			items = append(items, cp)
		}
		sh.Items = items
		out = append(out, sh)
	}
	return out
}

func (e *Engine) Explore(ctx context.Context, profileID uuid.UUID, maxRatingRank int16, opts ExploreOptions) ([]Shelf, []ProviderConfig, error) {
	states := e.loadProviderStates(ctx)
	configs := []ProviderConfig{states[ProviderAniList].Config}

	var (
		forYou        *Shelf
		remoteShelves []Shelf
		wg            sync.WaitGroup
	)
	if e.queries != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			forYou = e.buildForYouShelf(ctx, profileID, maxRatingRank, states, opts)
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		remoteShelves = e.fetchRemoteShelves(ctx, states, opts)
	}()
	wg.Wait()

	shelves := make([]Shelf, 0, len(remoteShelves)+1)
	if forYou != nil {
		shelves = append(shelves, *forYou)
	}
	shelves = append(shelves, remoteShelves...)

	if opts.Provider != "" {
		filtered := make([]Shelf, 0, len(shelves))
		for _, sh := range shelves {
			if sh.Provider == opts.Provider {
				filtered = append(filtered, sh)
			}
		}
		shelves = filtered
	}

	shelves = e.hydrateShelves(ctx, shelves)
	return shelves, configs, nil
}

func (e *Engine) fetchRemoteShelves(ctx context.Context, states map[string]providerState, opts ExploreOptions) []Shelf {
	cacheKey := fmt.Sprintf("%s|%s|%s|%d|%d|%.1f|%s|%d|%s",
		opts.Provider, opts.Kind, strings.ToLower(opts.Genre),
		opts.YearMin, opts.YearMax, opts.MinRating,
		strings.ToUpper(opts.Season), opts.SeasonYear, strings.ToLower(opts.Sort))

	e.mu.RLock()
	cachedEnt, hasCached := e.shelfCache[cacheKey]
	e.mu.RUnlock()
	if hasCached && time.Now().Before(cachedEnt.expiresAt) {
		return cachedEnt.value
	}

	type shelfJob struct {
		order      int
		shelf      *Shelf
		failed     bool
		isExternal bool
	}
	type jobSpec struct {
		fn         func() (*Shelf, bool)
		isExternal bool
	}
	var jobs []jobSpec

	wantCatalog := (opts.Provider == "" || opts.Provider == ProviderCatalog) && e.catalog != nil
	wantAniList := !e.offline && (opts.Provider == "" || opts.Provider == ProviderAniList) && states[ProviderAniList].Config.Enabled

	effectiveSort := strings.ToLower(strings.TrimSpace(opts.Sort))
	hasSort := effectiveSort != "" && effectiveSort != "featured" && effectiveSort != "trending"
	hasFilters := opts.Genre != "" || opts.YearMin > 0 || opts.YearMax > 0 || opts.MinRating > 0 || hasSort

	if wantCatalog {
		if hasFilters {
			if opts.Kind == "" || opts.Kind == "movie" {
				jobs = append(jobs, jobSpec{fn: func() (*Shelf, bool) {
					catItems, err := e.catalog.DiscoverItems(ctx, catalogsync.DiscoverOptions{
						Kind:      "movie",
						Genre:     opts.Genre,
						YearMin:   opts.YearMin,
						YearMax:   opts.YearMax,
						MinRating: opts.MinRating,
						Sort:      opts.Sort,
						Limit:     24,
					})
					if err != nil {
						return nil, true
					}
					if len(catItems) == 0 {
						return nil, false
					}
					items := make([]Item, 0, len(catItems))
					for _, ci := range catItems {
						items = append(items, catalogItemToDiscoveryItem(ci, ""))
					}
					return &Shelf{ID: "catalog-movies", Title: "Discover Movies", Subtitle: "Filtered from local catalog", Provider: ProviderCatalog, Kind: "movie", Items: items}, false
				}})
			}
			if opts.Kind == "" || opts.Kind == "series" {
				jobs = append(jobs, jobSpec{fn: func() (*Shelf, bool) {
					catItems, err := e.catalog.DiscoverItems(ctx, catalogsync.DiscoverOptions{
						Kind:      "series",
						Genre:     opts.Genre,
						YearMin:   opts.YearMin,
						YearMax:   opts.YearMax,
						MinRating: opts.MinRating,
						Sort:      opts.Sort,
						Limit:     24,
					})
					if err != nil {
						return nil, true
					}
					if len(catItems) == 0 {
						return nil, false
					}
					items := make([]Item, 0, len(catItems))
					for _, ci := range catItems {
						items = append(items, catalogItemToDiscoveryItem(ci, ""))
					}
					return &Shelf{ID: "catalog-series", Title: "Discover Series", Subtitle: "Filtered from local catalog", Provider: ProviderCatalog, Kind: "series", Items: items}, false
				}})
			}
		} else {
			type catalogShelfDef struct {
				key      string
				id       string
				title    string
				subtitle string
				kind     string
			}
			shelfDefs := []catalogShelfDef{
				{key: "trending:movie", id: "catalog-movies", title: "Trending Movies", subtitle: "Popular worldwide this week from local catalog", kind: "movie"},
				{key: "trending:series", id: "catalog-series", title: "Trending Series", subtitle: "Popular TV this week from local catalog", kind: "series"},
				{key: "trending:movie:day", id: "catalog-trending-movie-day", title: "Trending Movies Today", subtitle: "Rising movies today from local catalog", kind: "movie"},
				{key: "trending:series:day", id: "catalog-trending-series-day", title: "Trending Series Today", subtitle: "Rising TV shows today from local catalog", kind: "series"},
				{key: "popular:movie", id: "catalog-popular-movie", title: "Popular Movies", subtitle: "Most popular movies from local catalog", kind: "movie"},
				{key: "popular:series", id: "catalog-popular-series", title: "Popular Series", subtitle: "Most popular TV shows from local catalog", kind: "series"},
				{key: "now_playing:movie", id: "catalog-now-playing-movie", title: "Now Playing in Theaters", subtitle: "Recent theatrical releases from local catalog", kind: "movie"},
				{key: "upcoming:movie", id: "catalog-upcoming-movie", title: "Upcoming Movies", subtitle: "Arriving soon in theaters from local catalog", kind: "movie"},
				{key: "on_the_air:series", id: "catalog-on-the-air-series", title: "On The Air", subtitle: "Currently airing series from local catalog", kind: "series"},
				{key: "airing_today:series", id: "catalog-airing-today-series", title: "Airing Today", subtitle: "Series with episodes airing today", kind: "series"},
			}
			for _, def := range shelfDefs {
				if opts.Kind != "" && opts.Kind != def.kind {
					continue
				}
				d := def
				jobs = append(jobs, jobSpec{fn: func() (*Shelf, bool) {
					catItems, err := e.catalog.ListShelfTop(ctx, d.key, 60)
					if err != nil {
						return nil, true
					}
					if len(catItems) == 0 {
						return nil, false
					}
					items := make([]Item, 0, len(catItems))
					for _, ci := range catItems {
						items = append(items, catalogItemToDiscoveryItem(ci, ""))
					}
					return &Shelf{ID: d.id, Title: d.title, Subtitle: d.subtitle, Provider: ProviderCatalog, Kind: d.kind, Items: items}, false
				}})
			}
		}
	}

	if wantAniList && opts.Kind != "movie" {
		season := strings.ToUpper(strings.TrimSpace(opts.Season))
		year := int(opts.SeasonYear)
		if season == "" || year <= 0 {
			season, year = CurrentAnimeSeason(time.Now())
		}
		titleSeason := strings.ToUpper(season[:1]) + strings.ToLower(season[1:])
		jobs = append(jobs, jobSpec{isExternal: true, fn: func() (*Shelf, bool) {
			items, err := e.anilist.Seasonal(ctx, season, year, opts.Genre, opts.MinRating, opts.Sort)
			if err != nil {
				return nil, true
			}
			if len(items) == 0 {
				return nil, false
			}
			return &Shelf{
				ID:       "anilist-seasonal",
				Title:    fmt.Sprintf("Seasonal Anime · %s %d", titleSeason, year),
				Subtitle: "Curated live from AniList",
				Provider: ProviderAniList,
				Kind:     "series",
				Items:    items,
			}, false
		}})
		jobs = append(jobs, jobSpec{isExternal: true, fn: func() (*Shelf, bool) {
			items, err := e.anilist.Trending(ctx, opts.Genre, opts.MinRating)
			if err != nil {
				return nil, true
			}
			if len(items) == 0 {
				return nil, false
			}
			return &Shelf{
				ID:       "anilist-trending",
				Title:    "Trending Anime",
				Subtitle: "Top-moving anime on AniList",
				Provider: ProviderAniList,
				Kind:     "series",
				Items:    items,
			}, false
		}})
	}

	if len(jobs) == 0 {
		return nil
	}

	results := make([]shelfJob, len(jobs))
	var wg sync.WaitGroup
	for idx, spec := range jobs {
		wg.Add(1)
		go func(i int, sp jobSpec) {
			defer wg.Done()
			sh, failed := sp.fn()
			results[i] = shelfJob{order: i, shelf: sh, failed: failed, isExternal: sp.isExternal}
		}(idx, spec)
	}
	wg.Wait()

	sort.Slice(results, func(i, j int) bool { return results[i].order < results[j].order })
	out := make([]Shelf, 0, len(results))
	catalogFailed := false
	externalFailed := false
	for _, r := range results {
		if r.failed {
			if r.isExternal {
				externalFailed = true
			} else {
				catalogFailed = true
			}
		}
		if r.shelf != nil {
			out = append(out, *r.shelf)
		}
	}

	if ctx.Err() != nil || len(out) == 0 {
		if hasCached && len(cachedEnt.value) > 0 {
			return cachedEnt.value
		}
		return out
	}
	if catalogFailed || externalFailed {
		if hasCached && len(cachedEnt.value) > len(out) {
			return cachedEnt.value
		}
		if !catalogFailed && externalFailed {
			// Local catalog shelves succeeded while external AniList failed:
			// cache with a short backoff so repeated calls stay fast while AniList recovers.
			e.mu.Lock()
			e.shelfCache[cacheKey] = cacheEntry[[]Shelf]{value: out, expiresAt: time.Now().Add(partialCacheBackoff)}
			e.mu.Unlock()
		}
		return out
	}

	e.mu.Lock()
	e.shelfCache[cacheKey] = cacheEntry[[]Shelf]{value: out, expiresAt: time.Now().Add(e.cacheTTL)}
	e.mu.Unlock()
	return out
}

func (e *Engine) buildForYouShelf(ctx context.Context, profileID uuid.UUID, maxRatingRank int16, states map[string]providerState, opts ExploreOptions) *Shelf {
	if opts.Provider != "" {
		return nil
	}
	cacheKey := fmt.Sprintf("%s|%s|%.1f|%d", profileID.String(), opts.Kind, opts.MinRating, maxRatingRank)
	e.mu.RLock()
	cachedEnt, hasCached := e.forYouCache[cacheKey]
	e.mu.RUnlock()
	if hasCached && time.Now().Before(cachedEnt.expiresAt) {
		return cachedEnt.value
	}

	res := e.computeForYouShelf(ctx, profileID, maxRatingRank, states, opts)
	if ctx.Err() == nil {
		e.mu.Lock()
		e.forYouCache[cacheKey] = cacheEntry[*Shelf]{value: res, expiresAt: time.Now().Add(defaultForYouCacheTTL)}
		e.mu.Unlock()
	}
	return res
}

func (e *Engine) computeForYouShelf(ctx context.Context, profileID uuid.UUID, maxRatingRank int16, states map[string]providerState, opts ExploreOptions) *Shelf {
	// Catalog-first personalized recommendations directly from catalog_items 768-D embeddings
	// using catalog_playback_progress, catalog_collection_items, and catalog_profile_feedback.
	if e.catalog != nil {
		if recs, err := e.catalog.RecommendForProfile(ctx, profileID.String(), opts.Kind, 24); err == nil && len(recs) > 0 {
			items := make([]Item, 0, len(recs))
			for _, ci := range recs {
				items = append(items, catalogItemToDiscoveryItem(ci, "Picked for you"))
			}
			return &Shelf{
				ID:       "for-you",
				Title:    "For You",
				Subtitle: "Personalized from your watch history, watchlist, and likes",
				Provider: "for-you",
				Kind:     opts.Kind,
				Items:    items,
			}
		}
	}
	signals, err := e.queries.ListProfileTasteSignals(ctx, gendb.ListProfileTasteSignalsParams{
		ProfileID:         profileID,
		ContentRatingRank: maxRatingRank,
	})
	if err != nil || len(signals) == 0 {
		return nil
	}

	now := time.Now().UTC()
	genreWeights := make(map[string]float64)
	studioWeights := make(map[string]float64)
	seenLocal := make(map[uuid.UUID]bool)
	seenExternal := make(map[string]bool)
	seedTitles := make(map[uuid.UUID]string, len(signals))

	type weightedSeed struct {
		sig    gendb.ListProfileTasteSignalsRow
		weight float64
		ext    map[string]string
	}
	var posWeighted []weightedSeed
	var negLocalIDs []uuid.UUID

	for _, sig := range signals {
		seedTitles[sig.ID] = sig.Title

		var ext map[string]string
		_ = json.Unmarshal(sig.ExternalIds, &ext)
		if id := ext["imdb"]; id != "" {
			seenExternal["imdb:"+id] = true
		}
		if id := ext["tmdb"]; id != "" {
			seenExternal["tmdb:"+sig.Kind+":"+id] = true
		}
		if id := ext["anilist"]; id != "" {
			seenExternal["anilist:"+id] = true
		}

		ageDays := 0.0
		if sig.LastInteractedAt.Valid {
			if d := now.Sub(sig.LastInteractedAt.Time).Hours() / 24.0; d > 0 {
				ageDays = d
			}
		}

		// Negative feedback classification: explicit dislike/dismiss OR early abandon (<15% watched & untouched >=14d).
		isExplicitNeg := sig.Feedback == "disliked" || sig.Feedback == "dismissed"
		isEarlyAbandon := sig.IsStarted && !sig.IsCompleted && !sig.InCollection &&
			sig.Feedback != "liked" &&
			sig.CompletionRatio > 0 && sig.CompletionRatio < 0.15 &&
			ageDays >= 14.0
		if isExplicitNeg || isEarlyAbandon {
			seenLocal[sig.ID] = true
			negLocalIDs = append(negLocalIDs, sig.ID)
			continue
		}

		// Multi-horizon exponential time decay:
		// core (120d half-life with 0.2 floor) + fresh session boost (14d half-life).
		coreDecay := 0.2 + 0.8*math.Pow(2.0, -ageDays/120.0)
		freshBoost := 0.45 * math.Pow(2.0, -ageDays/14.0)

		base := 1.0
		switch {
		case sig.Feedback == "liked":
			base = 3.5
		case sig.IsCompleted || sig.CompletionRatio >= 0.80:
			base = 3.0
			if sig.PlayCount > 1 {
				rewatch := 0.5 * float64(sig.PlayCount-1)
				if rewatch > 1.5 {
					rewatch = 1.5
				}
				base += rewatch
			}
			seenLocal[sig.ID] = true
		case sig.IsStarted:
			ratio := sig.CompletionRatio
			if ratio < 0 {
				ratio = 0
			} else if ratio > 1 {
				ratio = 1
			}
			base = 1.0 + 1.5*ratio
		}
		if sig.InCollection {
			base += 2.2
		}

		weight := base * (coreDecay + freshBoost)
		for _, g := range sig.Genres {
			genreWeights[g] += weight
		}
		for _, st := range sig.Studios {
			studioWeights[st] += weight * 0.6
		}
		posWeighted = append(posWeighted, weightedSeed{sig: sig, weight: weight, ext: ext})
	}

	if len(posWeighted) == 0 {
		return nil
	}
	sort.Slice(posWeighted, func(i, j int) bool { return posWeighted[i].weight > posWeighted[j].weight })

	var tmdbSeeds []tasteSeed
	var aniSeeds []tasteSeed
	posSeedSignals := make([]SeedSignal, 0, len(posWeighted))
	excludeForSem := make(map[uuid.UUID]bool, len(posWeighted)+len(negLocalIDs))
	for _, id := range negLocalIDs {
		excludeForSem[id] = true
	}
	for _, ws := range posWeighted {
		excludeForSem[ws.sig.ID] = true
		if len(posSeedSignals) < 24 {
			posSeedSignals = append(posSeedSignals, SeedSignal{
				ID:     ws.sig.ID,
				Weight: float32(ws.weight),
			})
		}
		if id := ws.ext["tmdb"]; id != "" && len(tmdbSeeds) < 2 {
			tmdbSeeds = append(tmdbSeeds, tasteSeed{Title: ws.sig.Title, Kind: ws.sig.Kind, TMDBID: id})
		}
		if id := ws.ext["anilist"]; id != "" && len(aniSeeds) < 1 {
			aniSeeds = append(aniSeeds, tasteSeed{Title: ws.sig.Title, Kind: ws.sig.Kind, AniListID: id})
		}
	}

	topGenres := topWeightedKeys(genreWeights, 2)

	// Unified RRF candidate accumulator across all retrieval arms (k = 60).
	const rrfK = 60.0
	type fusedCandidate struct {
		item       Item
		rrfScore   float64
		bestArmPri int
	}
	fused := make(map[string]*fusedCandidate)

	addArmList := func(items []Item, armWeight float64, armPri int) {
		armSeen := make(map[string]bool, len(items))
		rank := 0
		for _, it := range items {
			if opts.Kind != "" && it.Kind != opts.Kind {
				continue
			}
			if opts.MinRating > 0 && it.Rating < opts.MinRating {
				continue
			}
			k := canonicalItemKey(it.Kind, it.ExternalIDs, it.ID)
			if seenExternal[k] || armSeen[k] {
				continue
			}
			armSeen[k] = true
			contrib := armWeight / (rrfK + float64(rank+1))
			rank++
			if existing, ok := fused[k]; ok {
				existing.rrfScore += contrib
				if armPri > existing.bestArmPri {
					existing.item = it
					existing.bestArmPri = armPri
				}
			} else {
				fused[k] = &fusedCandidate{
					item:       it,
					rrfScore:   contrib,
					bestArmPri: armPri,
				}
			}
		}
	}

	// 1. Local Postgres catalog vector recommendations from top weighted seeds + remote AniList arm.
	if e.catalog != nil && len(tmdbSeeds) > 0 {
		var catRecs []Item
		for _, seed := range tmdbSeeds {
			recs, rErr := e.catalog.RecommendByTMDBID(ctx, seed.Kind, seed.TMDBID, 20)
			if rErr != nil {
				continue
			}
			for _, ci := range recs {
				catRecs = append(catRecs, catalogItemToDiscoveryItem(ci, "Because you watched "+seed.Title))
			}
		}
		addArmList(catRecs, 1.15, 2)
	}
	if !e.offline {
		if states[ProviderAniList].Config.Enabled {
			var aniItems []Item
			for _, seed := range aniSeeds {
				recs, rErr := e.anilist.Recommendations(ctx, seed.AniListID)
				if rErr != nil {
					continue
				}
				for _, r := range recs {
					r.Reason = "Because you watched " + seed.Title
					aniItems = append(aniItems, r)
				}
			}
			addArmList(aniItems, 1.10, 2)
		}
	}

	// 2. Local multi-medoid VectorChord semantic arm with negative steering & MMR.
	e.mu.RLock()
	semRec := e.semanticRecommender
	e.mu.RUnlock()
	if semRec != nil && len(posSeedSignals) > 0 {
		if picks := semRec(ctx, posSeedSignals, negLocalIDs, excludeForSem, 20); len(picks) > 0 {
			pickIDs := make([]uuid.UUID, len(picks))
			for i, p := range picks {
				pickIDs[i] = p.ID
			}
			if rows, rErr := e.queries.GetMediaItemsByIDs(ctx, gendb.GetMediaItemsByIDsParams{
				Ids:           pickIDs,
				MaxRatingRank: maxRatingRank,
			}); rErr == nil && len(rows) > 0 {
				rowMap := make(map[uuid.UUID]gendb.MediaItem, len(rows))
				for _, r := range rows {
					rowMap[r.ID] = r
				}
				var semItems []Item
				for _, p := range picks {
					m, ok := rowMap[p.ID]
					if !ok || seenLocal[m.ID] {
						continue
					}
					var ext map[string]string
					_ = json.Unmarshal(m.ExternalIds, &ext)
					if ext == nil {
						ext = make(map[string]string)
					}
					id := m.ID
					var poster, backdrop string
					if m.PosterKey.Valid {
						poster = assetRef(m.PosterKey.String)
					}
					if m.BackdropKey.Valid {
						backdrop = assetRef(m.BackdropKey.String)
					}
					reason := fmt.Sprintf("Matches your vibe · %d%%", p.MatchPercent)
					if p.SeedMediaID != nil {
						if seedTitle := seedTitles[*p.SeedMediaID]; seedTitle != "" {
							reason = fmt.Sprintf("Because you watched %s · %d%%", seedTitle, p.MatchPercent)
						}
					}
					semItems = append(semItems, Item{
						ID:             "semantic:" + id.String(),
						Kind:           m.Kind,
						Title:          m.Title,
						Overview:       m.Overview.String,
						ReleaseYear:    m.ReleaseYear.Int32,
						Rating:         m.Rating.Float64,
						Genres:         m.Genres,
						PosterURL:      poster,
						BackdropURL:    backdrop,
						ExternalIDs:    ext,
						SourceProvider: "ai",
						SourceName:     "For You",
						LocalMediaID:   &id,
						Reason:         reason,
					})
				}
				addArmList(semItems, 1.25, 3)
			}
		}
	}

	// 3. Local unwatched genre/studio affinity arm.
	if topRated, tErr := e.queries.ListTopRatedMedia(ctx, gendb.ListTopRatedMediaParams{
		Limit:         48,
		MaxRatingRank: maxRatingRank,
	}); tErr == nil {
		type scoredLocal struct {
			item  gendb.MediaItem
			score float64
			match []string
		}
		var scored []scoredLocal
		for _, m := range topRated {
			if seenLocal[m.ID] {
				continue
			}
			var sc float64
			var matched []string
			for _, g := range m.Genres {
				if w := genreWeights[g]; w > 0 {
					sc += w
					if len(matched) < 2 {
						matched = append(matched, g)
					}
				}
			}
			for _, st := range m.Studios {
				sc += studioWeights[st]
			}
			if m.Rating.Valid && m.Rating.Float64 > 0 {
				sc += bayesianRatingPrior(m.Rating.Float64) * 0.25
			}
			if sc > 0 && len(matched) > 0 {
				scored = append(scored, scoredLocal{item: m, score: sc, match: matched})
			}
		}
		sort.Slice(scored, func(i, j int) bool { return scored[i].score > scored[j].score })
		localItems := make([]Item, 0, len(scored))
		for _, s := range scored {
			var ext map[string]string
			_ = json.Unmarshal(s.item.ExternalIds, &ext)
			if ext == nil {
				ext = make(map[string]string)
			}
			id := s.item.ID
			var poster, backdrop string
			if s.item.PosterKey.Valid {
				poster = assetRef(s.item.PosterKey.String)
			}
			if s.item.BackdropKey.Valid {
				backdrop = assetRef(s.item.BackdropKey.String)
			}
			localItems = append(localItems, Item{
				ID:             "local:" + id.String(),
				Kind:           s.item.Kind,
				Title:          s.item.Title,
				Overview:       s.item.Overview.String,
				ReleaseYear:    s.item.ReleaseYear.Int32,
				Rating:         s.item.Rating.Float64,
				Genres:         s.item.Genres,
				PosterURL:      poster,
				BackdropURL:    backdrop,
				ExternalIDs:    ext,
				SourceProvider: "local",
				SourceName:     "For You",
				LocalMediaID:   &id,
				Reason:         "Matches your top genres: " + strings.Join(s.match, ", "),
			})
		}
		addArmList(localItems, 0.85, 1)
	}

	if len(fused) == 0 {
		return nil
	}

	// Score with RRF + IMDb Bayesian rating shrinkage prior.
	pool := make([]rankedItem, 0, len(fused))
	for _, fc := range fused {
		score := fc.rrfScore
		if fc.item.Rating > 0 {
			score += 0.0015 * (bayesianRatingPrior(fc.item.Rating) - 6.8)
		}
		pool = append(pool, rankedItem{item: fc.item, score: score})
	}
	sort.Slice(pool, func(i, j int) bool {
		if pool[i].score != pool[j].score {
			return pool[i].score > pool[j].score
		}
		return pool[i].item.Title < pool[j].item.Title
	})

	// Calibrated & franchise-capped reranking (Steck KL-inspired genre balance + max 1 per franchise).
	candidates := rerankCalibratedShelf(pool, genreWeights, 18)
	if len(candidates) == 0 {
		return nil
	}

	subtitle := "Blended from your watch history & watchlist"
	if len(topGenres) > 0 {
		subtitle = "Tuned for " + strings.Join(topGenres, " · ")
	}
	return &Shelf{
		ID:       "for-you",
		Title:    "For You",
		Subtitle: subtitle,
		Provider: "for-you",
		Kind:     "mixed",
		Items:    candidates,
	}
}

type rankedItem struct {
	item  Item
	score float64
}

// bayesianRatingPrior shrinks a 0..10 rating toward a 6.8 global mean so
// low-sample outliers cannot dominate high-relevance recommendations.
func bayesianRatingPrior(rating float64) float64 {
	const v = 10.0
	const m = 5.0
	const c = 6.8
	return (v/(v+m))*rating + (m/(v+m))*c
}

// franchiseKey normalizes a title to its franchise stem to prevent stacking sequels/spin-offs.
func franchiseKey(title string) string {
	s := strings.ToLower(strings.TrimSpace(title))
	if idx := strings.IndexAny(s, ":-("); idx > 2 {
		s = strings.TrimSpace(s[:idx])
	}
	fields := strings.Fields(s)
	for len(fields) > 1 {
		last := fields[len(fields)-1]
		switch last {
		case "2", "3", "4", "5", "6", "7", "8", "9", "ii", "iii", "iv", "v", "vi", "part", "chapter", "season":
			fields = fields[:len(fields)-1]
		default:
			return strings.Join(fields, " ")
		}
	}
	return strings.Join(fields, " ")
}

// rerankCalibratedShelf greedily selects up to limit items balancing relevance
// with Steck-style genre calibration against the user's target genre distribution
// while enforcing a max-1-per-franchise cap.
func rerankCalibratedShelf(pool []rankedItem, genreWeights map[string]float64, limit int) []Item {
	if len(pool) == 0 || limit <= 0 {
		return nil
	}
	// Target genre distribution p(g).
	var totalGW float64
	for _, w := range genreWeights {
		if w > 0 {
			totalGW += w
		}
	}
	targetP := make(map[string]float64, len(genreWeights))
	if totalGW > 0 {
		for g, w := range genreWeights {
			if w > 0 {
				targetP[g] = w / totalGW
			}
		}
	}

	maxScore := pool[0].score
	if maxScore <= 0 {
		maxScore = 1.0
	}

	used := make([]bool, len(pool))
	usedFranchise := make(map[string]bool)
	selected := make([]Item, 0, limit)
	genreCounts := make(map[string]float64)
	totalGenreTags := 0.0

	const calibAlpha = 0.25

	for len(selected) < limit {
		bestIdx := -1
		bestObj := -math.MaxFloat64
		for i, cand := range pool {
			if used[i] {
				continue
			}
			fk := franchiseKey(cand.item.Title)
			if fk != "" && usedFranchise[fk] {
				continue
			}
			normRel := cand.score / maxScore
			if len(selected) == 0 || len(targetP) == 0 || len(cand.item.Genres) == 0 {
				// Pin slot 1 to top relevance; fall back to pure relevance if no genre target.
				if normRel > bestObj {
					bestObj = normRel
					bestIdx = i
				}
				continue
			}
			// Compute calibration gain: reward underrepresented target genres, damp oversaturated ones.
			var deficitSum float64
			for _, g := range cand.item.Genres {
				p := targetP[g]
				q := 0.0
				if totalGenreTags > 0 {
					q = genreCounts[g] / totalGenreTags
				}
				deficitSum += (p - q)
			}
			avgDeficit := deficitSum / float64(len(cand.item.Genres))
			obj := (1.0-calibAlpha)*normRel + calibAlpha*avgDeficit
			if obj > bestObj {
				bestObj = obj
				bestIdx = i
			}
		}
		if bestIdx < 0 {
			break
		}
		used[bestIdx] = true
		chosen := pool[bestIdx].item
		if fk := franchiseKey(chosen.Title); fk != "" {
			usedFranchise[fk] = true
		}
		for _, g := range chosen.Genres {
			genreCounts[g]++
			totalGenreTags++
		}
		selected = append(selected, chosen)
	}
	return selected
}

func topWeightedKeys(weights map[string]float64, limit int) []string {
	type kv struct {
		k string
		v float64
	}
	var pairs []kv
	for k, v := range weights {
		pairs = append(pairs, kv{k: k, v: v})
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].v != pairs[j].v {
			return pairs[i].v > pairs[j].v
		}
		return pairs[i].k < pairs[j].k
	})
	out := make([]string, 0, limit)
	for i := 0; i < len(pairs) && i < limit; i++ {
		out = append(out, pairs[i].k)
	}
	return out
}

func assetRef(key string) string {
	if key == "" {
		return ""
	}
	if strings.HasPrefix(key, "http://") || strings.HasPrefix(key, "https://") {
		return key
	}
	return "/stream/assets/" + key
}

func (e *Engine) ReleaseCalendar(ctx context.Context, profileID uuid.UUID, maxRatingRank int16, days int, kindFilter string, trackedOnly bool) ([]CalendarEntry, error) {
	if days <= 0 {
		days = 14
	}
	if days > 30 {
		days = 30
	}

	states := e.loadProviderStates(ctx)
	var rawEntries []CalendarEntry
	if e.catalog != nil {
		now := time.Now().UTC()
		startDate := now.Format("2006-01-02")
		endDate := now.AddDate(0, 0, days).Format("2006-01-02")
		if slots, err := e.catalog.ListCalendar(ctx, startDate, endDate); err == nil {
			for _, slot := range slots {
				ext := map[string]string{}
				if parts := strings.Split(slot.ID, ":"); len(parts) == 3 && parts[0] == "tmdb" {
					ext["tmdb"] = parts[2]
				}
				rawEntries = append(rawEntries, CalendarEntry{
					ID:             slot.ID,
					Kind:           slot.Kind,
					Title:          slot.Title,
					AirDate:        slot.ReleaseDate,
					PosterURL:      catalogsync.ImageURL("w500", slot.Poster),
					ExternalIDs:    ext,
					SourceProvider: ProviderCatalog,
					SourceName:     "Catalog",
				})
			}
		}
	}
	if !e.offline {
		cacheKey := fmt.Sprintf("cal:%d", days)
		e.mu.RLock()
		ent, ok := e.calCache[cacheKey]
		e.mu.RUnlock()
		if ok && time.Now().Before(ent.expiresAt) {
			rawEntries = append(rawEntries, ent.value...)
		} else if states[ProviderAniList].Config.Enabled {
			if items, err := e.anilist.AiringSchedule(ctx, time.Now(), days); err == nil && ctx.Err() == nil && len(items) > 0 {
				e.mu.Lock()
				e.calCache[cacheKey] = cacheEntry[[]CalendarEntry]{value: items, expiresAt: time.Now().Add(e.cacheTTL)}
				e.mu.Unlock()
				rawEntries = append(rawEntries, items...)
			} else if ok && len(ent.value) > 0 {
				rawEntries = append(rawEntries, ent.value...)
			}
		}
	}

	byIMDB, byTMDB, byAniList := e.loadPresenceIndex(ctx)
	trackedExt := make(map[string]bool)
	if e.queries != nil {
		if signals, err := e.queries.ListProfileTasteSignals(ctx, gendb.ListProfileTasteSignalsParams{
			ProfileID:         profileID,
			ContentRatingRank: maxRatingRank,
		}); err == nil {
			for _, s := range signals {
				var ext map[string]string
				_ = json.Unmarshal(s.ExternalIds, &ext)
				for k, v := range ext {
					if v != "" {
						trackedExt[k+":"+v] = true
					}
				}
			}
		}
	}

	seen := make(map[string]bool)
	out := make([]CalendarEntry, 0, len(rawEntries))
	for _, entry := range rawEntries {
		if kindFilter != "" && entry.Kind != kindFilter {
			continue
		}
		cp := entry
		if pres, ok := matchPresence(cp.Kind, cp.ExternalIDs, byIMDB, byTMDB, byAniList); ok {
			id := pres.ID
			cp.LocalMediaID = &id
			cp.HasLocalFile = pres.HasLocalFile
			cp.InLibrary = true
		}
		for k, v := range cp.ExternalIDs {
			if trackedExt[k+":"+v] {
				cp.InLibrary = true
			}
		}
		if trackedOnly && !cp.InLibrary {
			continue
		}
		dedupKey := canonicalItemKey(cp.Kind, cp.ExternalIDs, cp.ID) + ":" + cp.AirDate + ":" + cp.EpisodeLabel
		if seen[dedupKey] {
			continue
		}
		seen[dedupKey] = true
		out = append(out, cp)
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].AirDate != out[j].AirDate {
			return out[i].AirDate < out[j].AirDate
		}
		if out[i].AirTimestamp != nil && out[j].AirTimestamp != nil {
			return out[i].AirTimestamp.Before(*out[j].AirTimestamp)
		}
		return out[i].Title < out[j].Title
	})
	return out, nil
}

func (e *Engine) ResolveMetadata(ctx context.Context, kind string, extIDs map[string]string) (*ResolvedMetadata, error) {
	if extIDs == nil {
		return nil, nil
	}

	if tmdbID := strings.TrimSpace(extIDs["tmdb"]); tmdbID != "" && e.catalog != nil {
		if item, err := e.catalog.LookupByTMDBID(ctx, kind, tmdbID); err == nil && item != nil {
			return catalogItemToResolvedMetadata(*item), nil
		}
	}

	if e.offline {
		return nil, nil
	}
	states := e.loadProviderStates(ctx)

	if aniID := strings.TrimSpace(extIDs["anilist"]); aniID != "" && states[ProviderAniList].Config.Enabled {
		ck := "anilist:" + aniID
		e.mu.RLock()
		if ent, ok := e.detailCache[ck]; ok && time.Now().Before(ent.expiresAt) {
			e.mu.RUnlock()
			return ent.value, nil
		}
		e.mu.RUnlock()
		if meta, err := e.anilist.FetchDetail(ctx, aniID); err == nil && meta != nil {
			e.mu.Lock()
			e.detailCache[ck] = cacheEntry[*ResolvedMetadata]{value: meta, expiresAt: time.Now().Add(e.cacheTTL)}
			e.mu.Unlock()
			return meta, nil
		}
	}

	return nil, nil
}


func catalogItemToDiscoveryItem(ci catalogsync.CatalogItem, reason string) Item {
	return Item{
		ID:             ci.ID,
		Kind:           ci.Kind,
		Title:          ci.Title,
		Overview:       ci.Overview,
		ReleaseYear:    ci.ReleaseYear(),
		Rating:         ci.VoteAverage,
		Genres:         ci.GenreNames(),
		PosterURL:      ci.PosterURL(),
		BackdropURL:    ci.BackdropURL(),
		ExternalIDs:    ci.ExternalIDsMap(),
		SourceProvider: ProviderCatalog,
		SourceName:     "Catalog",
		Reason:         reason,
	}
}

func catalogItemToResolvedMetadata(ci catalogsync.CatalogItem) *ResolvedMetadata {
	runtimeSecs := ci.Runtime * 60
	if runtimeSecs == 0 && len(ci.EpisodeRunTime) > 0 {
		runtimeSecs = ci.EpisodeRunTime[0] * 60
	}

	var credits []ResolvedCredit
	if ci.Credits != nil {
		for i, c := range ci.Credits.Cast {
			if i >= 12 {
				break
			}
			if strings.TrimSpace(c.Name) == "" {
				continue
			}
			credits = append(credits, ResolvedCredit{
				Name:          c.Name,
				Role:          "actor",
				CharacterName: c.Character,
				ProfileURL:    catalogsync.ImageURL("w185", c.ProfilePath),
				Order:         int32(i),
			})
		}
		crewOrder := int32(100)
		seenCrew := make(map[string]bool)
		for _, c := range ci.Credits.Crew {
			if strings.TrimSpace(c.Name) == "" {
				continue
			}
			switch c.Job {
			case "Director":
				seenCrew[strings.ToLower(strings.TrimSpace(c.Name))] = true
				credits = append(credits, ResolvedCredit{
					Name:       c.Name,
					Role:       "director",
					ProfileURL: catalogsync.ImageURL("w185", c.ProfilePath),
					Order:      crewOrder,
				})
				crewOrder++
			case "Writer", "Screenplay":
				seenCrew[strings.ToLower(strings.TrimSpace(c.Name))] = true
				credits = append(credits, ResolvedCredit{
					Name:       c.Name,
					Role:       "writer",
					ProfileURL: catalogsync.ImageURL("w185", c.ProfilePath),
					Order:      crewOrder,
				})
				crewOrder++
			}
		}
		for _, cr := range ci.CreatedBy {
			name := strings.TrimSpace(cr.Name)
			if name == "" || seenCrew[strings.ToLower(name)] {
				continue
			}
			seenCrew[strings.ToLower(name)] = true
			credits = append(credits, ResolvedCredit{
				Name:       name,
				Role:       "creator",
				ProfileURL: catalogsync.ImageURL("w185", cr.ProfilePath),
				Order:      crewOrder,
			})
			crewOrder++
		}
	} else if len(ci.CreatedBy) > 0 {
		crewOrder := int32(100)
		for _, cr := range ci.CreatedBy {
			name := strings.TrimSpace(cr.Name)
			if name == "" {
				continue
			}
			credits = append(credits, ResolvedCredit{
				Name:       name,
				Role:       "creator",
				ProfileURL: catalogsync.ImageURL("w185", cr.ProfilePath),
				Order:      crewOrder,
			})
			crewOrder++
		}
	}

	var seasons []ResolvedSeason
	var episodes []ResolvedEpisode
	for _, s := range ci.Seasons {
		if s.SeasonNumber <= 0 {
			continue
		}
		sTitle := strings.TrimSpace(s.Name)
		if sTitle == "" {
			sTitle = fmt.Sprintf("Season %d", s.SeasonNumber)
		}
		epCount := s.EpisodeCount
		if epCount > 500 {
			epCount = 500
		}
		seasons = append(seasons, ResolvedSeason{
			SeasonNumber: int32(s.SeasonNumber),
			Title:        sTitle,
			Overview:     s.Overview,
			PosterURL:    catalogsync.ImageURL("w500", s.PosterPath),
			EpisodeCount: int32(epCount),
		})
		for epNum := 1; epNum <= epCount; epNum++ {
			episodes = append(episodes, ResolvedEpisode{
				Season:  int32(s.SeasonNumber),
				Episode: int32(epNum),
				Title:   fmt.Sprintf("Episode %d", epNum),
			})
		}
	}

	return &ResolvedMetadata{
		Title:         ci.Title,
		OriginalTitle: ci.OriginalTitle,
		Overview:      ci.Overview,
		Tagline:       ci.Tagline,
		ContentRating: ci.ContentRatingUS(),
		ReleaseYear:   ci.ReleaseYear(),
		Rating:        ci.VoteAverage,
		RuntimeSecs:   int32(runtimeSecs),
		Genres:        ci.GenreNames(),
		Studios:       ci.StudioNames(),
		Credits:       credits,
		Seasons:       seasons,
		PosterURL:     ci.PosterURL(),
		BackdropURL:   ci.BackdropURL(),
		ExternalIDs:   ci.ExternalIDsMap(),
		Episodes:      episodes,
	}
}
