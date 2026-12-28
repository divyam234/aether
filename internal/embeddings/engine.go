package embeddings

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	pgvector "github.com/pgvector/pgvector-go"

	gendb "github.com/divyam234/aether/gen/db"
	"github.com/divyam234/aether/internal/debrid"
)

const (
	DefaultEndpointURL = "http://127.0.0.1:8080/v1/embeddings"
	DefaultModel       = "embeddinggemma-300m"
)

type EnvDefaults struct {
	EndpointURL string
	Model       string
	APIKey      string
}

type Status struct {
	Enabled         bool
	Configured      bool
	EndpointURL     string
	Model           string
	Dimensions      int32
	KeyPreview      string
	FromEnv         bool
	IndexedCount    int64
	TotalMediaCount int64
	Indexing        bool
	LastError       string
	LastRunAt       *time.Time
}

type ScoredID struct {
	ID         uuid.UUID
	Score      float32
	ClusterIdx int
	MedoidID   *uuid.UUID
}

type VibeHit struct {
	Item         gendb.MediaItem
	Score        float64
	MatchPercent int32
}

type Engine struct {
	queries     *gendb.Queries
	cipher      *debrid.KeyCipher
	envDefaults EnvDefaults
	client      *Client

	mu        sync.RWMutex
	indexing  bool
	lastError string
	lastRunAt *time.Time
}

func NewEngine(queries *gendb.Queries, jwtSecret string, env EnvDefaults) (*Engine, error) {
	cipher, err := debrid.NewKeyCipher(jwtSecret)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(env.Model) == "" {
		env.Model = DefaultModel
	}
	return &Engine{
		queries:     queries,
		cipher:      cipher,
		envDefaults: env,
		client:      NewClient(),
	}, nil
}

type resolvedConfig struct {
	Enabled     bool
	Configured  bool
	EndpointURL string
	Model       string
	APIKey      string
	KeyPreview  string
	Dimensions  int32
	FromEnv     bool
	HasDBRow    bool
}

func (e *Engine) resolveConfig(ctx context.Context) resolvedConfig {
	cfg := resolvedConfig{
		EndpointURL: DefaultEndpointURL,
		Model:       e.envDefaults.Model,
	}
	if e.envDefaults.EndpointURL != "" {
		cfg.EndpointURL = e.envDefaults.EndpointURL
		cfg.Configured = true
		cfg.Enabled = true
		cfg.FromEnv = true
	}
	if e.envDefaults.APIKey != "" {
		cfg.APIKey = e.envDefaults.APIKey
		cfg.KeyPreview = debrid.MaskKey(e.envDefaults.APIKey)
	}
	if e.queries == nil {
		return cfg
	}

	row, err := e.queries.GetEmbeddingConfig(ctx)
	if err != nil {
		return cfg
	}
	cfg.HasDBRow = true
	cfg.FromEnv = false
	cfg.Enabled = row.Enabled
	if strings.TrimSpace(row.EndpointUrl) != "" {
		cfg.EndpointURL = row.EndpointUrl
		cfg.Configured = true
	}
	if strings.TrimSpace(row.Model) != "" {
		cfg.Model = row.Model
	}
	if row.Dimensions > 0 {
		cfg.Dimensions = row.Dimensions
	}
	if len(row.ApiKeyEncrypted) > 0 && e.cipher != nil {
		if plain, decErr := e.cipher.Decrypt(row.ApiKeyEncrypted); decErr == nil && strings.TrimSpace(plain) != "" {
			cfg.APIKey = strings.TrimSpace(plain)
			cfg.KeyPreview = row.KeyPreview
		}
	}
	return cfg
}

