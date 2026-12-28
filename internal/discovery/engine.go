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
	"github.com/divyam234/aether/internal/debrid"
)

const defaultCacheTTL = 15 * time.Minute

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
	envTMDBKey          string
	offline             bool
	cacheTTL            time.Duration
	semanticRecommender SemanticRecommenderFunc

	tmdb    *TMDBClient
	anilist *AniListClient
	mdblist *MDBListClient
	trakt   *TraktClient

	mu           sync.RWMutex
	shelfCache   map[string]cacheEntry[[]Shelf]
	calCache     map[string]cacheEntry[[]CalendarEntry]
	detailCache  map[string]cacheEntry[*ResolvedMetadata]
}

func NewEngine(queries *gendb.Queries, jwtSecret, envTMDBKey string) (*Engine, error) {
	cipher, err := debrid.NewKeyCipher(jwtSecret)
	if err != nil {
		return nil, err
	}
	httpClient := &http.Client{Timeout: 3500 * time.Millisecond}
	offline := strings.TrimSpace(os.Getenv("AETHER_OFFLINE_DISCOVERY")) == "1"
	return &Engine{
		queries:     queries,
		cipher:      cipher,
		envTMDBKey:  strings.TrimSpace(envTMDBKey),
		offline:     offline,
		cacheTTL:    defaultCacheTTL,
		tmdb:        NewTMDBClient(httpClient),
		anilist:     NewAniListClient(httpClient),
		mdblist:     NewMDBListClient(httpClient),
		trakt:       NewTraktClient(httpClient),
		shelfCache:  make(map[string]cacheEntry[[]Shelf]),
		calCache:    make(map[string]cacheEntry[[]CalendarEntry]),
		detailCache: make(map[string]cacheEntry[*ResolvedMetadata]),
	}, nil
}

// WithEndpoints overrides upstream base URLs for deterministic testing.
func (e *Engine) WithEndpoints(tmdbBase, anilistEndpoint, mdblistBase, traktBase string) *Engine {
	if tmdbBase != "" {
		e.tmdb.baseURL = tmdbBase
	}
	if anilistEndpoint != "" {
		e.anilist.endpoint = anilistEndpoint
	}
	if mdblistBase != "" {
		e.mdblist.baseURL = mdblistBase
	}
	if traktBase != "" {
		e.trakt.baseURL = traktBase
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
	e.calCache = make(map[string]cacheEntry[[]CalendarEntry])
	e.detailCache = make(map[string]cacheEntry[*ResolvedMetadata])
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

	out := make(map[string]providerState, 4)
	for _, p := range []string{ProviderTMDB, ProviderAniList, ProviderMDBList, ProviderTrakt} {
		row, hasRow := rowsMap[p]
		st := providerState{
			Config: ProviderConfig{
				Provider:    p,
				RequiresKey: ProviderRequiresKey(p),
				Enabled:     p == ProviderAniList,
			},
		}

		if p == ProviderAniList {
			st.Config.Configured = true
			if hasRow {
				st.Config.Enabled = row.Enabled
				t := row.UpdatedAt.Time
				st.Config.UpdatedAt = &t
			}
			out[p] = st
			continue
		}

		if hasRow {
			t := row.UpdatedAt.Time
			st.Config.UpdatedAt = &t
			st.Config.Enabled = row.Enabled
			if len(row.ApiKeyEncrypted) > 0 && e.cipher != nil {
				if key, err := e.cipher.Decrypt(row.ApiKeyEncrypted); err == nil && strings.TrimSpace(key) != "" {
					st.APIKey = strings.TrimSpace(key)
					st.Config.Configured = true
					st.Config.KeyPreview = row.KeyPreview
				}
			}
		}

		if p == ProviderTMDB && st.APIKey == "" && e.envTMDBKey != "" {
			st.APIKey = e.envTMDBKey
			st.Config.Configured = true
			st.Config.FromEnv = true
			st.Config.KeyPreview = debrid.MaskKey(e.envTMDBKey)
			if !hasRow {
				st.Config.Enabled = true
			}
		}

		out[p] = st
	}
	return out
}

func (e *Engine) ListProviders(ctx context.Context) []ProviderConfig {
	states := e.loadProviderStates(ctx)
	order := []string{ProviderTMDB, ProviderAniList, ProviderMDBList, ProviderTrakt}
	out := make([]ProviderConfig, 0, len(order))
	for _, p := range order {
		out = append(out, states[p].Config)
	}
	return out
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
	states := e.loadProviderStates(ctx)
	st := states[provider]
	switch provider {
	case ProviderTMDB:
		return e.tmdb.Test(ctx, st.APIKey)
	case ProviderAniList:
		return e.anilist.Test(ctx)
	case ProviderMDBList:
		return e.mdblist.Test(ctx, st.APIKey)
	case ProviderTrakt:
		return e.trakt.Test(ctx, st.APIKey)
	default:
		return &TestResult{Ok: false, Status: "error", Message: "unsupported provider"}, nil
	}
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
			byTMDB[v] = pres
		}
		if v := strings.TrimSpace(ext["anilist"]); v != "" {
			byAniList[v] = pres
		}
	}
	return
}

