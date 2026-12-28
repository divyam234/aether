package embeddings

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	pgvector "github.com/pgvector/pgvector-go"

	gendb "github.com/divyam234/aether/gen/db"
	appdb "github.com/divyam234/aether/internal/db"
)

func TestVectorNormalizeAndDot(t *testing.T) {
	norm := Normalize([]float32{3, 4, 0})
	if math.Abs(float64(norm[0]-0.6)) > 1e-5 || math.Abs(float64(norm[1]-0.8)) > 1e-5 {
		t.Fatalf("unexpected normalized vector: %+v", norm)
	}
	if sim := Dot(norm, norm); math.Abs(float64(sim-1.0)) > 1e-5 {
		t.Fatalf("expected self-dot 1.0, got %f", sim)
	}
}

func TestKMeansMultiClusterSeparation(t *testing.T) {
	// Two orthogonal taste clusters: sci-fi [1,0,0] and rom-com [0,1,0].
	vecs := [][]float32{
		{1, 0.02, 0},
		{0.98, 0.04, 0},
		{0.02, 1, 0},
		{0.04, 0.98, 0},
	}
	centroids := KMeansClusters(vecs, 2)
	if len(centroids) != 2 {
		t.Fatalf("expected 2 centroids, got %d", len(centroids))
	}
	// Centroids should remain nearly orthogonal rather than averaging to [0.7, 0.7, 0].
	if sim := Dot(centroids[0], centroids[1]); sim > 0.25 {
		t.Fatalf("expected well-separated centroids, got cosine sim %f", sim)
	}

	ids := []uuid.UUID{uuid.New(), uuid.New(), uuid.New(), uuid.New()}
	medoids := KMeansMedoids(ids, vecs, []float32{3.0, 1.0, 2.0, 1.0}, 2)
	if len(medoids) != 2 {
		t.Fatalf("expected 2 medoids, got %d", len(medoids))
	}
	if medoids[0].MedoidID == uuid.Nil || medoids[1].MedoidID == uuid.Nil || medoids[0].MedoidID == medoids[1].MedoidID {
		t.Fatalf("expected distinct non-nil medoid IDs, got %+v", medoids)
	}
}

