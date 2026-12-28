package embeddings

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strings"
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

func EncodeVector(vec []float32) []byte {
	norm := Normalize(vec)
	buf := make([]byte, len(norm)*4)
	for i, v := range norm {
		binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(v))
	}
	return buf
}

func DecodeVector(raw []byte) ([]float32, error) {
	if len(raw) == 0 || len(raw)%4 != 0 {
		return nil, errors.New("invalid vector byte length")
	}
	out := make([]float32, len(raw)/4)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:]))
	}
	return out, nil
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

// KMeansClusters runs deterministic farthest-point-seeded spherical k-means
// on L2-normalized vectors so multi-genre taste profiles stay separated.
func KMeansClusters(vectors [][]float32, maxK int) [][]float32 {
	if len(vectors) == 0 || maxK <= 0 {
		return nil
	}
	k := maxK
	if len(vectors) < k {
		k = len(vectors)
	}
	dim := len(vectors[0])
	if dim == 0 {
		return nil
	}

	normed := make([][]float32, 0, len(vectors))
	for _, v := range vectors {
		if len(v) == dim {
			normed = append(normed, Normalize(v))
		}
	}
	if len(normed) == 0 {
		return nil
	}
	if len(normed) < k {
		k = len(normed)
	}
	if k == 1 {
		avg := make([]float32, dim)
		for _, v := range normed {
			for j := 0; j < dim; j++ {
				avg[j] += v[j]
			}
		}
		return [][]float32{Normalize(avg)}
	}

	// Deterministic farthest-point seeding.
	centroids := make([][]float32, 0, k)
	c0 := make([]float32, dim)
	copy(c0, normed[0])
	centroids = append(centroids, c0)

	for len(centroids) < k {
		bestIdx := 0
		var bestMinSim float32 = 2.0
		for i, v := range normed {
			var maxSim float32 = -2.0
			for _, c := range centroids {
				if sim := Dot(v, c); sim > maxSim {
					maxSim = sim
				}
			}
			if maxSim < bestMinSim {
				bestMinSim = maxSim
				bestIdx = i
			}
		}
		next := make([]float32, dim)
		copy(next, normed[bestIdx])
		centroids = append(centroids, next)
	}

	assign := make([]int, len(normed))
	for iter := 0; iter < 12; iter++ {
		changed := false
		for i, v := range normed {
			bestC := 0
			bestSim := Dot(v, centroids[0])
			for c := 1; c < k; c++ {
				if sim := Dot(v, centroids[c]); sim > bestSim {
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
		for i, v := range normed {
			c := assign[i]
			counts[c]++
			for j := 0; j < dim; j++ {
				sums[c][j] += v[j]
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
	return centroids
}

func BuildMediaDocument(doc MediaDoc) string {
	var parts []string
	kindLabel := "Movie"
	if doc.Kind == "series" {
		kindLabel = "Series"
	}
	parts = append(parts, fmt.Sprintf("%s: %s", kindLabel, strings.TrimSpace(doc.Title)))
	if doc.OriginalTitle != "" && !strings.EqualFold(doc.OriginalTitle, doc.Title) {
		parts = append(parts, "Original Title: "+strings.TrimSpace(doc.OriginalTitle))
	}
	if doc.ReleaseYear > 0 {
		parts = append(parts, fmt.Sprintf("Year: %d", doc.ReleaseYear))
	}
	if len(doc.Genres) > 0 {
		parts = append(parts, "Genres: "+strings.Join(doc.Genres, ", "))
	}
	if len(doc.Studios) > 0 {
		parts = append(parts, "Studios: "+strings.Join(doc.Studios, ", "))
	}
	if doc.Tagline != "" {
		parts = append(parts, "Tagline: "+strings.TrimSpace(doc.Tagline))
	}
	if doc.Overview != "" {
		parts = append(parts, strings.TrimSpace(doc.Overview))
	}
	return strings.Join(parts, ". ")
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