func matchPresence(ext map[string]string, byIMDB, byTMDB, byAniList map[string]localPresence) (localPresence, bool) {
	if ext == nil {
		return localPresence{}, false
	}
	if v := strings.TrimSpace(ext["imdb"]); v != "" {
		if p, ok := byIMDB[v]; ok {
			return p, true
		}
	}
	if v := strings.TrimSpace(ext["tmdb"]); v != "" {
		if p, ok := byTMDB[v]; ok {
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
			if pres, ok := matchPresence(cp.ExternalIDs, byIMDB, byTMDB, byAniList); ok {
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

func (e *Engine) Explore(ctx context.Context, profileID uuid.UUID, maxRatingRank int16, opts ExploreOptions) ([]Shelf, []ProviderConfig, []gendb.CuratedList, error) {
	states := e.loadProviderStates(ctx)
	order := []string{ProviderTMDB, ProviderAniList, ProviderMDBList, ProviderTrakt}
	configs := make([]ProviderConfig, 0, len(order))
	for _, p := range order {
		configs = append(configs, states[p].Config)
	}

	var allLists []gendb.CuratedList
	if e.queries != nil {
		if lists, err := e.queries.ListCuratedLists(ctx); err == nil {
			allLists = lists
		}
	}

	var shelves []Shelf
	if e.queries != nil {
		if forYou := e.buildForYouShelf(ctx, profileID, maxRatingRank, states, opts); forYou != nil {
			shelves = append(shelves, *forYou)
		}
	}

	if !e.offline {
		remoteShelves := e.fetchRemoteShelves(ctx, states, allLists, opts)
		shelves = append(shelves, remoteShelves...)
	}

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
	return shelves, configs, allLists, nil
}

func (e *Engine) fetchRemoteShelves(ctx context.Context, states map[string]providerState, allLists []gendb.CuratedList, opts ExploreOptions) []Shelf {
	cacheKey := fmt.Sprintf("%s|%s|%s|%d|%d|%.1f|%s|%d|%s",
		opts.Provider, opts.Kind, strings.ToLower(opts.Genre),
		opts.YearMin, opts.YearMax, opts.MinRating,
		strings.ToUpper(opts.Season), opts.SeasonYear, strings.ToLower(opts.Sort))

	e.mu.RLock()
	if ent, ok := e.shelfCache[cacheKey]; ok && time.Now().Before(ent.expiresAt) {
		e.mu.RUnlock()
		return ent.value
	}
	e.mu.RUnlock()

	type shelfJob struct {
		order int
		shelf *Shelf
	}
	var jobs []func() *Shelf

	wantTMDB := (opts.Provider == "" || opts.Provider == ProviderTMDB) && states[ProviderTMDB].Config.Configured && states[ProviderTMDB].Config.Enabled
	wantAniList := (opts.Provider == "" || opts.Provider == ProviderAniList) && states[ProviderAniList].Config.Enabled
	wantMDBList := (opts.Provider == "" || opts.Provider == ProviderMDBList) && states[ProviderMDBList].Config.Configured && states[ProviderMDBList].Config.Enabled
	wantTrakt := (opts.Provider == "" || opts.Provider == ProviderTrakt) && states[ProviderTrakt].Config.Configured && states[ProviderTrakt].Config.Enabled

	hasFilters := opts.Genre != "" || opts.YearMin > 0 || opts.YearMax > 0 || opts.MinRating > 0 || opts.Sort != ""

	if wantTMDB {
		key := states[ProviderTMDB].APIKey
		if opts.Kind == "" || opts.Kind == "movie" {
			jobs = append(jobs, func() *Shelf {
				var items []Item
				var err error
				title := "Trending Movies"
				subtitle := "Popular worldwide this week on TMDB"
				if hasFilters {
					moOpts := opts
					moOpts.Kind = "movie"
					items, err = e.tmdb.Discover(ctx, key, moOpts)
					title = "Discover Movies"
					subtitle = "Filtered from TMDB"
				} else {
					items, err = e.tmdb.Trending(ctx, key, "movie")
				}
				if err != nil || len(items) == 0 {
					return nil
				}
				return &Shelf{ID: "tmdb-movies", Title: title, Subtitle: subtitle, Provider: ProviderTMDB, Kind: "movie", Items: items}
			})
		}
		if opts.Kind == "" || opts.Kind == "series" {
			jobs = append(jobs, func() *Shelf {
				var items []Item
				var err error
				title := "Trending Series"
				subtitle := "Popular TV this week on TMDB"
				if hasFilters {
					tvOpts := opts
					tvOpts.Kind = "series"
					items, err = e.tmdb.Discover(ctx, key, tvOpts)
					title = "Discover Series"
					subtitle = "Filtered from TMDB"
				} else {
					items, err = e.tmdb.Trending(ctx, key, "series")
				}
				if err != nil || len(items) == 0 {
					return nil
				}
				return &Shelf{ID: "tmdb-series", Title: title, Subtitle: subtitle, Provider: ProviderTMDB, Kind: "series", Items: items}
			})
		}
	}

	if wantAniList && opts.Kind != "movie" {
		season := strings.ToUpper(strings.TrimSpace(opts.Season))
		year := int(opts.SeasonYear)
		if season == "" || year <= 0 {
			season, year = CurrentAnimeSeason(time.Now())
		}
		titleSeason := strings.ToUpper(season[:1]) + strings.ToLower(season[1:])
		jobs = append(jobs, func() *Shelf {
			items, err := e.anilist.Seasonal(ctx, season, year, opts.Genre, opts.MinRating, opts.Sort)
			if err != nil || len(items) == 0 {
				return nil
			}
			return &Shelf{
				ID:       "anilist-seasonal",
				Title:    fmt.Sprintf("Seasonal Anime · %s %d", titleSeason, year),
				Subtitle: "Curated live from AniList",
				Provider: ProviderAniList,
				Kind:     "series",
				Items:    items,
			}
		})
		jobs = append(jobs, func() *Shelf {
			items, err := e.anilist.Trending(ctx, opts.Genre, opts.MinRating)
			if err != nil || len(items) == 0 {
				return nil
			}
			return &Shelf{
				ID:       "anilist-trending",
				Title:    "Trending Anime",
				Subtitle: "Top-moving anime on AniList",
				Provider: ProviderAniList,
				Kind:     "series",
				Items:    items,
			}
		})
	}

	for _, list := range allLists {
		if !list.Enabled {
			continue
		}
		l := list
		if l.Provider == ProviderMDBList && wantMDBList {
			key := states[ProviderMDBList].APIKey
			jobs = append(jobs, func() *Shelf {
				items, err := e.mdblist.FetchList(ctx, key, l.ExternalRef, l.Name, opts.Kind)
				if err != nil || len(items) == 0 {
					return nil
				}
				return &Shelf{
					ID:       "mdblist:" + l.ID.String(),
					Title:    l.Name,
					Subtitle: "MDBList curated shelf",
					Provider: ProviderMDBList,
					Kind:     l.Kind,
					Items:    items,
				}
			})
		}
		if l.Provider == ProviderTrakt && wantTrakt {
			key := states[ProviderTrakt].APIKey
			jobs = append(jobs, func() *Shelf {
				items, err := e.trakt.FetchList(ctx, key, l.ExternalRef, l.Name, opts.Kind)
				if err != nil || len(items) == 0 {
					return nil
				}
				return &Shelf{
					ID:       "trakt:" + l.ID.String(),
					Title:    l.Name,
					Subtitle: "Trakt curated shelf",
					Provider: ProviderTrakt,
					Kind:     l.Kind,
					Items:    items,
				}
			})
		}
	}

	if len(jobs) == 0 {
		return nil
	}

	results := make([]shelfJob, len(jobs))
	var wg sync.WaitGroup
	for idx, fn := range jobs {
		wg.Add(1)
		go func(i int, f func() *Shelf) {
			defer wg.Done()
			results[i] = shelfJob{order: i, shelf: f()}
		}(idx, fn)
	}
	wg.Wait()

	sort.Slice(results, func(i, j int) bool { return results[i].order < results[j].order })
	out := make([]Shelf, 0, len(results))
	for _, r := range results {
		if r.shelf != nil {
			out = append(out, *r.shelf)
		}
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

	// 1. Remote live recommendations from top weighted seeds (TMDB & AniList arms).
	if !e.offline {
		if states[ProviderTMDB].Config.Configured && states[ProviderTMDB].Config.Enabled {
			key := states[ProviderTMDB].APIKey
			var tmdbItems []Item
			for _, seed := range tmdbSeeds {
				recs, rErr := e.tmdb.Recommendations(ctx, key, seed.Kind, seed.TMDBID)
				if rErr != nil {
					continue
				}
				for _, r := range recs {
					r.Reason = "Because you watched " + seed.Title
					tmdbItems = append(tmdbItems, r)
				}
			}
			addArmList(tmdbItems, 1.10, 2)
		}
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
	if !e.offline {
		cacheKey := fmt.Sprintf("cal:%d", days)
		e.mu.RLock()
		ent, ok := e.calCache[cacheKey]
		e.mu.RUnlock()
		if ok && time.Now().Before(ent.expiresAt) {
			rawEntries = ent.value
		} else {
			var wg sync.WaitGroup
			var mu sync.Mutex
			if states[ProviderAniList].Config.Enabled {
				wg.Add(1)
				go func() {
					defer wg.Done()
					if items, err := e.anilist.AiringSchedule(ctx, time.Now(), days); err == nil {
						mu.Lock()
						rawEntries = append(rawEntries, items...)
						mu.Unlock()
					}
				}()
			}
			if states[ProviderTMDB].Config.Configured && states[ProviderTMDB].Config.Enabled {
				key := states[ProviderTMDB].APIKey
				wg.Add(1)
				go func() {
					defer wg.Done()
					if items, err := e.tmdb.UpcomingCalendar(ctx, key, time.Now(), days); err == nil {
						mu.Lock()
						rawEntries = append(rawEntries, items...)
						mu.Unlock()
					}
				}()
			}
			wg.Wait()
			e.mu.Lock()
			e.calCache[cacheKey] = cacheEntry[[]CalendarEntry]{value: rawEntries, expiresAt: time.Now().Add(e.cacheTTL)}
			e.mu.Unlock()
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
		if pres, ok := matchPresence(cp.ExternalIDs, byIMDB, byTMDB, byAniList); ok {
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
	if e.offline || extIDs == nil {
		return nil, nil
	}
	states := e.loadProviderStates(ctx)

	if tmdbID := strings.TrimSpace(extIDs["tmdb"]); tmdbID != "" && states[ProviderTMDB].Config.Configured && states[ProviderTMDB].Config.Enabled {
		ck := "tmdb:" + kind + ":" + tmdbID
		e.mu.RLock()
		if ent, ok := e.detailCache[ck]; ok && time.Now().Before(ent.expiresAt) {
			e.mu.RUnlock()
			return ent.value, nil
		}
		e.mu.RUnlock()
		if meta, err := e.tmdb.FetchDetail(ctx, states[ProviderTMDB].APIKey, kind, tmdbID); err == nil && meta != nil {
			e.mu.Lock()
			e.detailCache[ck] = cacheEntry[*ResolvedMetadata]{value: meta, expiresAt: time.Now().Add(e.cacheTTL)}
			e.mu.Unlock()
			return meta, nil
		}
	}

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
