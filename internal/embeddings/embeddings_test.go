package embeddings

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestVectorEncodeDecodeAndDot(t *testing.T) {
	orig := []float32{3, 4, 0}
	raw := EncodeVector(orig)
	if len(raw) != 12 {
		t.Fatalf("expected 12 bytes, got %d", len(raw))
	}
	decoded, err := DecodeVector(raw)
	if err != nil {
		t.Fatalf("DecodeVector error: %v", err)
	}
	if math.Abs(float64(decoded[0]-0.6)) > 1e-5 || math.Abs(float64(decoded[1]-0.8)) > 1e-5 {
		t.Fatalf("unexpected normalized vector: %+v", decoded)
	}
	if sim := Dot(decoded, decoded); math.Abs(float64(sim-1.0)) > 1e-5 {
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

func TestClientAndInMemorySearchAndMultiClusterRecommend(t *testing.T) {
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

	eng, err := NewEngine(nil, "test-secret", EnvDefaults{})
	if err != nil {
		t.Fatalf("NewEngine error: %v", err)
	}
	seedSciFi := uuid.New()
	seedAnime := uuid.New()
	candSciFi := uuid.New()
	candAnime := uuid.New()
	candMid := uuid.New()

	eng.IndexMemoryVector(seedSciFi, "embeddinggemma-300m", []float32{1, 0, 0})
	eng.IndexMemoryVector(seedAnime, "embeddinggemma-300m", []float32{0, 1, 0})
	eng.IndexMemoryVector(candSciFi, "embeddinggemma-300m", []float32{0.96, 0.05, 0})
	eng.IndexMemoryVector(candAnime, "embeddinggemma-300m", []float32{0.05, 0.96, 0})
	eng.IndexMemoryVector(candMid, "embeddinggemma-300m", []float32{0.55, 0.55, 0.6})

	sim := eng.SimilarIDs(context.Background(), seedSciFi, 2)
	if len(sim) != 2 || sim[0].ID != candSciFi {
		t.Fatalf("expected candSciFi as nearest neighbor, got %+v", sim)
	}

	recs := eng.RecommendBySeeds(context.Background(), []uuid.UUID{seedSciFi, seedAnime}, map[uuid.UUID]bool{
		seedSciFi: true,
		seedAnime: true,
	}, 2)
	if len(recs) != 2 {
		t.Fatalf("expected 2 recs, got %d", len(recs))
	}
	gotIDs := map[uuid.UUID]bool{recs[0].ID: true, recs[1].ID: true}
	if !gotIDs[candSciFi] || !gotIDs[candAnime] {
		t.Fatalf("expected multi-cluster recs to favor candSciFi & candAnime over midpoint, got %+v", recs)
	}
}
