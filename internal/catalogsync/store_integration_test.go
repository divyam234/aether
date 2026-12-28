//go:build integration

package catalogsync_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	gendb "github.com/divyam234/aether/gen/db"
	"github.com/divyam234/aether/internal/catalogsync"
	appdb "github.com/divyam234/aether/internal/db"
	"github.com/divyam234/aether/internal/discovery"
)

func TestCatalogSyncAndDiscoveryIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; run via ./scripts/test-postgres.sh")
	}

	ctx := context.Background()
	store, err := appdb.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect test db: %v", err)
	}
	defer store.Close()

	const testSchema = "aether_catalogsync_test"
	t.Cleanup(func() {
		_, _ = store.Pool.Exec(context.Background(), `DROP SCHEMA IF EXISTS "`+testSchema+`" CASCADE`)
		_ = gendb.ConfigureSchema(appdb.DefaultSchema)
	})
	if err := appdb.MigrateUp(ctx, store.Pool, testSchema); err != nil {
		t.Fatalf("migrate up: %v", err)
	}

	dir := t.TempDir()
	catPath := filepath.Join(dir, "aether-catalog.zst")

	var mu sync.RWMutex
	idx := &catalogsync.Index{
		Version:    catalogsync.FormatVersion,
		Epoch:      "2026-Q4",
		Model:      "embeddinggemma-300m",
		Dimensions: 768,
		Asset:      "aether-catalog.zst",
	}
	today := time.Now().UTC().Format("2006-01-02")
	tomorrow := time.Now().UTC().AddDate(0, 0, 1).Format("2006-01-02")
	shelves := &catalogsync.Shelves{
		Version:   catalogsync.FormatVersion,
		UpdatedAt: time.Now().UTC(),
		Shelves: map[string][]string{
			"trending:movie":  {"tmdb:movie:999999", "tmdb:movie:603", "tmdb:movie:50001"},
			"trending:series": {"tmdb:series:1396"},
			"legacy:shelf":    {"tmdb:movie:603"},
		},
		Calendar: []catalogsync.CalendarSlot{
			{
				ID:          "tmdb:movie:603",
				Kind:        "movie",
				Title:       "The Matrix",
				ReleaseDate: tomorrow,
				Poster:      "/matrix.jpg",
			},
		},
	}
	idxRev := 1
	shRev := 1

	vecSciFi := make([]float32, 768)
	vecSciFi[0] = 1.0
	vecDrama := make([]float32, 768)
	vecDrama[1] = 1.0

	recMatrix, _ := catalogsync.NewUpsertRecord(catalogsync.CatalogItem{
		ID:           "tmdb:movie:603",
		Kind:         "movie",
		TMDBID:       603,
		Title:        "The Matrix",
		ReleaseDate:  "1999-03-31",
		Genres:       []catalogsync.Genre{{ID: 878, Name: "Science Fiction"}},
		VoteAverage:  8.7,
		VoteCount:    25000,
		PosterPath:   "/matrix.jpg",
		BackdropPath: "/matrix-bg.jpg",
		IMDBID:       "tt0133093",
	}, vecSciFi)
	recOutlier, _ := catalogsync.NewUpsertRecord(catalogsync.CatalogItem{
		ID:          "tmdb:movie:50001",
		Kind:        "movie",
		TMDBID:      50001,
		Title:       "Alpha Five Vote Outlier",
		ReleaseDate: "2026-01-15",
		Genres:      []catalogsync.Genre{{ID: 878, Name: "Science Fiction"}},
		VoteAverage: 10.0,
		VoteCount:   5,
	}, vecSciFi)
	recSeries, _ := catalogsync.NewUpsertRecord(catalogsync.CatalogItem{
		ID:           "tmdb:series:1396",
		Kind:         "series",
		TMDBID:       1396,
		Title:        "Quantum Odyssey",
		FirstAirDate: "2024-05-10",
		Genres:       []catalogsync.Genre{{ID: 10765, Name: "Sci-Fi & Fantasy"}},
		VoteAverage:  8.4,
		VoteCount:    4000,
		Seasons: []catalogsync.Season{
			{SeasonNumber: 1, Name: "Season 1", EpisodeCount: 8},
		},
	}, vecDrama)
	recDropped, _ := catalogsync.NewUpsertRecord(catalogsync.CatalogItem{
		ID:          "tmdb:movie:77777",
		Kind:        "movie",
		TMDBID:      77777,
		Title:       "Will Be Dropped On Compaction",
		ReleaseDate: "2020-01-01",
		VoteAverage: 7.0,
		VoteCount:   200,
	}, vecDrama)

	if _, err := catalogsync.AppendFrameToFile(catPath, idx, "base", today, []catalogsync.Record{recMatrix, recOutlier, recSeries, recDropped}); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.RLock()
		defer mu.RUnlock()
		switch r.URL.Path {
		case "/index.json":
			etag := fmt.Sprintf(`"idx-%d"`, idxRev)
			if r.Header.Get("If-None-Match") == etag {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", etag)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(idx)
		case "/shelves.json":
			etag := fmt.Sprintf(`"sh-%d"`, shRev)
			if r.Header.Get("If-None-Match") == etag {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", etag)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(shelves)
		case "/aether-catalog.zst":
			f, err := os.Open(catPath)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			defer f.Close()
			http.ServeContent(w, r, "aether-catalog.zst", time.Now(), f)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	syncer := catalogsync.NewSyncer(store.Pool, srv.URL, nil)
	if _, err := store.Pool.Exec(ctx, gendb.RenderSchema(`
INSERT INTO /* TEMPLATE: schema */catalog_items (id, kind, title)
VALUES ('tmdb:movie:603', 'movie', 'Partial Interrupted Bootstrap')
`)); err != nil {
		t.Fatalf("seed partial catalog item: %v", err)
	}
	if syncer.HasSynced(ctx) {
		t.Fatal("expected HasSynced() == false when catalog_items has partial rows without catalog_sync_state")
	}
	res1, err := syncer.SyncNow(ctx)
	if err != nil {
		t.Fatalf("SyncNow bootstrap failed: %v", err)
	}
	if res1.Mode != "bootstrap" || res1.RecordsApplied != 4 {
		t.Fatalf("unexpected bootstrap result: %+v", res1)
	}
	if !syncer.HasSynced(ctx) {
		t.Fatal("expected HasSynced() == true after bootstrap")
	}

	// ListShelfPage skips missing ID before LIMIT and preserves TMDBID + real release date.
	shelfItems, total, err := syncer.ListShelfPage(ctx, "trending:movie", 1, 2)
	if err != nil {
		t.Fatalf("ListShelfPage failed: %v", err)
	}
	if total != 2 || len(shelfItems) != 2 {
		t.Fatalf("expected 2 live shelf items, got total=%d len=%d", total, len(shelfItems))
	}
	if shelfItems[0].TMDBID != 603 || shelfItems[0].ExternalIDsMap()["tmdb"] != "603" || shelfItems[0].ReleaseDate != "1999-03-31" {
		t.Fatalf("expected full Matrix metadata in ListShelfPage, got %+v", shelfItems[0])
	}

	// ListCalendar normalizes relative TMDB poster paths.
	calSlots, err := syncer.ListCalendar(ctx, today, tomorrow)
	if err != nil || len(calSlots) != 1 {
		t.Fatalf("unexpected calendar slots: %+v (err=%v)", calSlots, err)
	}
	if calSlots[0].Poster != "https://image.tmdb.org/t/p/w500/matrix.jpg" {
		t.Fatalf("expected full w500 poster URL, got %q", calSlots[0].Poster)
	}

	// DiscoverItems expands "Sci-Fi" across "Science Fiction" and "Sci-Fi & Fantasy",
	// applies Bayesian shrinkage for sort="rating", and supports sort="title".
	sciFiItems, err := syncer.DiscoverItems(ctx, catalogsync.DiscoverOptions{Genre: "Sci-Fi", Sort: "rating", Limit: 10})
	if err != nil {
		t.Fatalf("DiscoverItems Sci-Fi failed: %v", err)
	}
	if len(sciFiItems) != 3 {
		t.Fatalf("expected 3 Sci-Fi matches across movie+series aliases, got %d", len(sciFiItems))
	}
	if sciFiItems[0].ID != "tmdb:movie:603" {
		t.Fatalf("expected Bayesian rating sort to rank The Matrix above 5-vote 10.0 outlier, got %s", sciFiItems[0].ID)
	}
	titleItems, err := syncer.DiscoverItems(ctx, catalogsync.DiscoverOptions{Sort: "title", Limit: 10})
	if err != nil || len(titleItems) == 0 || titleItems[0].Title != "Alpha Five Vote Outlier" {
		t.Fatalf("expected sort=title to order alphabetically first, got %+v (err=%v)", titleItems, err)
	}

	// SearchItems & LookupEmbeddingByTMDBID.
	searchHits, err := syncer.SearchItems(ctx, "movie", "matrix", 0, 5)
	if err != nil || len(searchHits) != 1 || searchHits[0].ID != "tmdb:movie:603" {
		t.Fatalf("unexpected SearchItems result: %+v (err=%v)", searchHits, err)
	}
	model, dims, _, ok, err := syncer.LookupEmbeddingByTMDBID(ctx, "movie", "603")
	if err != nil || !ok || model != "embeddinggemma-300m" || dims != 768 {
		t.Fatalf("unexpected LookupEmbeddingByTMDBID: model=%q dims=%d ok=%v err=%v", model, dims, ok, err)
	}

	// discovery.Engine returns local shelves even when AETHER_OFFLINE_DISCOVERY=1.
	t.Setenv("AETHER_OFFLINE_DISCOVERY", "1")
	eng, err := discovery.NewEngine(store.Queries, "test-secret")
	if err != nil {
		t.Fatal(err)
	}
	eng.SetCatalogSyncer(syncer)
	gotShelves, _, err := eng.Explore(ctx, [16]byte{}, 100, discovery.ExploreOptions{Provider: discovery.ProviderCatalog})
	if err != nil {
		t.Fatalf("Explore offline catalog failed: %v", err)
	}
	if len(gotShelves) != 2 {
		t.Fatalf("expected 2 local catalog shelves in offline mode, got %d (%+v)", len(gotShelves), gotShelves)
	}
	meta, err := eng.ResolveMetadata(ctx, "series", map[string]string{"tmdb": "1396"})
	if err != nil || meta == nil || len(meta.Seasons) != 1 || len(meta.Episodes) != 8 {
		t.Fatalf("expected ResolveMetadata series to include 1 season / 8 episodes, got %+v (err=%v)", meta, err)
	}

	// Epoch compaction drops recDropped and removes legacy:shelf.
	mu.Lock()
	_ = os.Remove(catPath)
	idx = &catalogsync.Index{
		Version:    catalogsync.FormatVersion,
		Epoch:      "2027-Q1",
		Model:      "embeddinggemma-300m",
		Dimensions: 768,
		Asset:      "aether-catalog.zst",
	}
	if _, err := catalogsync.AppendFrameToFile(catPath, idx, "base", today, []catalogsync.Record{recMatrix, recSeries}); err != nil {
		mu.Unlock()
		t.Fatal(err)
	}
	shelves = &catalogsync.Shelves{
		Version:   catalogsync.FormatVersion,
		UpdatedAt: time.Now().UTC(),
		Shelves: map[string][]string{
			"trending:movie":  {"tmdb:movie:603"},
			"trending:series": {"tmdb:series:1396"},
		},
	}
	idxRev++
	shRev++
	mu.Unlock()

	time.Sleep(2 * time.Millisecond)
	if _, err := syncer.SyncNow(ctx); err != nil {
		t.Fatalf("SyncNow compaction failed: %v", err)
	}
	st, err := syncer.GetStatus(ctx)
	if err != nil {
		t.Fatalf("GetStatus failed: %v", err)
	}
	if st.ItemCount != 2 || st.ShelfCount != 2 || st.Epoch != "2027-Q1" {
		t.Fatalf("expected compaction purge to leave 2 items & 2 shelves in 2027-Q1, got %+v", st)
	}
}
