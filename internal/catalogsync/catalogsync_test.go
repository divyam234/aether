package catalogsync

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestFloat16RoundTrip(t *testing.T) {
	cases := []float32{0, -0, 1.0, -1.0, 0.5, -0.25, 0.03125, 0.9926758, -0.121521, 0.0001}
	for _, want := range cases {
		h := Float32ToFloat16(want)
		got := Float16ToFloat32(h)
		if math.Abs(float64(got-want)) > 1e-3 {
			t.Fatalf("float16 round-trip mismatch for %f: got %f (bits=0x%04x)", want, got, h)
		}
	}
}

func TestMultiFrameAppendAndStreamDecode(t *testing.T) {
	dir := t.TempDir()
	catPath := filepath.Join(dir, "aether-catalog.zst")
	idx := &Index{
		Version:    FormatVersion,
		Epoch:      "2026-Q4",
		Model:      "embeddinggemma-300m",
		Dimensions: 768,
		Asset:      "aether-catalog.zst",
	}

	vec768 := make([]float32, 768)
	vec768[0], vec768[1], vec768[767] = 0.85, -0.42, 0.125

	recBase, err := NewUpsertRecord(CatalogItem{
		ID:        "tmdb:movie:603",
		Kind:      "movie",
		Title:     "The Matrix",
		ReleaseDate: "1999-03-31",
		Genres:      []Genre{{ID: 878, Name: "Sci-Fi"}, {ID: 28, Name: "Action"}},
		Credits:     &Credits{Crew: []CrewMember{{ID: 1, Name: "Lana Wachowski", Job: "Director"}}},
		VoteAverage: 8.7,
		VoteCount:   2100000,
	}, vec768)
	if err != nil {
		t.Fatal(err)
	}
	f0, err := AppendFrameToFile(catPath, idx, "base", "2026-12-01", []Record{recBase})
	if err != nil {
		t.Fatalf("append base frame: %v", err)
	}
	if f0.Offset != 0 || f0.Len <= 0 || idx.TotalBytes != f0.Len {
		t.Fatalf("unexpected base frame meta: %+v", f0)
	}

	// Append a delta frame: metadata-only rating update (vec_dims = 0) + delete tombstone.
	recRatingOnly, err := NewUpsertRecord(CatalogItem{
		ID:     "tmdb:movie:603",
		Kind:   "movie",
		Title:  "The Matrix",
		VoteAverage: 8.8,
		VoteCount:   2150000,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	recDel, err := NewDeleteRecord("tmdb:movie:999999")
	if err != nil {
		t.Fatal(err)
	}
	f1, err := AppendFrameToFile(catPath, idx, "delta", "2026-12-28", []Record{recRatingOnly, recDel})
	if err != nil {
		t.Fatalf("append delta frame: %v", err)
	}
	if f1.Offset != f0.Len || idx.TotalBytes != f0.Len+f1.Len {
		t.Fatalf("unexpected delta frame meta: %+v", f1)
	}

	// 1. Streaming from byte 0 decodes both concatenated frames cleanly.
	rawAll, err := os.ReadFile(catPath)
	if err != nil {
		t.Fatal(err)
	}
	var allRecs []Record
	n, err := ReadStream(bytes.NewReader(rawAll), func(r Record) error {
		allRecs = append(allRecs, r)
		return nil
	})
	if err != nil || n != 3 {
		t.Fatalf("expected 3 records from full stream, got %d (err=%v)", n, err)
	}
	if len(allRecs[0].Vector) != 768 || len(allRecs[1].Vector) != 0 || allRecs[2].Op != OpDeleteItem {
		t.Fatalf("unexpected decoded records: dims=[%d,%d] op2=%d", len(allRecs[0].Vector), len(allRecs[1].Vector), allRecs[2].Op)
	}

	// 2. Reading ONLY from delta offset decodes just the 2 delta records.
	var deltaRecs []Record
	n, err = ReadStream(bytes.NewReader(rawAll[f1.Offset:]), func(r Record) error {
		deltaRecs = append(deltaRecs, r)
		return nil
	})
	if err != nil || n != 2 {
		t.Fatalf("expected 2 records from delta slice, got %d (err=%v)", n, err)
	}
}

func TestHTTPRangeIncrementalSync(t *testing.T) {
	dir := t.TempDir()
	catPath := filepath.Join(dir, "aether-catalog.zst")

	var mu sync.RWMutex
	idx := &Index{
		Version:    FormatVersion,
		Epoch:      "2026-Q4",
		Model:      "embeddinggemma-300m",
		Dimensions: 768,
		Asset:      "aether-catalog.zst",
	}
	shelves := &Shelves{
		Version:   FormatVersion,
		UpdatedAt: time.Now().UTC(),
		Shelves: map[string][]string{
			"trending:movie": {"tmdb:movie:603"},
		},
	}
	idxRev := 1
	shelvesRev := 1

	vecA := make([]float32, 768)
	vecA[0] = 1.0
	recA, _ := NewUpsertRecord(CatalogItem{ID: "tmdb:movie:603", Kind: "movie", Title: "The Matrix", VoteAverage: 8.7}, vecA)
	recB, _ := NewUpsertRecord(CatalogItem{ID: "tmdb:movie:78", Kind: "movie", Title: "Blade Runner", VoteAverage: 8.1}, vecA)
	if _, err := AppendFrameToFile(catPath, idx, "base", "2026-12-01", []Record{recA, recB}); err != nil {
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
			etag := fmt.Sprintf(`"sh-%d"`, shelvesRev)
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

	client := NewClient(srv.URL, srv.Client())
	ctx := context.Background()

	// Simulated local Postgres store.
	items := map[string]CatalogItem{}
	vectors := map[string][]float32{}
	apply := func(rec Record) error {
		switch rec.Op {
		case OpUpsertItem:
			it, err := rec.DecodeItem()
			if err != nil {
				return err
			}
			items[it.ID] = it
			if len(rec.Vector) > 0 {
				vectors[it.ID] = rec.Vector
			}
		case OpDeleteItem:
			del, err := rec.DecodeDelete()
			if err != nil {
				return err
			}
			delete(items, del.ID)
			delete(vectors, del.ID)
		}
		return nil
	}

	// 1. First boot: full bootstrap from byte 0.
	res1, err := client.Sync(ctx, SyncState{}, apply)
	if err != nil {
		t.Fatalf("bootstrap sync: %v", err)
	}
	if res1.Mode != "bootstrap" || res1.RecordsApplied != 2 || len(items) != 2 || len(vectors["tmdb:movie:603"]) != 768 {
		t.Fatalf("unexpected bootstrap result: %+v", res1)
	}
	if res1.Shelves == nil || len(res1.Shelves.Shelves["trending:movie"]) != 1 {
		t.Fatalf("expected shelves on bootstrap, got %+v", res1.Shelves)
	}

	// 2. Immediate re-sync: 304 Not Modified -> 0 bytes fetched.
	res2, err := client.Sync(ctx, res1.State, apply)
	if err != nil {
		t.Fatalf("noop sync: %v", err)
	}
	if res2.Mode != "noop" || res2.BytesFetched != 0 || res2.RecordsApplied != 0 {
		t.Fatalf("expected noop 0-byte sync, got %+v", res2)
	}

	// 3. Append Day 1 delta: new movie + metadata-only update (vec_dims=0) + delete Blade Runner.
	mu.Lock()
	vecC := make([]float32, 768)
	vecC[1] = 1.0
	recC, _ := NewUpsertRecord(CatalogItem{ID: "tmdb:movie:335984", Kind: "movie", Title: "Blade Runner 2049", VoteAverage: 8.0}, vecC)
	recUpdate, _ := NewUpsertRecord(CatalogItem{ID: "tmdb:movie:603", Kind: "movie", Title: "The Matrix", VoteAverage: 8.9}, nil)
	recDel, _ := NewDeleteRecord("tmdb:movie:78")
	deltaMeta, err := AppendFrameToFile(catPath, idx, "delta", "2026-12-28", []Record{recC, recUpdate, recDel})
	if err != nil {
		mu.Unlock()
		t.Fatal(err)
	}
	idxRev++
	mu.Unlock()

	res3, err := client.Sync(ctx, res2.State, apply)
	if err != nil {
		t.Fatalf("delta sync: %v", err)
	}
	if res3.Mode != "delta" || res3.BytesFetched != deltaMeta.Len || res3.RecordsApplied != 3 {
		t.Fatalf("expected delta sync of %d bytes / 3 recs, got mode=%s bytes=%d recs=%d",
			deltaMeta.Len, res3.Mode, res3.BytesFetched, res3.RecordsApplied)
	}
	if items["tmdb:movie:603"].VoteAverage != 8.9 || len(vectors["tmdb:movie:603"]) != 768 {
		t.Fatalf("expected rating update to preserve existing 768-D vector, got item=%+v vecLen=%d",
			items["tmdb:movie:603"], len(vectors["tmdb:movie:603"]))
	}
	if _, exists := items["tmdb:movie:78"]; exists {
		t.Fatalf("expected deleted item tmdb:movie:78 to be removed")
	}
	if _, exists := items["tmdb:movie:335984"]; !exists {
		t.Fatalf("expected new item tmdb:movie:335984 to be inserted")
	}

	// 4. Random access single-frame fetch by frame ID.
	var fetchedFrame1 int
	nFrame, nBytes, err := client.FetchFrame(ctx, res3.Index, 1, func(r Record) error {
		fetchedFrame1++
		return nil
	})
	if err != nil || nFrame != 3 || fetchedFrame1 != 3 || nBytes != deltaMeta.Len {
		t.Fatalf("FetchFrame(1) unexpected: n=%d bytes=%d err=%v", nFrame, nBytes, err)
	}

	// 5. Compaction (new epoch) triggers clean re-bootstrap from byte 0.
	mu.Lock()
	_ = os.Remove(catPath)
	idx = &Index{
		Version:    FormatVersion,
		Epoch:      "2027-Q1",
		Model:      "embeddinggemma-300m",
		Dimensions: 768,
		Asset:      "aether-catalog.zst",
	}
	if _, err := AppendFrameToFile(catPath, idx, "base", "2027-01-01", []Record{recA}); err != nil {
		mu.Unlock()
		t.Fatal(err)
	}
	idxRev++
	mu.Unlock()

	res4, err := client.Sync(ctx, res3.State, apply)
	if err != nil {
		t.Fatalf("compaction re-bootstrap sync: %v", err)
	}
	if res4.Mode != "bootstrap" || res4.State.Epoch != "2027-Q1" || res4.RecordsApplied != 1 {
		t.Fatalf("expected clean epoch re-bootstrap, got %+v", res4)
	}
}
