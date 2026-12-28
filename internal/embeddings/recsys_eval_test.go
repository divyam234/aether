package embeddings

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	pgvector "github.com/pgvector/pgvector-go"

	gendb "github.com/divyam234/aether/gen/db"
	appdb "github.com/divyam234/aether/internal/db"
)

type evalItem struct {
	ID      uuid.UUID
	Title   string
	Cluster string
	Vector  []float32
}

type evalInteraction struct {
	ItemID    uuid.UUID
	Timestamp time.Time
	Weight    float32
	Negative  bool
}

type evalMetrics struct {
	NDCG10          float64
	HitRate10       float64
	Recall10        float64
	ILD10           float64
	DislikedInTop10 int
}

func computeEvalMetrics(ranked []ScoredVector, relevant map[uuid.UUID]bool, disliked map[uuid.UUID]bool, k int) evalMetrics {
	if len(ranked) > k {
		ranked = ranked[:k]
	}
	var dcg float64
	hits := 0
	dislikedCount := 0
	for i, item := range ranked {
		if relevant[item.ID] {
			hits++
			dcg += 1.0 / math.Log2(float64(i+2))
		}
		if disliked[item.ID] {
			dislikedCount++
		}
	}
	idealK := len(relevant)
	if idealK > k {
		idealK = k
	}
	var idcg float64
	for i := 0; i < idealK; i++ {
		idcg += 1.0 / math.Log2(float64(i+2))
	}
	ndcg := 0.0
	if idcg > 0 {
		ndcg = dcg / idcg
	}
	hitRate := 0.0
	if hits > 0 {
		hitRate = 1.0
	}
	recall := 0.0
	if len(relevant) > 0 {
		recall = float64(hits) / float64(len(relevant))
	}

	// Intra-List Diversity (ILD@K): mean pairwise cosine distance (1 - cos(v_i, v_j)).
	var distSum float64
	pairs := 0
	for i := 0; i < len(ranked); i++ {
		vi := Normalize(ranked[i].Vector)
		for j := i + 1; j < len(ranked); j++ {
			vj := Normalize(ranked[j].Vector)
			sim := float64(Dot(vi, vj))
			if sim > 1 {
				sim = 1
			}
			if sim < -1 {
				sim = -1
			}
			distSum += 1.0 - sim
			pairs++
		}
	}
	ild := 0.0
	if pairs > 0 {
		ild = distSum / float64(pairs)
	}

	return evalMetrics{
		NDCG10:          ndcg,
		HitRate10:       hitRate,
		Recall10:        recall,
		ILD10:           ild,
		DislikedInTop10: dislikedCount,
	}
}