func (e *Engine) GetStatus(ctx context.Context) Status {
	cfg := e.resolveConfig(ctx)
	e.mu.RLock()
	indexing := e.indexing
	lastErr := e.lastError
	lastRun := e.lastRunAt
	e.mu.RUnlock()

	var indexed int64
	var total int64
	if e.queries != nil {
		if n, err := e.queries.CountMediaEmbeddingsByModel(ctx, cfg.Model); err == nil {
			indexed = n
		}
		if t, err := e.queries.CountAllMediaItems(ctx); err == nil {
			total = t
		}
	}

	return Status{
		Enabled:         cfg.Enabled,
		Configured:      cfg.Configured,
		EndpointURL:     cfg.EndpointURL,
		Model:           cfg.Model,
		Dimensions:      cfg.Dimensions,
		KeyPreview:      cfg.KeyPreview,
		FromEnv:         cfg.FromEnv,
		IndexedCount:    indexed,
		TotalMediaCount: total,
		Indexing:        indexing,
		LastError:       lastErr,
		LastRunAt:       lastRun,
	}
}

func (e *Engine) UpdateConfig(ctx context.Context, enabled *bool, endpointURL *string, model *string, apiKey *string) (Status, error) {
	if e.queries == nil {
		return Status{}, errors.New("database unavailable")
	}
	cur := e.resolveConfig(ctx)

	nextEnabled := cur.Enabled
	if enabled != nil {
		nextEnabled = *enabled
	}
	nextEndpoint := cur.EndpointURL
	if endpointURL != nil && strings.TrimSpace(*endpointURL) != "" {
		normalized, err := NormalizeEndpointURL(*endpointURL)
		if err != nil {
			return Status{}, err
		}
		nextEndpoint = normalized
	}
	nextModel := cur.Model
	if model != nil && strings.TrimSpace(*model) != "" {
		nextModel = strings.TrimSpace(*model)
	}
	var encKey []byte
	preview := ""
	if apiKey != nil && strings.TrimSpace(*apiKey) != "" {
		raw := strings.TrimSpace(*apiKey)
		enc, err := e.cipher.Encrypt(raw)
		if err != nil {
			return Status{}, err
		}
		encKey = enc
		preview = debrid.MaskKey(raw)
	}

	dims := cur.Dimensions
	if nextModel != cur.Model {
		dims = 0
	}

	if _, err := e.queries.UpsertEmbeddingConfig(ctx, gendb.UpsertEmbeddingConfigParams{
		Enabled:         nextEnabled,
		EndpointUrl:     nextEndpoint,
		Model:           nextModel,
		ApiKeyEncrypted: encKey,
		KeyPreview:      preview,
		Dimensions:      dims,
	}); err != nil {
		return Status{}, err
	}

	return e.GetStatus(ctx), nil
}

func (e *Engine) Test(ctx context.Context) (ok bool, status string, dims int32, latencyMs int64, message string) {
	cfg := e.resolveConfig(ctx)
	d, ms, err := e.client.Test(ctx, cfg.EndpointURL, cfg.Model, cfg.APIKey)
	if err != nil {
		return false, "error", 0, 0, err.Error()
	}
	dims32 := int32(d)
	if e.queries != nil && cfg.HasDBRow && cfg.Dimensions == 0 && dims32 > 0 {
		_, _ = e.queries.UpsertEmbeddingConfig(ctx, gendb.UpsertEmbeddingConfigParams{
			Enabled:     cfg.Enabled,
			EndpointUrl: cfg.EndpointURL,
			Model:       cfg.Model,
			Dimensions:  dims32,
		})
	}
	return true, "active", dims32, ms, fmt.Sprintf("Embedding endpoint ready (%d dims, %d ms)", dims32, ms)
}

func (e *Engine) TriggerReindex(ctx context.Context) (Status, error) {
	if e.queries == nil {
		return Status{}, errors.New("database unavailable")
	}
	cfg := e.resolveConfig(ctx)
	if !cfg.Enabled || !cfg.Configured {
		return Status{}, errors.New("enable semantic embeddings and configure an endpoint first")
	}
	e.mu.Lock()
	if e.indexing {
		e.mu.Unlock()
		return e.GetStatus(ctx), nil
	}
	e.indexing = true
	e.lastError = ""
	e.mu.Unlock()

	go e.runReindex(cfg)
	return e.GetStatus(ctx), nil
}

