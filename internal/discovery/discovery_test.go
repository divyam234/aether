package discovery

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestAniListSeasonalTrendingScheduleAndDetail(t *testing.T) {
	airAt := time.Now().UTC().Add(24 * time.Hour).Unix()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Query string `json:"query"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(body.Query, "airingSchedules"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{"Page": map[string]any{"airingSchedules": []map[string]any{{
					"id": 42, "airingAt": airAt, "episode": 5,
					"media": map[string]any{
						"id": 154587, "title": map[string]any{"english": "Frieren"},
						"description": "<i>Journey</i> &amp; magic", "averageScore": 92, "format": "TV",
					},
				}}}},
			})
		case strings.Contains(body.Query, "Media(id:"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{"Media": map[string]any{
					"id": 154587, "title": map[string]any{"english": "Frieren"},
					"description": "<b>Post-quest</b> tale", "averageScore": 92, "episodes": 3, "duration": 24,
					"genres": []string{"Adventure", "Fantasy"}, "format": "TV",
				}},
			})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{"Page": map[string]any{"media": []map[string]any{{
					"id": 154587, "title": map[string]any{"english": "Frieren"},
					"description": "<b>Post-quest</b> tale", "averageScore": 92, "seasonYear": 2026,
					"genres": []string{"Adventure"}, "format": "TV",
				}}}},
			})
		}
	}))
	defer srv.Close()

	client := NewAniListClient(srv.Client())
	client.endpoint = srv.URL

	seasonal, err := client.Seasonal(context.Background(), "FALL", 2026, "Adventure", 8.0, "rating")
	if err != nil {
		t.Fatalf("Seasonal error: %v", err)
	}
	if len(seasonal) != 1 || seasonal[0].Rating != 9.2 || seasonal[0].Overview != "Post-quest tale" {
		t.Fatalf("unexpected seasonal result: %+v", seasonal)
	}

	sched, err := client.AiringSchedule(context.Background(), time.Now().UTC(), 7)
	if err != nil {
		t.Fatalf("AiringSchedule error: %v", err)
	}
	if len(sched) != 1 || sched[0].EpisodeLabel != "EP 5" || sched[0].Overview != "Journey & magic" {
		t.Fatalf("unexpected airing schedule: %+v", sched)
	}

	det, err := client.FetchDetail(context.Background(), "154587")
	if err != nil {
		t.Fatalf("FetchDetail error: %v", err)
	}
	if len(det.Episodes) != 3 || det.RuntimeSecs != 24*60 {
		t.Fatalf("unexpected detail episodes: %+v", det)
	}
}

func TestEngineExploreCalendarAndCache(t *testing.T) {
	var aniHits atomic.Int64
	aniSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		aniHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{
				"Page": map[string]any{
					"media": []map[string]any{{
						"id": 154587, "title": map[string]any{"english": "Frieren"},
						"averageScore": 92, "seasonYear": 2026, "format": "TV",
					}},
					"airingSchedules": []map[string]any{{
						"id": 42, "airingAt": time.Now().UTC().Add(24 * time.Hour).Unix(), "episode": 5,
						"media": map[string]any{"id": 154587, "title": map[string]any{"english": "Frieren"}, "format": "TV"},
					}},
				},
			},
		})
	}))
	defer aniSrv.Close()

	eng, err := NewEngine(nil, "test-jwt-secret")
	if err != nil {
		t.Fatalf("NewEngine error: %v", err)
	}
	eng.WithEndpoints(aniSrv.URL)

	shelves, providers, err := eng.Explore(context.Background(), uuid.Nil, 100, ExploreOptions{})
	if err != nil {
		t.Fatalf("Explore error: %v", err)
	}
	if len(shelves) != 2 || len(providers) != 1 {
		t.Fatalf("expected 2 shelves and 1 provider, got %d / %d", len(shelves), len(providers))
	}
	hitsAfterFirst := aniHits.Load()
	_, _, _ = eng.Explore(context.Background(), uuid.Nil, 100, ExploreOptions{})
	if aniHits.Load() != hitsAfterFirst {
		t.Fatalf("expected cache hit on second Explore, hits %d -> %d", hitsAfterFirst, aniHits.Load())
	}
	eng.InvalidateCache()
	_, _, _ = eng.Explore(context.Background(), uuid.Nil, 100, ExploreOptions{})
	if aniHits.Load() == hitsAfterFirst {
		t.Fatalf("expected cache miss after InvalidateCache")
	}

	cal, err := eng.ReleaseCalendar(context.Background(), uuid.Nil, 100, 7, "", false)
	if err != nil {
		t.Fatalf("ReleaseCalendar error: %v", err)
	}
	if len(cal) != 1 || cal[0].Title != "Frieren" {
		t.Fatalf("unexpected calendar: %+v", cal)
	}
}

func TestRerankCalibratedShelfAndFranchiseCap(t *testing.T) {
	if p := bayesianRatingPrior(10.0); p >= 10.0 || p <= 8.5 {
		t.Fatalf("expected bayesian prior to shrink 10.0 toward 6.8, got %f", p)
	}
	if franchiseKey("Dune: Part Two") != "dune" || franchiseKey("Dune 2") != "dune" {
		t.Fatalf("unexpected franchise keys: %q %q", franchiseKey("Dune: Part Two"), franchiseKey("Dune 2"))
	}

	pool := []rankedItem{
		{item: Item{Title: "Dune: Part One", Genres: []string{"Sci-Fi"}}, score: 0.032},
		{item: Item{Title: "Dune: Part Two", Genres: []string{"Sci-Fi"}}, score: 0.031},
		{item: Item{Title: "Arrival", Genres: []string{"Sci-Fi"}}, score: 0.029},
		{item: Item{Title: "Ex Machina", Genres: []string{"Sci-Fi"}}, score: 0.028},
		{item: Item{Title: "Spirited Away", Genres: []string{"Animation"}}, score: 0.026},
	}
	genreWeights := map[string]float64{"Sci-Fi": 7.0, "Animation": 3.0}

	got := rerankCalibratedShelf(pool, genreWeights, 3)
	if len(got) != 3 {
		t.Fatalf("expected 3 items, got %d", len(got))
	}
	if got[0].Title != "Dune: Part One" {
		t.Fatalf("expected slot 1 pinned to top item, got %q", got[0].Title)
	}
	hasDune2 := false
	hasAnime := false
	for _, it := range got {
		if it.Title == "Dune: Part Two" {
			hasDune2 = true
		}
		if it.Title == "Spirited Away" {
			hasAnime = true
		}
	}
	if hasDune2 {
		t.Fatalf("expected franchise cap to exclude Dune: Part Two, got %+v", got)
	}
	if !hasAnime {
		t.Fatalf("expected genre calibration to include Spirited Away in top 3, got %+v", got)
	}
}

func TestShelfCacheTTLAndNoEmptyPoisoning(t *testing.T) {
	var failUpstream atomic.Bool
	aniSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failUpstream.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{
				"Page": map[string]any{
					"media": []map[string]any{{
						"id": 154587, "title": map[string]any{"english": "Frieren"},
						"averageScore": 92, "seasonYear": 2026, "format": "TV",
					}},
				},
			},
		})
	}))
	defer aniSrv.Close()

	eng, err := NewEngine(nil, "test-jwt-secret")
	if err != nil {
		t.Fatalf("NewEngine error: %v", err)
	}
	if eng.cacheTTL != 12*time.Hour {
		t.Fatalf("expected 12h default cache TTL, got %v", eng.cacheTTL)
	}
	eng.WithEndpoints(aniSrv.URL)

	// 1. Failed / empty initial fetch must NOT poison shelfCache.
	failUpstream.Store(true)
	shelves, _, err := eng.Explore(context.Background(), uuid.Nil, 100, ExploreOptions{})
	if err != nil {
		t.Fatalf("Explore error: %v", err)
	}
	if len(shelves) != 0 {
		t.Fatalf("expected 0 shelves when upstream fails initially, got %d", len(shelves))
	}

	// Next healthy request must immediately fetch and return populated shelves.
	failUpstream.Store(false)
	shelves, _, err = eng.Explore(context.Background(), uuid.Nil, 100, ExploreOptions{})
	if err != nil {
		t.Fatalf("Explore error after recovery: %v", err)
	}
	if len(shelves) != 2 {
		t.Fatalf("expected 2 shelves after recovery (no empty cache poisoning), got %d", len(shelves))
	}

	// 2. Canceled request after expiry must fall back to stale shelves and not poison cache.
	eng.mu.Lock()
	for k, v := range eng.shelfCache {
		v.expiresAt = time.Now().Add(-time.Minute)
		eng.shelfCache[k] = v
	}
	eng.mu.Unlock()

	cancelCtx, cancel := context.WithCancel(context.Background())
	cancel()
	stale, _, err := eng.Explore(cancelCtx, uuid.Nil, 100, ExploreOptions{})
	if err != nil {
		t.Fatalf("Explore with canceled ctx error: %v", err)
	}
	if len(stale) != 2 {
		t.Fatalf("expected 2 stale fallback shelves on canceled refresh, got %d", len(stale))
	}

	// 3. Upstream failure after expiry must also fall back to stale shelves.
	failUpstream.Store(true)
	stale, _, err = eng.Explore(context.Background(), uuid.Nil, 100, ExploreOptions{})
	if err != nil {
		t.Fatalf("Explore with failing upstream error: %v", err)
	}
	if len(stale) != 2 {
		t.Fatalf("expected 2 stale fallback shelves on failed refresh, got %d", len(stale))
	}
}

func TestInvalidateForYouCachePreservesShelfCache(t *testing.T) {
	eng, err := NewEngine(nil, "test-jwt-secret")
	if err != nil {
		t.Fatalf("NewEngine error: %v", err)
	}
	p1 := uuid.New()
	p2 := uuid.New()
	exp := time.Now().Add(time.Hour)

	eng.mu.Lock()
	eng.shelfCache["global"] = cacheEntry[[]Shelf]{
		value:     []Shelf{{ID: "catalog-movies"}},
		expiresAt: exp,
	}
	eng.forYouCache[p1.String()+"||0.0|100"] = cacheEntry[*Shelf]{
		value:     &Shelf{ID: "for-you"},
		expiresAt: exp,
	}
	eng.forYouCache[p2.String()+"||0.0|100"] = cacheEntry[*Shelf]{
		value:     &Shelf{ID: "for-you"},
		expiresAt: exp,
	}
	eng.mu.Unlock()

	eng.InvalidateForYouCache(p1)

	eng.mu.RLock()
	defer eng.mu.RUnlock()
	if _, ok := eng.forYouCache[p1.String()+"||0.0|100"]; ok {
		t.Fatalf("expected p1 forYouCache entry to be cleared")
	}
	if _, ok := eng.forYouCache[p2.String()+"||0.0|100"]; !ok {
		t.Fatalf("expected p2 forYouCache entry to remain intact")
	}
	if _, ok := eng.shelfCache["global"]; !ok {
		t.Fatalf("expected global shelfCache to remain intact")
	}
}
