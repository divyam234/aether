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

	gendb "github.com/divyam234/aether/gen/db"
	"github.com/google/uuid"
)

func TestTMDBTrendingDiscoverCalendarAndDetail(t *testing.T) {
	today := time.Now().UTC().Format("2006-01-02")
	var gotBearer, gotQueryKey, gotGenre string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if auth := r.Header.Get("Authorization"); auth != "" {
			gotBearer = auth
		}
		if k := r.URL.Query().Get("api_key"); k != "" {
			gotQueryKey = k
		}
		if g := r.URL.Query().Get("with_genres"); g != "" {
			gotGenre = g
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/trending/movie/week":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]any{{
					"id": 603, "title": "The Matrix", "release_date": "1999-03-31",
					"vote_average": 8.7, "genre_ids": []int{28, 878}, "poster_path": "/matrix.jpg",
				}},
			})
		case "/discover/movie":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]any{{
					"id": 157336, "title": "Interstellar", "release_date": "2014-11-05",
					"vote_average": 8.6, "genre_ids": []int{878, 18},
				}},
			})
		case "/movie/upcoming":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]any{
					{"id": 999, "title": "Tomorrow Film", "release_date": today, "vote_average": 7.5},
					{"id": 1000, "title": "Far Future", "release_date": "2099-01-01", "vote_average": 7.0},
				},
			})
		case "/tv/on_the_air":
			_ = json.NewEncoder(w).Encode(map[string]any{"results": []map[string]any{}})
		case "/tv/1399":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": 1399, "name": "Test Series", "first_air_date": "2020-01-01",
				"vote_average": 8.9, "genres": []map[string]any{{"name": "Drama"}},
				"external_ids": map[string]any{"imdb_id": "tt0944947", "tvdb_id": 121361},
			})
		case "/tv/1399/season/1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"episodes": []map[string]any{
					{"season_number": 1, "episode_number": 1, "name": "Pilot", "overview": "First ep"},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := NewTMDBClient(srv.Client())
	client.baseURL = srv.URL

	trending, err := client.Trending(context.Background(), "v3-short-key", "movie")
	if err != nil {
		t.Fatalf("Trending error: %v", err)
	}
	if gotQueryKey != "v3-short-key" {
		t.Fatalf("expected v3 query key, got %q", gotQueryKey)
	}
	if len(trending) != 1 || trending[0].ExternalIDs["tmdb"] != "603" {
		t.Fatalf("unexpected trending items: %+v", trending)
	}

	v4Token := "eyJhbGciOiJIUzI1NiJ9." + strings.Repeat("a", 50)
	disc, err := client.Discover(context.Background(), v4Token, ExploreOptions{Kind: "movie", Genre: "Sci-Fi", MinRating: 8.0})
	if err != nil {
		t.Fatalf("Discover error: %v", err)
	}
	if gotBearer != "Bearer "+v4Token {
		t.Fatalf("expected v4 Bearer header, got %q", gotBearer)
	}
	if gotGenre != "878" {
		t.Fatalf("expected Sci-Fi genre ID 878, got %q", gotGenre)
	}
	if len(disc) != 1 || disc[0].Title != "Interstellar" {
		t.Fatalf("unexpected discover items: %+v", disc)
	}

	cal, err := client.UpcomingCalendar(context.Background(), "v3-short-key", time.Now().UTC(), 14)
	if err != nil {
		t.Fatalf("UpcomingCalendar error: %v", err)
	}
	if len(cal) != 1 || cal[0].Title != "Tomorrow Film" {
		t.Fatalf("expected only in-window release, got %+v", cal)
	}

	detail, err := client.FetchDetail(context.Background(), "v3-short-key", "series", "1399")
	if err != nil {
		t.Fatalf("FetchDetail error: %v", err)
	}
	if detail.ExternalIDs["imdb"] != "tt0944947" || len(detail.Episodes) != 1 || detail.Episodes[0].Title != "Pilot" {
		t.Fatalf("unexpected detail: %+v", detail)
	}
}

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

