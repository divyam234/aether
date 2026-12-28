package embeddings

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"strings"

	"github.com/google/uuid"
)

type MediaDoc struct {
	Kind          string
	Title         string
	OriginalTitle string
	Overview      string
	Tagline       string
	ReleaseYear   int32
	Rating        float64
	Genres        []string
	Studios       []string
	Directors     []string
	Cast          []string
}

type SeedSignal struct {
	ID     uuid.UUID
	Weight float32
}

type ClusterMedoid struct {
	Centroid []float32
	MedoidID uuid.UUID
	Weight   float32
}

type ScoredVector struct {
	ID         uuid.UUID
	Score      float32
	ClusterIdx int
	MedoidID   *uuid.UUID
	Vector     []float32
}

func Normalize(vec []float32) []float32 {
	out := make([]float32, len(vec))
	var sum float64
	for _, v := range vec {
		sum += float64(v) * float64(v)
	}
	if sum == 0 {
		return out
	}
	inv := float32(1.0 / math.Sqrt(sum))
	for i, v := range vec {
		out[i] = v * inv
	}
	return out
}

func Dot(a, b []float32) float32 {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	var sum float32
	for i := 0; i < n; i++ {
		sum += a[i] * b[i]
	}
	return sum
}

// KMeansMedoids runs deterministic farthest-point-seeded weighted spherical k-means
// on L2-normalized vectors, returning each cluster's normalized centroid and the
// actual seed item (medoid) closest to that centroid for explainable recommendations.
func KMeansMedoids(ids []uuid.UUID, vectors [][]float32, weights []float32, maxK int) []ClusterMedoid {
	if len(vectors) == 0 || maxK <= 0 {
		return nil
	}
	dim := len(vectors[0])
	if dim == 0 {
		return nil
	}

	type entry struct {
		id     uuid.UUID
		vec    []float32
		weight float32
	}
	items := make([]entry, 0, len(vectors))
	for i, v := range vectors {
		if len(v) != dim {
			continue
		}
		var id uuid.UUID
		if i < len(ids) {
			id = ids[i]
		}
		w := float32(1.0)
		if i < len(weights) && weights[i] > 0 {
			w = weights[i]
		}
		items = append(items, entry{id: id, vec: Normalize(v), weight: w})
	}
	if len(items) == 0 {
		return nil
	}

	k := maxK
	if len(items) < k {
		k = len(items)
	}

	pickMedoid := func(centroid []float32, memberIdxs []int) (uuid.UUID, float32) {
		var bestID uuid.UUID
		var bestScore float32 = -2.0
		var totalW float32
		for _, idx := range memberIdxs {
			it := items[idx]
			totalW += it.weight
			sim := Dot(it.vec, centroid)
			if sim > bestScore {
				bestScore = sim
				bestID = it.id
			}
		}
		return bestID, totalW
	}

	if k == 1 {
		avg := make([]float32, dim)
		memberIdxs := make([]int, len(items))
		for i, it := range items {
			memberIdxs[i] = i
			for j := 0; j < dim; j++ {
				avg[j] += it.vec[j] * it.weight
			}
		}
		c := Normalize(avg)
		medoidID, totalW := pickMedoid(c, memberIdxs)
		return []ClusterMedoid{{Centroid: c, MedoidID: medoidID, Weight: totalW}}
	}

	// Deterministic farthest-point seeding anchored on the highest-weight seed.
	startIdx := 0
	for i := 1; i < len(items); i++ {
		if items[i].weight > items[startIdx].weight {
			startIdx = i
		}
	}
	centroids := make([][]float32, 0, k)
	c0 := make([]float32, dim)
	copy(c0, items[startIdx].vec)
	centroids = append(centroids, c0)

	for len(centroids) < k {
		bestIdx := 0
		var bestMinSim float32 = 2.0
		for i, it := range items {
			var maxSim float32 = -2.0
			for _, c := range centroids {
				if sim := Dot(it.vec, c); sim > maxSim {
					maxSim = sim
				}
			}
			if maxSim < bestMinSim {
				bestMinSim = maxSim
				bestIdx = i
			}
		}
		next := make([]float32, dim)
		copy(next, items[bestIdx].vec)
		centroids = append(centroids, next)
	}

	assign := make([]int, len(items))
	for iter := 0; iter < 12; iter++ {
		changed := false
		for i, it := range items {
			bestC := 0
			bestSim := Dot(it.vec, centroids[0])
			for c := 1; c < k; c++ {
				if sim := Dot(it.vec, centroids[c]); sim > bestSim {
					bestSim = sim
					bestC = c
				}
			}
			if assign[i] != bestC {
				assign[i] = bestC
				changed = true
			}
		}
		sums := make([][]float32, k)
		counts := make([]int, k)
		for c := 0; c < k; c++ {
			sums[c] = make([]float32, dim)
		}
		for i, it := range items {
			c := assign[i]
			counts[c]++
			for j := 0; j < dim; j++ {
				sums[c][j] += it.vec[j] * it.weight
			}
		}
		for c := 0; c < k; c++ {
			if counts[c] > 0 {
				centroids[c] = Normalize(sums[c])
			}
		}
		if !changed && iter > 0 {
			break
		}
	}

	members := make([][]int, k)
	for i, c := range assign {
		members[c] = append(members[c], i)
	}
	out := make([]ClusterMedoid, 0, k)
	for c := 0; c < k; c++ {
		if len(members[c]) == 0 {
			continue
		}
		medoidID, totalW := pickMedoid(centroids[c], members[c])
		out = append(out, ClusterMedoid{
			Centroid: centroids[c],
			MedoidID: medoidID,
			Weight:   totalW,
		})
	}
	return out
}