// TestRecSysEval implements Phase 4 offline evaluation:
//  1. Global Temporal Split (GTS) replay comparing single-centroid baseline vs.
//     multi-medoid + per-item negative cosine steering + MMR (lambda=0.6) on
//     NDCG@10, HitRate@10 / Recall@10, ILD@10, and disliked-cluster leakage.
//  2. Curated vibe/title/director hybrid RRF regression suite + VectorChord
//     768-D halfvec vchordrq + profile_media_feedback persistence when
//     TEST_DATABASE_URL is configured.
func TestRecSysEval(t *testing.T) {
	t.Run("GlobalTemporalSplit_MultiMedoidMMR_vs_SingleCentroid", func(t *testing.T) {
		// 12-D normalized semantic space:
		//   dims 0..2  = Cyberpunk / Sci-Fi Noir
		//   dims 3..5  = Cozy Fantasy Anime
		//   dims 6..8  = Slasher Horror (disliked)
		//   dims 9..11 = Generic Midpoint Distractors
		mkItem := func(title, cluster string, raw []float32) evalItem {
			return evalItem{
				ID:      uuid.New(),
				Title:   title,
				Cluster: cluster,
				Vector:  Normalize(raw),
			}
		}

		// Cluster A: Cyberpunk / Sci-Fi Noir
		sciTrain1 := mkItem("Blade Runner", "scifi", []float32{0.96, 0.24, 0.12, 0, 0, 0, 0, 0, 0, 0, 0, 0})
		sciTrain2 := mkItem("Ghost in the Shell", "scifi", []float32{0.92, 0.34, 0.16, 0, 0, 0, 0, 0, 0, 0, 0, 0})
		sciHold1 := mkItem("Blade Runner 2049", "scifi", []float32{0.95, 0.26, 0.14, 0, 0, 0, 0, 0, 0, 0, 0, 0})
		sciHold2 := mkItem("Ex Machina", "scifi", []float32{0.88, 0.38, 0.24, 0, 0, 0, 0, 0, 0, 0, 0, 0})
		sciHold3 := mkItem("Arrival", "scifi", []float32{0.84, 0.44, 0.28, 0, 0, 0, 0, 0, 0, 0, 0, 0})
		sciHold4 := mkItem("Akira", "scifi", []float32{0.90, 0.30, 0.22, 0.10, 0, 0, 0, 0, 0, 0, 0, 0})
		sciNearDup := mkItem("Blade Runner: Director's Cut", "scifi_dup", []float32{0.96, 0.25, 0.13, 0, 0, 0, 0, 0, 0, 0, 0, 0})

		// Cluster B: Cozy Fantasy Anime
		aniTrain1 := mkItem("Frieren: Beyond Journey's End", "anime", []float32{0, 0, 0, 0.96, 0.24, 0.12, 0, 0, 0, 0, 0, 0})
		aniTrain2 := mkItem("Mushishi", "anime", []float32{0, 0, 0, 0.92, 0.34, 0.16, 0, 0, 0, 0, 0, 0})
		aniHold1 := mkItem("Spirited Away", "anime", []float32{0, 0, 0, 0.95, 0.26, 0.14, 0, 0, 0, 0, 0, 0})
		aniHold2 := mkItem("Natsume's Book of Friends", "anime", []float32{0, 0, 0, 0.89, 0.38, 0.22, 0, 0, 0, 0, 0, 0})
		aniHold3 := mkItem("Kino's Journey", "anime", []float32{0, 0, 0, 0.85, 0.42, 0.26, 0, 0, 0, 0, 0, 0})
		aniHold4 := mkItem("Delicious in Dungeon", "anime", []float32{0, 0, 0, 0.90, 0.32, 0.20, 0, 0, 0, 0, 0, 0})

		// Cluster C: Slasher Horror (disliked before cutoff)
		horTrainNeg := mkItem("Cabin Slasher", "horror", []float32{0, 0, 0, 0, 0, 0, 0.96, 0.24, 0.12, 0, 0, 0})
		// Bridge horror items that share sci-fi/anime overlap to stress negative cosine penalty
		horCand1 := mkItem("Space Slasher", "horror", []float32{0.58, 0.14, 0.05, 0, 0, 0, 0.78, 0.18, 0.08, 0, 0, 0})
		horCand2 := mkItem("Cursed Woods II", "horror", []float32{0, 0, 0, 0.54, 0.14, 0.05, 0.80, 0.18, 0.08, 0, 0, 0})
		horCand3 := mkItem("Midnight Gore", "horror", []float32{0.35, 0.10, 0, 0.35, 0.10, 0, 0.84, 0.20, 0.08, 0, 0, 0})

		// Cluster D: Midpoint distractors sitting between Sci-Fi and Anime (classic single-centroid trap!)
		mid1 := mkItem("Generic Sci-Fi Fantasy Mashup 1", "midpoint", []float32{0.68, 0.18, 0.08, 0.68, 0.18, 0.08, 0, 0, 0, 0.05, 0, 0})
		mid2 := mkItem("Generic Sci-Fi Fantasy Mashup 2", "midpoint", []float32{0.66, 0.20, 0.10, 0.66, 0.20, 0.10, 0, 0, 0, 0.10, 0.05, 0})
		mid3 := mkItem("Generic Sci-Fi Fantasy Mashup 3", "midpoint", []float32{0.64, 0.22, 0.10, 0.64, 0.22, 0.10, 0, 0, 0, 0.12, 0.08, 0})
		mid4 := mkItem("Generic Sci-Fi Fantasy Mashup 4", "midpoint", []float32{0.62, 0.22, 0.10, 0.62, 0.22, 0.10, 0, 0, 0, 0.14, 0.10, 0.05})
		mid5 := mkItem("Generic Sci-Fi Fantasy Mashup 5", "midpoint", []float32{0.60, 0.24, 0.10, 0.60, 0.24, 0.10, 0, 0, 0, 0.18, 0.10, 0.06})
		mid6 := mkItem("Generic Sci-Fi Fantasy Mashup 6", "midpoint", []float32{0.58, 0.24, 0.12, 0.58, 0.24, 0.12, 0, 0, 0, 0.20, 0.12, 0.08})

		catalog := []evalItem{
			sciTrain1, sciTrain2, sciHold1, sciHold2, sciHold3, sciHold4, sciNearDup,
			aniTrain1, aniTrain2, aniHold1, aniHold2, aniHold3, aniHold4,
			horTrainNeg, horCand1, horCand2, horCand3,
			mid1, mid2, mid3, mid4, mid5, mid6,
		}
		byID := make(map[uuid.UUID]evalItem, len(catalog))
		for _, it := range catalog {
			byID[it.ID] = it
		}

		// Global Temporal Split cutoff: T_cut = 2026-06-01T00:00:00Z
		tCut := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
		events := []evalInteraction{
			// Training window (< T_cut)
			{ItemID: sciTrain1.ID, Timestamp: tCut.AddDate(0, 0, -20), Weight: 3.0},
			{ItemID: sciTrain2.ID, Timestamp: tCut.AddDate(0, 0, -10), Weight: 2.5},
			{ItemID: aniTrain1.ID, Timestamp: tCut.AddDate(0, 0, -14), Weight: 3.0},
			{ItemID: aniTrain2.ID, Timestamp: tCut.AddDate(0, 0, -5), Weight: 2.5},
			{ItemID: horTrainNeg.ID, Timestamp: tCut.AddDate(0, 0, -7), Weight: 1.0, Negative: true},
			// Future holdout window (>= T_cut)
			{ItemID: sciHold1.ID, Timestamp: tCut.AddDate(0, 0, 2), Weight: 3.0},
			{ItemID: aniHold1.ID, Timestamp: tCut.AddDate(0, 0, 4), Weight: 3.0},
			{ItemID: sciHold2.ID, Timestamp: tCut.AddDate(0, 0, 6), Weight: 2.5},
			{ItemID: aniHold2.ID, Timestamp: tCut.AddDate(0, 0, 8), Weight: 2.5},
			{ItemID: sciHold3.ID, Timestamp: tCut.AddDate(0, 0, 11), Weight: 2.0},
			{ItemID: aniHold3.ID, Timestamp: tCut.AddDate(0, 0, 13), Weight: 2.0},
			{ItemID: sciHold4.ID, Timestamp: tCut.AddDate(0, 0, 15), Weight: 2.0},
			{ItemID: aniHold4.ID, Timestamp: tCut.AddDate(0, 0, 18), Weight: 2.0},
		}

		seen := make(map[uuid.UUID]bool)
		var posIDs []uuid.UUID
		var posVecs [][]float32
		var posWeights []float32
		var negVecs [][]float32
		holdoutRelevant := make(map[uuid.UUID]bool)
		for _, ev := range events {
			if ev.Timestamp.Before(tCut) {
				seen[ev.ItemID] = true
				if ev.Negative {
					negVecs = append(negVecs, byID[ev.ItemID].Vector)
				} else {
					posIDs = append(posIDs, ev.ItemID)
					posVecs = append(posVecs, byID[ev.ItemID].Vector)
					posWeights = append(posWeights, ev.Weight)
				}
			} else if !ev.Negative {
				holdoutRelevant[ev.ItemID] = true
			}
		}

		dislikedCluster := map[uuid.UUID]bool{
			horCand1.ID: true,
			horCand2.ID: true,
			horCand3.ID: true,
		}

		// Candidate pool: unseen items only.
		var unseen []evalItem
		for _, it := range catalog {
			if !seen[it.ID] {
				unseen = append(unseen, it)
			}
		}

		// 1. Baseline: Single-centroid cosine ranking (no negative steering, no MMR).
		singleCluster := KMeansMedoids(posIDs, posVecs, posWeights, 1)
		singleCentroid := singleCluster[0].Centroid
		baselineRanked := make([]ScoredVector, 0, len(unseen))
		for _, cand := range unseen {
			baselineRanked = append(baselineRanked, ScoredVector{
				ID:     cand.ID,
				Score:  Dot(cand.Vector, singleCentroid),
				Vector: cand.Vector,
			})
		}
		sort.Slice(baselineRanked, func(i, j int) bool {
			return baselineRanked[i].Score > baselineRanked[j].Score
		})
		baseMetrics := computeEvalMetrics(baselineRanked, holdoutRelevant, dislikedCluster, 10)

		// 2. AETHER Multi-Medoid (k=2) + Per-Item Negative Steering + MMR (lambda=0.6).
		medoids := KMeansMedoids(posIDs, posVecs, posWeights, 2)
		const negThreshold float32 = 0.55
		const negAlpha float32 = 0.45
		aetherPool := make([]ScoredVector, 0, len(unseen))
		for _, cand := range unseen {
			bestScore := float32(-2.0)
			bestCluster := 0
			var bestMedoid *uuid.UUID
			for idx, m := range medoids {
				s := Dot(cand.Vector, m.Centroid)
				if s > bestScore {
					bestScore = s
					bestCluster = idx
					mid := m.MedoidID
					bestMedoid = &mid
				}
			}
			var maxNeg float32
			for _, nv := range negVecs {
				if ns := Dot(cand.Vector, nv); ns > maxNeg {
					maxNeg = ns
				}
			}
			if maxNeg > negThreshold {
				bestScore -= negAlpha * (maxNeg - negThreshold)
			}
			aetherPool = append(aetherPool, ScoredVector{
				ID:         cand.ID,
				Score:      bestScore,
				ClusterIdx: bestCluster,
				MedoidID:   bestMedoid,
				Vector:     cand.Vector,
			})
		}
		sort.Slice(aetherPool, func(i, j int) bool {
			return aetherPool[i].Score > aetherPool[j].Score
		})
		aetherRanked := MMRRerank(aetherPool, 0.6, 10)
		aetherMetrics := computeEvalMetrics(aetherRanked, holdoutRelevant, dislikedCluster, 10)

		t.Logf("\n=== AETHER RecSys Offline Eval (Global Temporal Split, K=10) ===\n"+
			"%-34s | NDCG@10 | HitRate@10 | Recall@10 | ILD@10 | Disliked@10\n"+
			"%-34s |  %.4f |     %.4f |    %.4f | %.4f | %d\n"+
			"%-34s |  %.4f |     %.4f |    %.4f | %.4f | %d",
			"Ranker",
			"Single-Centroid Baseline", baseMetrics.NDCG10, baseMetrics.HitRate10, baseMetrics.Recall10, baseMetrics.ILD10, baseMetrics.DislikedInTop10,
			"Multi-Medoid + NegSteer + MMR(0.6)", aetherMetrics.NDCG10, aetherMetrics.HitRate10, aetherMetrics.Recall10, aetherMetrics.ILD10, aetherMetrics.DislikedInTop10,
		)

		if aetherMetrics.NDCG10 <= baseMetrics.NDCG10 {
			t.Fatalf("expected Multi-Medoid+MMR NDCG@10 (%.4f) > Single-Centroid Baseline (%.4f)", aetherMetrics.NDCG10, baseMetrics.NDCG10)
		}
		if aetherMetrics.Recall10 <= baseMetrics.Recall10 {
			t.Fatalf("expected Multi-Medoid+MMR Recall@10 (%.4f) > Single-Centroid Baseline (%.4f)", aetherMetrics.Recall10, baseMetrics.Recall10)
		}
		if aetherMetrics.ILD10 <= baseMetrics.ILD10 {
			t.Fatalf("expected Multi-Medoid+MMR ILD@10 (%.4f) > Single-Centroid Baseline (%.4f)", aetherMetrics.ILD10, baseMetrics.ILD10)
		}
		if aetherMetrics.DislikedInTop10 != 0 {
			t.Fatalf("expected 0 disliked-cluster items in top-10, got %d", aetherMetrics.DislikedInTop10)
		}
	})

	t.Run("HybridRRF_VectorChord_RegressionSuite", func(t *testing.T) {
		dsn := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
		if dsn == "" {
			dsn = strings.TrimSpace(os.Getenv("AETHER_TEST_DATABASE_URL"))
		}
		if dsn == "" {
			t.Skip("TEST_DATABASE_URL not set; skipping VectorChord hybrid regression suite")
		}

		ctx := context.Background()
		store, err := appdb.Connect(ctx, dsn)
		if err != nil {
			t.Fatalf("connect test db: %v", err)
		}
		defer store.Close()

		const testSchema = "aether_recsys_test"
		t.Cleanup(func() {
			_, _ = store.Pool.Exec(context.Background(), `DROP SCHEMA IF EXISTS "`+testSchema+`" CASCADE`)
			_ = gendb.ConfigureSchema(appdb.DefaultSchema)
		})
		if err := appdb.MigrateUp(ctx, store.Pool, testSchema); err != nil {
			t.Fatalf("migrate up: %v", err)
		}

		const model = "embeddinggemma-300m"
		const dims = 768

		makeVec768 := func(w0, w1, w2, w3 float32) []float32 {
			v := make([]float32, dims)
			v[0], v[1], v[2], v[3] = w0, w1, w2, w3
			return Normalize(v)
		}

		// Stub embedding server maps each regression query to a deterministic 768-D vector.
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Input []string `json:"input"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			q := ""
			if len(body.Input) > 0 {
				q = strings.ToLower(body.Input[0])
			}
			var vec []float32
			switch {
			case strings.Contains(q, "solaris"):
				// Intentionally ambiguous dense vector between sci-fi and space drama
				// so lexical RRF must lift the exact title "Solaris" to #1.
				vec = makeVec768(0.75, 0.65, 0, 0)
			case strings.Contains(q, "villeneuve") || strings.Contains(q, "arrakis"):
				vec = makeVec768(0.70, 0.70, 0.15, 0)
			default:
				// Pure vibe query: rainy neon cyberpunk noir
				vec = makeVec768(0.98, 0.12, 0, 0)
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{
					{"index": 0, "embedding": vec},
				},
			})
		}))
		defer srv.Close()

		eng, err := NewEngine(store.Queries, "eval-secret", EnvDefaults{
			EndpointURL: srv.URL + "/v1/embeddings",
			Model:       model,
		})
		if err != nil {
			t.Fatalf("NewEngine error: %v", err)
		}

		insertCatalogItem := func(title, overview string, vec []float32) uuid.UUID {
			id := uuid.New()
			if _, err := store.Pool.Exec(ctx,
				gendb.RenderSchema(`INSERT INTO /* TEMPLATE: schema */media_items (id, kind, title, overview, content_rating_rank, search_vector) VALUES ($1, 'movie', $2, $3, 10, setweight(to_tsvector('english', $2), 'A') || setweight(to_tsvector('english', $3), 'B'))`),
				id, title, overview,
			); err != nil {
				t.Fatalf("insert media_item %s: %v", title, err)
			}
			t.Cleanup(func() {
				_, _ = store.Pool.Exec(context.Background(), gendb.RenderSchema(`DELETE FROM /* TEMPLATE: schema */media_items WHERE id = $1`), id)
			})
			if err := store.Queries.UpsertMediaEmbedding(ctx, gendb.UpsertMediaEmbeddingParams{
				MediaItemID: id,
				Model:       model,
				Dimensions:  dims,
				TextHash:    DocumentHash(title),
				Embedding:   pgvector.NewHalfVector(vec),
			}); err != nil {
				t.Fatalf("upsert embedding %s: %v", title, err)
			}
			return id
		}

		idBladeRunner := insertCatalogItem(
			"Eval Blade Runner",
			"Rainy neon cyberpunk detective hunting rogue replicants in a noir megacity.",
			makeVec768(0.99, 0.10, 0, 0),
		)
		idGenericSpace := insertCatalogItem(
			"Eval Orbital Drift",
			"A philosophical deep space voyage around an alien ocean world.",
			makeVec768(0.76, 0.65, 0, 0),
		)
		idSolaris := insertCatalogItem(
			"Solaris",
			"A psychologist investigates a mysterious oceanic planet orbiting a distant star.",
			makeVec768(0.68, 0.72, 0.12, 0),
		)
		idDune := insertCatalogItem(
			"Dune: Part Two",
			"Directed by Denis Villeneuve. Paul Atreides unites with the Fremen on desert planet Arrakis for spice.",
			makeVec768(0.62, 0.74, 0.25, 0),
		)
		_ = insertCatalogItem(
			"Eval Cozy Tea",
			"Quiet pastoral slice of life in a mountain village.",
			makeVec768(0, 0, 0.98, 0.15),
		)

		// Regression 1: Vibe query hits cyberpunk noir at #1.
		_, vibeHits, err := eng.VibeSearch(ctx, "rainy neon cyberpunk detective", "movie", 100, 5)
		if err != nil {
			t.Fatalf("vibe regression error: %v", err)
		}
		if len(vibeHits) == 0 || vibeHits[0].Item.ID != idBladeRunner {
			t.Fatalf("vibe regression: expected Eval Blade Runner at #1, got %+v", vibeHits)
		}

		// Regression 2: Exact title query ("Solaris") promoted to #1 by Hybrid RRF
		// even though Eval Orbital Drift is closer in dense vector space.
		_, titleHits, err := eng.VibeSearch(ctx, "Solaris", "movie", 100, 5)
		if err != nil {
			t.Fatalf("title regression error: %v", err)
		}
		if len(titleHits) == 0 || titleHits[0].Item.ID != idSolaris {
			t.Fatalf("title regression: expected Solaris at #1 via Hybrid RRF (beating %s), got %+v", idGenericSpace, titleHits)
		}

		// Regression 3: Director + keyword query ("Villeneuve Arrakis") promoted to #1.
		_, dirHits, err := eng.VibeSearch(ctx, "Villeneuve Arrakis", "movie", 100, 5)
		if err != nil {
			t.Fatalf("director regression error: %v", err)
		}
		if len(dirHits) == 0 || dirHits[0].Item.ID != idDune {
			t.Fatalf("director regression: expected Dune: Part Two at #1 via Hybrid RRF, got %+v", dirHits)
		}

		// Regression 4: Verify EXPLAIN on 768-D halfvec cosine query executes cleanly with VectorChord.
		qVec := pgvector.NewHalfVector(makeVec768(0.98, 0.12, 0, 0))
		rows, err := store.Pool.Query(ctx,
			gendb.RenderSchema(`EXPLAIN SELECT media_item_id FROM /* TEMPLATE: schema */media_embeddings WHERE dimensions = 768 ORDER BY (embedding::halfvec(768)) <=> $1::halfvec(768) LIMIT 5`),
			qVec,
		)
		if err != nil {
			t.Fatalf("EXPLAIN halfvec(768) query failed: %v", err)
		}
		var planLines []string
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err == nil {
				planLines = append(planLines, line)
			}
		}
		rows.Close()
		if len(planLines) == 0 {
			t.Fatalf("expected non-empty EXPLAIN plan")
		}
		t.Logf("Hybrid RRF regression suite passed (3/3 @1). EXPLAIN:\n%s", strings.Join(planLines, "\n"))

		// Regression 5: End-to-end profile_media_feedback CRUD persistence.
		userID := uuid.New()
		profileID := uuid.New()
		if _, err := store.Pool.Exec(ctx,
			gendb.RenderSchema(`INSERT INTO /* TEMPLATE: schema */users (id, username, email, password_hash, role) VALUES ($1, $2, $3, 'hash', 'admin')`),
			userID, "eval_"+userID.String()[:8], "eval_"+userID.String()[:8]+"@example.com",
		); err != nil {
			t.Fatalf("insert test user: %v", err)
		}
		t.Cleanup(func() {
			_, _ = store.Pool.Exec(context.Background(), gendb.RenderSchema(`DELETE FROM /* TEMPLATE: schema */users WHERE id = $1`), userID)
		})
		if _, err := store.Pool.Exec(ctx,
			gendb.RenderSchema(`INSERT INTO /* TEMPLATE: schema */profiles (id, user_id, name) VALUES ($1, $2, 'EvalProfile')`),
			profileID, userID,
		); err != nil {
			t.Fatalf("insert test profile: %v", err)
		}

		if err := store.Queries.UpsertProfileMediaFeedback(ctx, gendb.UpsertProfileMediaFeedbackParams{
			ProfileID:   profileID,
			MediaItemID: idBladeRunner,
			Feedback:    "liked",
		}); err != nil {
			t.Fatalf("UpsertProfileMediaFeedback: %v", err)
		}
		gotFb, err := store.Queries.GetProfileMediaFeedback(ctx, gendb.GetProfileMediaFeedbackParams{
			ProfileID:   profileID,
			MediaItemID: idBladeRunner,
		})
		if err != nil || gotFb != "liked" {
			t.Fatalf("expected feedback 'liked', got %q (err=%v)", gotFb, err)
		}
		if err := store.Queries.UpsertProfileMediaFeedback(ctx, gendb.UpsertProfileMediaFeedbackParams{
			ProfileID:   profileID,
			MediaItemID: idBladeRunner,
			Feedback:    "disliked",
		}); err != nil {
			t.Fatalf("UpsertProfileMediaFeedback update: %v", err)
		}
		gotFb, err = store.Queries.GetProfileMediaFeedback(ctx, gendb.GetProfileMediaFeedbackParams{
			ProfileID:   profileID,
			MediaItemID: idBladeRunner,
		})
		if err != nil || gotFb != "disliked" {
			t.Fatalf("expected updated feedback 'disliked', got %q (err=%v)", gotFb, err)
		}
		if err := store.Queries.DeleteProfileMediaFeedback(ctx, gendb.DeleteProfileMediaFeedbackParams{
			ProfileID:   profileID,
			MediaItemID: idBladeRunner,
		}); err != nil {
			t.Fatalf("DeleteProfileMediaFeedback: %v", err)
		}
		if _, err := store.Queries.GetProfileMediaFeedback(ctx, gendb.GetProfileMediaFeedbackParams{
			ProfileID:   profileID,
			MediaItemID: idBladeRunner,
		}); err == nil {
			t.Fatalf("expected error after deleting feedback, got nil")
		}
	})
}