func (e *Engine) runReindex(cfg resolvedConfig) {
	ctx := context.Background()
	var runErr string
	defer func() {
		now := time.Now().UTC()
		e.mu.Lock()
		e.indexing = false
		e.lastError = runErr
		e.lastRunAt = &now
		e.mu.Unlock()
	}()

	items, err := e.queries.ListAllMediaItemsForEmbedding(ctx)
	if err != nil {
		runErr = err.Error()
		return
	}

	hashRows, err := e.queries.ListMediaEmbeddingHashesByModel(ctx, cfg.Model)
	if err != nil {
		runErr = err.Error()
		return
	}
	existingHashes := make(map[uuid.UUID]string, len(hashRows))
	for _, r := range hashRows {
		existingHashes[r.MediaItemID] = r.TextHash
	}

	type pendingDoc struct {
		id       uuid.UUID
		textHash string
		input    string
	}
	var pending []pendingDoc
	for _, m := range items {
		doc := BuildMediaDocument(MediaDoc{
			Kind:          m.Kind,
			Title:         m.Title,
			OriginalTitle: m.OriginalTitle.String,
			Overview:      m.Overview.String,
			Tagline:       m.Tagline.String,
			ReleaseYear:   m.ReleaseYear.Int32,
			Rating:        m.Rating.Float64,
			Genres:        m.Genres,
			Studios:       m.Studios,
			Directors:     m.Directors,
			Cast:          m.CastNames,
		})
		hash := DocumentHash(cfg.Model + ":" + doc)
		if existingHashes[m.ID] == hash {
			continue
		}
		pending = append(pending, pendingDoc{
			id:       m.ID,
			textHash: hash,
			input:    FormatDocumentForModel(cfg.Model, m.Title, doc),
		})
	}

	const batchSize = 16
	var discoveredDims int32
	for i := 0; i < len(pending); i += batchSize {
		end := i + batchSize
		if end > len(pending) {
			end = len(pending)
		}
		chunk := pending[i:end]
		inputs := make([]string, len(chunk))
		for j, p := range chunk {
			inputs[j] = p.input
		}
		bCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		vecs, embErr := e.client.Embed(bCtx, cfg.EndpointURL, cfg.Model, cfg.APIKey, inputs)
		cancel()
		if embErr != nil {
			runErr = embErr.Error()
			return
		}
		for j, p := range chunk {
			norm := Normalize(vecs[j])
			dim := int32(len(norm))
			if discoveredDims == 0 {
				discoveredDims = dim
			}
			if err := e.queries.UpsertMediaEmbedding(ctx, gendb.UpsertMediaEmbeddingParams{
				MediaItemID: p.id,
				Model:       cfg.Model,
				Dimensions:  dim,
				TextHash:    p.textHash,
				Embedding:   pgvector.NewHalfVector(norm),
			}); err != nil {
				runErr = err.Error()
				return
			}
		}
	}

	if cfg.HasDBRow && discoveredDims > 0 {
		_, _ = e.queries.UpsertEmbeddingConfig(ctx, gendb.UpsertEmbeddingConfigParams{
			Enabled:     cfg.Enabled,
			EndpointUrl: cfg.EndpointURL,
			Model:       cfg.Model,
			Dimensions:  discoveredDims,
		})
	}
}

func clampMatchPercent(score float64) int32 {
	pct := int(math.Round(score * 100.0))
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return int32(pct)
}