// KMeansClusters runs deterministic farthest-point-seeded spherical k-means
// on L2-normalized vectors so multi-genre taste profiles stay separated.
func KMeansClusters(vectors [][]float32, maxK int) [][]float32 {
	clusters := KMeansMedoids(nil, vectors, nil, maxK)
	if len(clusters) == 0 {
		return nil
	}
	out := make([][]float32, len(clusters))
	for i, c := range clusters {
		out[i] = c.Centroid
	}
	return out
}

// MMRRerank selects up to limit items using Maximal Marginal Relevance:
// argmax [ lambda * rel(i) - (1 - lambda) * max_{j in S} cos(v_i, v_j) ].
// Slot 1 is pinned to the highest-relevance candidate.
func MMRRerank(candidates []ScoredVector, lambda float32, limit int) []ScoredVector {
	if len(candidates) == 0 || limit <= 0 {
		return nil
	}
	if lambda <= 0 || lambda > 1 {
		lambda = 0.6
	}
	n := len(candidates)
	if limit > n {
		limit = n
	}

	// Normalize vectors once for fast cosine dot products.
	normVecs := make([][]float32, n)
	for i, c := range candidates {
		if len(c.Vector) > 0 {
			normVecs[i] = Normalize(c.Vector)
		}
	}

	used := make([]bool, n)
	selected := make([]ScoredVector, 0, limit)
	selectedIdxs := make([]int, 0, limit)

	// Pin slot 1 to the highest-relevance candidate.
	bestFirst := 0
	for i := 1; i < n; i++ {
		if candidates[i].Score > candidates[bestFirst].Score {
			bestFirst = i
		}
	}
	used[bestFirst] = true
	selected = append(selected, candidates[bestFirst])
	selectedIdxs = append(selectedIdxs, bestFirst)

	for len(selected) < limit {
		bestIdx := -1
		var bestMMR float32 = -math.MaxFloat32
		for i := 0; i < n; i++ {
			if used[i] {
				continue
			}
			var maxSim float32
			if len(normVecs[i]) > 0 {
				for _, sIdx := range selectedIdxs {
					if len(normVecs[sIdx]) == len(normVecs[i]) {
						if sim := Dot(normVecs[i], normVecs[sIdx]); sim > maxSim {
							maxSim = sim
						}
					}
				}
			}
			mmr := lambda*candidates[i].Score - (1.0-lambda)*maxSim
			if mmr > bestMMR {
				bestMMR = mmr
				bestIdx = i
			}
		}
		if bestIdx < 0 {
			break
		}
		used[bestIdx] = true
		selected = append(selected, candidates[bestIdx])
		selectedIdxs = append(selectedIdxs, bestIdx)
	}
	return selected
}

func BuildMediaDocument(doc MediaDoc) string {
	var b strings.Builder
	kindLabel := "Movie"
	if doc.Kind == "series" {
		kindLabel = "Series"
	}

	b.WriteString("# Overview\n")
	b.WriteString("Title: ")
	b.WriteString(strings.TrimSpace(doc.Title))
	if orig := strings.TrimSpace(doc.OriginalTitle); orig != "" && !strings.EqualFold(orig, doc.Title) {
		b.WriteString("\nOriginal Title: ")
		b.WriteString(orig)
	}
	if tag := strings.TrimSpace(doc.Tagline); tag != "" {
		b.WriteString("\nTagline: ")
		b.WriteString(tag)
	}

	b.WriteString("\n\n# Attributes\nType: ")
	b.WriteString(kindLabel)
	if doc.ReleaseYear > 0 {
		decade := (doc.ReleaseYear / 10) * 10
		b.WriteString(fmt.Sprintf("\nEra: %d (%ds)", doc.ReleaseYear, decade))
	}
	if len(doc.Genres) > 0 {
		b.WriteString("\nGenres: ")
		b.WriteString(strings.Join(doc.Genres, ", "))
	}
	if len(doc.Studios) > 0 {
		b.WriteString("\nStudios: ")
		b.WriteString(strings.Join(doc.Studios, ", "))
	}
	if len(doc.Directors) > 0 {
		b.WriteString("\nDirectors: ")
		b.WriteString(strings.Join(doc.Directors, ", "))
	}
	if len(doc.Cast) > 0 {
		b.WriteString("\nCast: ")
		b.WriteString(strings.Join(doc.Cast, ", "))
	}

	if ov := strings.TrimSpace(doc.Overview); ov != "" {
		b.WriteString("\n\n# Description\n")
		b.WriteString(ov)
	}
	return b.String()
}

func DocumentHash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func FormatQueryForModel(model, query string) string {
	lower := strings.ToLower(model)
	q := strings.TrimSpace(query)
	switch {
	case strings.Contains(lower, "gemma"):
		return "task: search result | query: " + q
	case strings.Contains(lower, "qwen"):
		return "Instruct: Given a mood or theme description, retrieve matching movies or TV shows\nQuery: " + q
	default:
		return q
	}
}

func FormatDocumentForModel(model, title, doc string) string {
	lower := strings.ToLower(model)
	if strings.Contains(lower, "gemma") {
		return "title: " + strings.TrimSpace(title) + " | text: " + doc
	}
	return doc
}