func TestMDBListAndTraktCuratedLists(t *testing.T) {
	if p, ok := ParseMDBListRef("https://mdblist.com/lists/alice/top-sci-fi"); !ok || p != "/lists/alice/top-sci-fi/items" {
		t.Fatalf("unexpected mdblist url parse: %q %v", p, ok)
	}
	if p, ok := ParseMDBListRef("12345"); !ok || p != "/lists/12345/items" {
		t.Fatalf("unexpected mdblist id parse: %q %v", p, ok)
	}
	if p, kind, ok := ParseTraktListRef("trending/shows"); !ok || p != "/shows/trending" || kind != "series" {
		t.Fatalf("unexpected trakt preset parse: %q %q %v", p, kind, ok)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/lists/alice/top-sci-fi/items":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"movies": []map[string]any{{
					"title": "Arrival", "imdb_id": "tt2543164", "tmdb_id": 329865, "release_year": 2016, "score": 81,
				}},
			})
		case "/movies/trending":
			if r.Header.Get("trakt-api-key") != "trakt-key" {
				http.Error(w, "missing key", http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode([]map[string]any{{
				"movie": map[string]any{
					"title": "Dune", "year": 2021, "ids": map[string]any{"imdb": "tt1160419", "tmdb": 438631},
				},
			}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	mdb := NewMDBListClient(srv.Client())
	mdb.baseURL = srv.URL
	mdbItems, err := mdb.FetchList(context.Background(), "mdb-key", "alice/top-sci-fi", "Top Sci-Fi", "movie")
	if err != nil {
		t.Fatalf("MDBList error: %v", err)
	}
	if len(mdbItems) != 1 || mdbItems[0].Rating != 8.1 || mdbItems[0].ExternalIDs["imdb"] != "tt2543164" {
		t.Fatalf("unexpected mdblist items: %+v", mdbItems)
	}

	trakt := NewTraktClient(srv.Client())
	trakt.baseURL = srv.URL
	tItems, err := trakt.FetchList(context.Background(), "trakt-key", "trending/movies", "Trakt Trending", "movie")
	if err != nil {
		t.Fatalf("Trakt error: %v", err)
	}
	if len(tItems) != 1 || tItems[0].ExternalIDs["imdb"] != "tt1160419" {
		t.Fatalf("unexpected trakt items: %+v", tItems)
	}
}

func TestEngineExploreCalendarAndCache(t *testing.T) {
	var tmdbHits atomic.Int64
	today := time.Now().UTC().Format("2006-01-02")
	tmdbSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tmdbHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/trending/movie/week":
			_ = json.NewEncoder(w).Encode(map[string]any{"results": []map[string]any{{"id": 1, "title": "Alpha", "release_date": "2026-01-01"}}})
		case "/trending/tv/week":
			_ = json.NewEncoder(w).Encode(map[string]any{"results": []map[string]any{{"id": 2, "name": "Beta", "first_air_date": "2026-02-01"}}})
		case "/movie/upcoming":
			_ = json.NewEncoder(w).Encode(map[string]any{"results": []map[string]any{{"id": 1, "title": "Alpha", "release_date": today}}})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"results": []map[string]any{}})
		}
	}))
	defer tmdbSrv.Close()

	aniSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"Page": map[string]any{"media": []map[string]any{}, "airingSchedules": []map[string]any{}}}})
	}))
	defer aniSrv.Close()

	eng, err := NewEngine(nil, "test-jwt-secret", "tmdb-env-key")
	if err != nil {
		t.Fatalf("NewEngine error: %v", err)
	}
	eng.WithEndpoints(tmdbSrv.URL, aniSrv.URL, "", "")

	shelves, providers, _, err := eng.Explore(context.Background(), uuid.Nil, 100, ExploreOptions{})
	if err != nil {
		t.Fatalf("Explore error: %v", err)
	}
	if len(shelves) != 2 || len(providers) != 4 {
		t.Fatalf("expected 2 shelves and 4 providers, got %d / %d", len(shelves), len(providers))
	}
	hitsAfterFirst := tmdbHits.Load()
	_, _, _, _ = eng.Explore(context.Background(), uuid.Nil, 100, ExploreOptions{})
	if tmdbHits.Load() != hitsAfterFirst {
		t.Fatalf("expected cache hit on second Explore, hits %d -> %d", hitsAfterFirst, tmdbHits.Load())
	}
	eng.InvalidateCache()
	_, _, _, _ = eng.Explore(context.Background(), uuid.Nil, 100, ExploreOptions{})
	if tmdbHits.Load() == hitsAfterFirst {
		t.Fatalf("expected cache miss after InvalidateCache")
	}

	cal, err := eng.ReleaseCalendar(context.Background(), uuid.Nil, 100, 7, "", false)
	if err != nil {
		t.Fatalf("ReleaseCalendar error: %v", err)
	}
	if len(cal) != 1 || cal[0].Title != "Alpha" {
		t.Fatalf("unexpected calendar: %+v", cal)
	}

	// Ensure CuratedList type compiles cleanly when passed through
	var _ gendb.CuratedList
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