func (e *Engine) VibeSearch(ctx context.Context, query, kind string, maxRatingRank int16, limit int) (string, []VibeHit, error) {
	cfg := e.resolveConfig(ctx)
	if e.queries == nil || !cfg.Enabled || !cfg.Configured || strings.TrimSpace(query) == "" {
		return cfg.Model, []VibeHit{}, nil
	}

	qVecs, err := e.client.Embed(ctx, cfg.EndpointURL, cfg.Model, cfg.APIKey, []string{FormatQueryForModel(cfg.Model, query)})
	if err != nil || len(qVecs) == 0 {
		return cfg.Model, nil, err
	}
	qVec := Normalize(qVecs[0])
	if len(qVec) == 0 {
		return cfg.Model, []VibeHit{}, nil
	}

	scored, err := e.queries.HybridVibeSearch(ctx, gendb.HybridVibeSearchParams{
		QueryVector:   pgvector.NewHalfVector(qVec),
		Model:         cfg.Model,
		Dimensions:    int32(len(qVec)),
		QueryText:     strings.TrimSpace(query),
		MaxRatingRank: maxRatingRank,
		Kind:          kind,
		LimitCount:    int32(limit),
	})
	if err != nil {
		return cfg.Model, nil, err
	}
	if len(scored) == 0 {
		return cfg.Model, []VibeHit{}, nil
	}

	ids := make([]uuid.UUID, len(scored))
	for i, s := range scored {
		ids[i] = s.MediaItemID
	}

	rows, err := e.queries.GetMediaItemsByIDs(ctx, gendb.GetMediaItemsByIDsParams{
		Ids:           ids,
		MaxRatingRank: maxRatingRank,
	})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return cfg.Model, nil, err
	}
	itemMap := make(map[uuid.UUID]gendb.MediaItem, len(rows))
	for _, r := range rows {
		if kind != "" && r.Kind != kind {
			continue
		}
		itemMap[r.ID] = r
	}

	hits := make([]VibeHit, 0, limit)
	for _, s := range scored {
		item, ok := itemMap[s.MediaItemID]
		if !ok {
			continue
		}
		matchScore := s.SemanticSim
		if matchScore <= 0 {
			// Lexical-only RRF hit: map top rank (1/61) smoothly into ~75% scale.
			matchScore = s.RrfScore * 61.0 * 0.75
		} else if s.RrfScore > 1.0/61.0 {
			// Boosted by both semantic and lexical arms.
			matchScore = math.Min(1.0, matchScore+0.05)
		}
		hits = append(hits, VibeHit{
			Item:         item,
			Score:        s.RrfScore,
			MatchPercent: clampMatchPercent(matchScore),
		})
		if len(hits) >= limit {
			break
		}
	}
	return cfg.Model, hits, nil
}

func (e *Engine) SimilarIDs(ctx context.Context, targetID uuid.UUID, limit int) []ScoredID {
	if e.queries == nil || limit <= 0 {
		return nil
	}
	cfg := e.resolveConfig(ctx)
	rows, err := e.queries.SearchSimilarMediaEmbeddings(ctx, gendb.SearchSimilarMediaEmbeddingsParams{
		TargetID:   targetID,
		Model:      cfg.Model,
		LimitCount: int32(limit),
	})
	if err != nil || len(rows) == 0 {
		return nil
	}
	scored := make([]ScoredID, len(rows))
	for i, r := range rows {
		scored[i] = ScoredID{
			ID:    r.MediaItemID,
			Score: float32(r.Similarity),
		}
	}
	return scored
}

// RecommendBySeeds recommends items from uniform-weight seed IDs.
func (e *Engine) RecommendBySeeds(ctx context.Context, seedIDs []uuid.UUID, excludeIDs map[uuid.UUID]bool, limit int) []ScoredID {
	signals := make([]SeedSignal, len(seedIDs))
	for i, id := range seedIDs {
		signals[i] = SeedSignal{ID: id, Weight: 1.0}
	}
	return e.RecommendByProfile(ctx, signals, nil, excludeIDs, limit)
}