func TestStructuredBuildMediaDocument(t *testing.T) {
	doc := BuildMediaDocument(MediaDoc{
		Kind:        "movie",
		Title:       "Blade Runner",
		Tagline:     "Man has made his match... now it's his problem.",
		ReleaseYear: 1982,
		Rating:      8.1,
		Genres:      []string{"Sci-Fi", "Thriller"},
		Studios:     []string{"Warner Bros."},
		Directors:   []string{"Ridley Scott"},
		Cast:        []string{"Harrison Ford", "Rutger Hauer"},
		Overview:    "A blade runner must pursue and terminate four replicants.",
	})
	for _, want := range []string{"# Overview", "# Attributes", "Era: 1982 (1980s)", "Directors: Ridley Scott", "Cast: Harrison Ford, Rutger Hauer", "# Description"} {
		if !strings.Contains(doc, want) {
			t.Fatalf("expected document to contain %q, got:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "8.1") {
		t.Fatalf("expected raw numeric rating to be omitted from embedding document, got:\n%s", doc)
	}
}

func TestMMRRerankPromotesDiversity(t *testing.T) {
	idTop := uuid.New()
	idNearDup := uuid.New()
	idDiverse := uuid.New()
	cands := []ScoredVector{
		{ID: idTop, Score: 0.95, Vector: []float32{1, 0, 0}},
		{ID: idNearDup, Score: 0.93, Vector: []float32{0.99, 0.05, 0}},
		{ID: idDiverse, Score: 0.85, Vector: []float32{0, 1, 0}},
	}
	got := MMRRerank(cands, 0.6, 2)
	if len(got) != 2 || got[0].ID != idTop || got[1].ID != idDiverse {
		t.Fatalf("expected [idTop, idDiverse] from MMR, got %+v", got)
	}
}

func TestModelSpecificPromptFormatting(t *testing.T) {
	if got := FormatQueryForModel("embeddinggemma-300m", "rainy noir"); !strings.HasPrefix(got, "task: search result | query: ") {
		t.Fatalf("unexpected gemma query format: %q", got)
	}
	if got := FormatDocumentForModel("embeddinggemma-300m", "Blade Runner", "sci-fi"); !strings.Contains(got, "title: Blade Runner") {
		t.Fatalf("unexpected gemma doc format: %q", got)
	}
	if got := FormatQueryForModel("qwen3-embedding-0.6b", "cozy anime"); !strings.HasPrefix(got, "Instruct:") {
		t.Fatalf("unexpected qwen query format: %q", got)
	}
	if got := FormatQueryForModel("bge-small", "heist"); got != "heist" {
		t.Fatalf("unexpected default format: %q", got)
	}
}

func TestClientEndpointTest(t *testing.T) {
	var gotAuth string
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		var body struct {
			Input []string `json:"input"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		data := make([]map[string]any, len(body.Input))
		for i := range body.Input {
			data[i] = map[string]any{
				"index":     i,
				"embedding": []float32{1, 0, 0, float32(i) * 0.1},
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	defer srv.Close()

	client := NewClient()
	dims, _, err := client.Test(context.Background(), srv.URL, "embeddinggemma-300m", "secret-token")
	if err != nil {
		t.Fatalf("Client.Test error: %v", err)
	}
	if dims != 4 || gotPath != "/v1/embeddings" || gotAuth != "Bearer secret-token" {
		t.Fatalf("unexpected test result dims=%d path=%q auth=%q", dims, gotPath, gotAuth)
	}
}

func TestPgvectorSimilarAndMultiClusterRecommend(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv("AETHER_TEST_DATABASE_URL"))
	}
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping pgvector integration test")
	}

	ctx := context.Background()
	store, err := appdb.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect test db: %v", err)
	}
	defer store.Close()

	const testSchema = "aether_emb_test"
	t.Cleanup(func() {
		_, _ = store.Pool.Exec(context.Background(), `DROP SCHEMA IF EXISTS "`+testSchema+`" CASCADE`)
		_ = gendb.ConfigureSchema(appdb.DefaultSchema)
	})
	if err := appdb.MigrateUp(ctx, store.Pool, testSchema); err != nil {
		t.Fatalf("migrate up: %v", err)
	}

	const model = "embeddinggemma-300m"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{
				{"index": 0, "embedding": []float32{0.99, 0.05, 0}},
			},
		})
	}))
	defer srv.Close()

	eng, err := NewEngine(store.Queries, "test-secret", EnvDefaults{
		EndpointURL: srv.URL + "/v1/embeddings",
		Model:       model,
	})
	if err != nil {
		t.Fatalf("NewEngine error: %v", err)
	}

	// Verify VectorChord vchordrq halfvec index was created by migrations.
	var idxDef string
	if err := store.Pool.QueryRow(ctx,
		`SELECT indexdef FROM pg_indexes WHERE schemaname = $1 AND tablename = 'media_embeddings' AND indexname = 'idx_media_embeddings_vchordrq_768'`,
		gendb.CurrentSchema(),
	).Scan(&idxDef); err != nil {
		t.Fatalf("expected vchordrq index on media_embeddings: %v", err)
	}
	if !strings.Contains(strings.ToLower(idxDef), "using vchordrq") {
		t.Fatalf("expected USING vchordrq index, got: %s", idxDef)
	}

	insertItem := func(title, overview string, vec []float32) uuid.UUID {
		id := uuid.New()
		if _, err := store.Pool.Exec(ctx,
			gendb.RenderSchema(`INSERT INTO /* TEMPLATE: schema */media_items (id, kind, title, overview, content_rating_rank) VALUES ($1, 'movie', $2, $3, 10)`),
			id, title, overview,
		); err != nil {
			t.Fatalf("insert media_item %s: %v", title, err)
		}
		t.Cleanup(func() {
			_, _ = store.Pool.Exec(context.Background(), gendb.RenderSchema(`DELETE FROM /* TEMPLATE: schema */media_items WHERE id = $1`), id)
		})
		norm := Normalize(vec)
		if err := store.Queries.UpsertMediaEmbedding(ctx, gendb.UpsertMediaEmbeddingParams{
			MediaItemID: id,
			Model:       model,
			Dimensions:  int32(len(norm)),
			TextHash:    DocumentHash(title),
			Embedding:   pgvector.NewHalfVector(norm),
		}); err != nil {
			t.Fatalf("upsert embedding %s: %v", title, err)
		}
		return id
	}

	seedSciFi := insertItem("pgvec-seed-scifi", "cyberpunk noir detective in rainy neon city", []float32{1, 0, 0})
	seedAnime := insertItem("pgvec-seed-anime", "fantasy journey across magical kingdoms", []float32{0, 1, 0})
	negHorror := insertItem("pgvec-neg-horror", "slasher haunted cabin", []float32{0, 0, 1})
	candSciFi := insertItem("pgvec-cand-scifi", "rainy cyberpunk android mystery", []float32{0.96, 0.05, 0})
	candAnime := insertItem("pgvec-cand-anime", "cozy anime adventure", []float32{0.05, 0.96, 0})
	candHorror := insertItem("pgvec-cand-horror", "haunted cabin sequel", []float32{0.35, 0.0, 0.94})

	sim := eng.SimilarIDs(ctx, seedSciFi, 2)
	if len(sim) != 2 || sim[0].ID != candSciFi {
		t.Fatalf("expected candSciFi as nearest neighbor, got %+v", sim)
	}

	recs := eng.RecommendByProfile(ctx,
		[]SeedSignal{{ID: seedSciFi, Weight: 3.0}, {ID: seedAnime, Weight: 2.5}},
		[]uuid.UUID{negHorror},
		map[uuid.UUID]bool{seedSciFi: true, seedAnime: true},
		2,
	)
	if len(recs) != 2 {
		t.Fatalf("expected 2 recs, got %d", len(recs))
	}
	gotIDs := map[uuid.UUID]bool{recs[0].ID: true, recs[1].ID: true}
	if !gotIDs[candSciFi] || !gotIDs[candAnime] || gotIDs[candHorror] {
		t.Fatalf("expected multi-medoid recs to favor candSciFi & candAnime and avoid candHorror, got %+v", recs)
	}
	if recs[0].MedoidID == nil {
		t.Fatalf("expected MedoidID on semantic pick, got %+v", recs[0])
	}

	_, hits, err := eng.VibeSearch(ctx, "rainy cyberpunk noir", "movie", 100, 2)
	if err != nil {
		t.Fatalf("VibeSearch error: %v", err)
	}
	if len(hits) != 2 || (hits[0].Item.ID != seedSciFi && hits[0].Item.ID != candSciFi) {
		t.Fatalf("expected sci-fi hit first from HybridVibeSearch, got %+v", hits)
	}
}