// RecommendByProfile runs multi-medoid clustering on weighted positive taste signals,
// retrieves candidates per cluster via VectorChord/pgvector halfvec cosine search,
// applies per-item negative cosine steering against disliked/abandoned seeds,
// and diversifies results with greedy MMR (lambda = 0.6).
func (e *Engine) RecommendByProfile(ctx context.Context, posSeeds []SeedSignal, negIDs []uuid.UUID, excludeIDs map[uuid.UUID]bool, limit int) []ScoredID {
	if e.queries == nil || len(posSeeds) == 0 || limit <= 0 {
		return nil
	}
	cfg := e.resolveConfig(ctx)

	posWeightByID := make(map[uuid.UUID]float32, len(posSeeds))
	negSet := make(map[uuid.UUID]bool, len(negIDs))
	lookupIDs := make([]uuid.UUID, 0, len(posSeeds)+len(negIDs))
	seenLookup := make(map[uuid.UUID]bool, len(posSeeds)+len(negIDs))
	for _, s := range posSeeds {
		w := s.Weight
		if w <= 0 {
			w = 1.0
		}
		if prev, ok := posWeightByID[s.ID]; !ok || w > prev {
			posWeightByID[s.ID] = w
		}
		if !seenLookup[s.ID] {
			seenLookup[s.ID] = true
			lookupIDs = append(lookupIDs, s.ID)
		}
	}
	for _, id := range negIDs {
		negSet[id] = true
		if !seenLookup[id] {
			seenLookup[id] = true
			lookupIDs = append(lookupIDs, id)
		}
	}

	seedRows, err := e.queries.GetMediaEmbeddingsByIDs(ctx, gendb.GetMediaEmbeddingsByIDsParams{
		Model: cfg.Model,
		Ids:   lookupIDs,
	})
	if err != nil || len(seedRows) == 0 {
		return nil
	}

	var posIDs []uuid.UUID
	var posVecs [][]float32
	var posWeights []float32
	var negVecs [][]float32
	for _, r := range seedRows {
		s := r.Embedding.Slice()
		if len(s) == 0 {
			continue
		}
		if negSet[r.MediaItemID] {
			negVecs = append(negVecs, Normalize(s))
			continue
		}
		if w, ok := posWeightByID[r.MediaItemID]; ok {
			posIDs = append(posIDs, r.MediaItemID)
			posVecs = append(posVecs, s)
			posWeights = append(posWeights, w)
		}
	}
	if len(posVecs) == 0 {
		return nil
	}

	maxK := 4
	if len(posVecs) < maxK {
		maxK = len(posVecs)
	}
	clusters := KMeansMedoids(posIDs, posVecs, posWeights, maxK)
	if len(clusters) == 0 {
		return nil
	}

	perClusterLimit := limit*2 + len(excludeIDs) + len(negSet)
	if perClusterLimit < 24 {
		perClusterLimit = 24
	}

	bestByID := make(map[uuid.UUID]ScoredID, perClusterLimit)
	for cIdx, cl := range clusters {
		rows, qErr := e.queries.SearchEmbeddingsByVector(ctx, gendb.SearchEmbeddingsByVectorParams{
			QueryVector: pgvector.NewHalfVector(cl.Centroid),
			Model:       cfg.Model,
			Dimensions:  int32(len(cl.Centroid)),
			LimitCount:  int32(perClusterLimit),
		})
		if qErr != nil {
			continue
		}
		medoid := cl.MedoidID
		for _, r := range rows {
			if excludeIDs[r.MediaItemID] || negSet[r.MediaItemID] {
				continue
			}
			score := float32(r.Similarity)
			if prev, exists := bestByID[r.MediaItemID]; !exists || score > prev.Score {
				var medoidPtr *uuid.UUID
				if medoid != uuid.Nil {
					m := medoid
					medoidPtr = &m
				}
				bestByID[r.MediaItemID] = ScoredID{
					ID:         r.MediaItemID,
					Score:      score,
					ClusterIdx: cIdx,
					MedoidID:   medoidPtr,
				}
			}
		}
	}
	if len(bestByID) == 0 {
		return nil
	}

	// Fetch candidate vectors for per-item negative cosine steering and MMR diversity reranking.
	candIDs := make([]uuid.UUID, 0, len(bestByID))
	for id := range bestByID {
		candIDs = append(candIDs, id)
	}
	candVecMap := make(map[uuid.UUID][]float32, len(candIDs))
	if candRows, cErr := e.queries.GetMediaEmbeddingsByIDs(ctx, gendb.GetMediaEmbeddingsByIDsParams{
		Model: cfg.Model,
		Ids:   candIDs,
	}); cErr == nil {
		for _, r := range candRows {
			if s := r.Embedding.Slice(); len(s) > 0 {
				candVecMap[r.MediaItemID] = Normalize(s)
			}
		}
	}

	scoredVecs := make([]ScoredVector, 0, len(bestByID))
	for id, s := range bestByID {
		vec := candVecMap[id]
		adjScore := s.Score
		if len(negVecs) > 0 && len(vec) > 0 {
			var maxNegSim float32
			for _, nv := range negVecs {
				if len(nv) == len(vec) {
					if sim := Dot(vec, nv); sim > maxNegSim {
						maxNegSim = sim
					}
				}
			}
			if maxNegSim > 0.55 {
				adjScore -= 0.55 * (maxNegSim - 0.55)
			}
		}
		scoredVecs = append(scoredVecs, ScoredVector{
			ID:         s.ID,
			Score:      adjScore,
			ClusterIdx: s.ClusterIdx,
			MedoidID:   s.MedoidID,
			Vector:     vec,
		})
	}
	sort.Slice(scoredVecs, func(i, j int) bool { return scoredVecs[i].Score > scoredVecs[j].Score })

	reranked := MMRRerank(scoredVecs, 0.6, limit)
	out := make([]ScoredID, len(reranked))
	for i, r := range reranked {
		out[i] = ScoredID{
			ID:         r.ID,
			Score:      r.Score,
			ClusterIdx: r.ClusterIdx,
			MedoidID:   r.MedoidID,
		}
	}
	return out
}

// IndexMediaItemAsync incrementally computes and stores an embedding for a single item
// in the background when semantic embeddings are enabled and the document hash changed.
func (e *Engine) IndexMediaItemAsync(item gendb.MediaItem) {
	if e.queries == nil {
		return
	}
	cfg := e.resolveConfig(context.Background())
	if !cfg.Enabled || !cfg.Configured {
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		var directors, cast []string
		if credits, cErr := e.queries.ListCreditsByMediaItem(ctx, item.ID); cErr == nil {
			for _, cr := range credits {
				switch cr.Role {
				case "director":
					if len(directors) < 3 {
						directors = append(directors, cr.Name)
					}
				case "actor":
					if len(cast) < 6 {
						cast = append(cast, cr.Name)
					}
				}
			}
		}

		doc := BuildMediaDocument(MediaDoc{
			Kind:          item.Kind,
			Title:         item.Title,
			OriginalTitle: item.OriginalTitle.String,
			Overview:      item.Overview.String,
			Tagline:       item.Tagline.String,
			ReleaseYear:   item.ReleaseYear.Int32,
			Rating:        item.Rating.Float64,
			Genres:        item.Genres,
			Studios:       item.Studios,
			Directors:     directors,
			Cast:          cast,
		})
		hash := DocumentHash(cfg.Model + ":" + doc)
		input := FormatDocumentForModel(cfg.Model, item.Title, doc)

		if existing, err := e.queries.GetMediaEmbeddingHash(ctx, gendb.GetMediaEmbeddingHashParams{
			MediaItemID: item.ID,
			Model:       cfg.Model,
		}); err == nil && existing == hash {
			return
		}

		vecs, err := e.client.Embed(ctx, cfg.EndpointURL, cfg.Model, cfg.APIKey, []string{input})
		if err != nil || len(vecs) == 0 {
			return
		}
		norm := Normalize(vecs[0])
		_ = e.queries.UpsertMediaEmbedding(ctx, gendb.UpsertMediaEmbeddingParams{
			MediaItemID: item.ID,
			Model:       cfg.Model,
			Dimensions:  int32(len(norm)),
			TextHash:    hash,
			Embedding:   pgvector.NewHalfVector(norm),
		})
	}()
}

// IndexMediaItemByIDAsync loads a media item and triggers incremental background embedding.
func (e *Engine) IndexMediaItemByIDAsync(mediaItemID uuid.UUID) {
	if e.queries == nil {
		return
	}
	cfg := e.resolveConfig(context.Background())
	if !cfg.Enabled || !cfg.Configured {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	item, err := e.queries.GetMediaItem(ctx, mediaItemID)
	if err != nil {
		return
	}
	e.IndexMediaItemAsync(item)
}
