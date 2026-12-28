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

	mu         sync.RWMutex
	vectors    map[uuid.UUID][]float32
	hashes     map[uuid.UUID]string
	indexModel string
	indexDim   int32
	loaded     bool
	indexing   bool
	lastError  string
	lastRunAt  *time.Time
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
		vectors:     make(map[uuid.UUID][]float32),
		hashes:      make(map[uuid.UUID]string),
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

func (e *Engine) LoadIndex(ctx context.Context) error {
	if e.queries == nil {
		return nil
	}
	cfg := e.resolveConfig(ctx)
	rows, err := e.queries.ListMediaEmbeddingsByModel(ctx, cfg.Model)
	if err != nil {
		return err
	}
	vecs := make(map[uuid.UUID][]float32, len(rows))
	hashes := make(map[uuid.UUID]string, len(rows))
	var dim int32
	for _, r := range rows {
		decoded, decErr := DecodeVector(r.VectorBytes)
		if decErr != nil {
			continue
		}
		vecs[r.MediaItemID] = decoded
		hashes[r.MediaItemID] = r.TextHash
		if dim == 0 {
			dim = r.Dimensions
		}
	}
	e.mu.Lock()
	e.vectors = vecs
	e.hashes = hashes
	e.indexModel = cfg.Model
	e.indexDim = dim
	e.loaded = true
	e.mu.Unlock()
	return nil
}

// IndexMemoryVector inserts a normalized vector into the in-memory cosine index (used in unit tests).
func (e *Engine) IndexMemoryVector(id uuid.UUID, model string, vec []float32) {
	norm := Normalize(vec)
	e.mu.Lock()
	e.vectors[id] = norm
	e.indexModel = model
	e.indexDim = int32(len(norm))
	e.loaded = true
	e.mu.Unlock()
}

func (e *Engine) GetStatus(ctx context.Context) Status {
	cfg := e.resolveConfig(ctx)
	e.mu.RLock()
	indexed := int64(len(e.vectors))
	indexing := e.indexing
	lastErr := e.lastError
	lastRun := e.lastRunAt
	dim := cfg.Dimensions
	if dim == 0 {
		dim = e.indexDim
	}
	e.mu.RUnlock()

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
		Dimensions:      dim,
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

	if nextModel != cur.Model {
		e.mu.Lock()
		e.vectors = make(map[uuid.UUID][]float32)
		e.hashes = make(map[uuid.UUID]string)
		e.indexModel = nextModel
		e.indexDim = 0
		e.loaded = false
		e.mu.Unlock()
		_ = e.LoadIndex(ctx)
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

	_ = e.LoadIndex(ctx)
	items, err := e.queries.ListAllMediaItemsForEmbedding(ctx)
	if err != nil {
		runErr = err.Error()
		return
	}

	e.mu.RLock()
	existingHashes := make(map[uuid.UUID]string, len(e.hashes))
	for k, v := range e.hashes {
		existingHashes[k] = v
	}
	e.mu.RUnlock()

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
			vec := vecs[j]
			dim := int32(len(vec))
			if discoveredDims == 0 {
				discoveredDims = dim
			}
			encoded := EncodeVector(vec)
			if err := e.queries.UpsertMediaEmbedding(ctx, gendb.UpsertMediaEmbeddingParams{
				MediaItemID: p.id,
				Model:       cfg.Model,
				Dimensions:  dim,
				TextHash:    p.textHash,
				VectorBytes: encoded,
			}); err != nil {
				runErr = err.Error()
				return
			}
			e.mu.Lock()
			e.vectors[p.id] = vec
			e.hashes[p.id] = p.textHash
			e.indexModel = cfg.Model
			e.indexDim = dim
			e.mu.Unlock()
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

func clampMatchPercent(score float32) int32 {
	pct := int(math.Round(float64(score) * 100.0))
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
	if !cfg.Enabled || !cfg.Configured || strings.TrimSpace(query) == "" {
		return cfg.Model, []VibeHit{}, nil
	}
	if !e.loaded && e.queries != nil {
		_ = e.LoadIndex(ctx)
	}
	e.mu.RLock()
	hasVectors := len(e.vectors) > 0
	e.mu.RUnlock()
	if !hasVectors {
		return cfg.Model, []VibeHit{}, nil
	}

	qVecs, err := e.client.Embed(ctx, cfg.EndpointURL, cfg.Model, cfg.APIKey, []string{FormatQueryForModel(cfg.Model, query)})
	if err != nil || len(qVecs) == 0 {
		return cfg.Model, nil, err
	}
	qVec := qVecs[0]

	e.mu.RLock()
	scored := make([]ScoredID, 0, len(e.vectors))
	for id, v := range e.vectors {
		if len(v) != len(qVec) {
			continue
		}
		scored = append(scored, ScoredID{ID: id, Score: Dot(qVec, v)})
	}
	e.mu.RUnlock()

	sort.Slice(scored, func(i, j int) bool { return scored[i].Score > scored[j].Score })
	fetchCount := limit * 2
	if fetchCount < 24 {
		fetchCount = 24
	}
	if len(scored) > fetchCount {
		scored = scored[:fetchCount]
	}

	ids := make([]uuid.UUID, len(scored))
	scoreMap := make(map[uuid.UUID]float32, len(scored))
	for i, s := range scored {
		ids[i] = s.ID
		scoreMap[s.ID] = s.Score
	}

	if e.queries == nil {
		return cfg.Model, []VibeHit{}, nil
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
		item, ok := itemMap[s.ID]
		if !ok {
			continue
		}
		hits = append(hits, VibeHit{
			Item:         item,
			Score:        float64(s.Score),
			MatchPercent: clampMatchPercent(scoreMap[s.ID]),
		})
		if len(hits) >= limit {
			break
		}
	}
	return cfg.Model, hits, nil
}

func (e *Engine) SimilarIDs(ctx context.Context, targetID uuid.UUID, limit int) []ScoredID {
	if limit <= 0 {
		return nil
	}
	if !e.loaded && e.queries != nil {
		_ = e.LoadIndex(ctx)
	}
	e.mu.RLock()
	targetVec, ok := e.vectors[targetID]
	if !ok || len(targetVec) == 0 {
		e.mu.RUnlock()
		return nil
	}
	scored := make([]ScoredID, 0, len(e.vectors))
	for id, vec := range e.vectors {
		if id == targetID || len(vec) != len(targetVec) {
			continue
		}
		scored = append(scored, ScoredID{ID: id, Score: Dot(targetVec, vec)})
	}
	e.mu.RUnlock()

	sort.Slice(scored, func(i, j int) bool { return scored[i].Score > scored[j].Score })
	if len(scored) > limit {
		scored = scored[:limit]
	}
	return scored
}

func (e *Engine) RecommendBySeeds(ctx context.Context, seedIDs []uuid.UUID, excludeIDs map[uuid.UUID]bool, limit int) []ScoredID {
	if len(seedIDs) == 0 || limit <= 0 {
		return nil
	}
	if !e.loaded && e.queries != nil {
		_ = e.LoadIndex(ctx)
	}
	e.mu.RLock()
	var seedVecs [][]float32
	for _, sid := range seedIDs {
		if v, ok := e.vectors[sid]; ok && len(v) > 0 {
			seedVecs = append(seedVecs, v)
		}
	}
	if len(seedVecs) == 0 {
		e.mu.RUnlock()
		return nil
	}
	centroids := KMeansClusters(seedVecs, 3)
	if len(centroids) == 0 {
		e.mu.RUnlock()
		return nil
	}

	scored := make([]ScoredID, 0, len(e.vectors))
	for id, vec := range e.vectors {
		if excludeIDs[id] || len(vec) != len(centroids[0]) {
			continue
		}
		bestSim := Dot(vec, centroids[0])
		bestC := 0
		for c := 1; c < len(centroids); c++ {
			if sim := Dot(vec, centroids[c]); sim > bestSim {
				bestSim = sim
				bestC = c
			}
		}
		scored = append(scored, ScoredID{ID: id, Score: bestSim, ClusterIdx: bestC})
	}
	e.mu.RUnlock()

	sort.Slice(scored, func(i, j int) bool { return scored[i].Score > scored[j].Score })
	if len(scored) > limit {
		scored = scored[:limit]
	}
	return scored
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
	})
	hash := DocumentHash(cfg.Model + ":" + doc)
	e.mu.RLock()
	unchanged := e.indexModel == cfg.Model && e.hashes[item.ID] == hash
	e.mu.RUnlock()
	if unchanged {
		return
	}

	input := FormatDocumentForModel(cfg.Model, item.Title, doc)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		vecs, err := e.client.Embed(ctx, cfg.EndpointURL, cfg.Model, cfg.APIKey, []string{input})
		if err != nil || len(vecs) == 0 {
			return
		}
		vec := vecs[0]
		dim := int32(len(vec))
		encoded := EncodeVector(vec)
		if err := e.queries.UpsertMediaEmbedding(ctx, gendb.UpsertMediaEmbeddingParams{
			MediaItemID: item.ID,
			Model:       cfg.Model,
			Dimensions:  dim,
			TextHash:    hash,
			VectorBytes: encoded,
		}); err != nil {
			return
		}
		e.mu.Lock()
		if e.indexModel == "" || e.indexModel == cfg.Model {
			e.vectors[item.ID] = vec
			e.hashes[item.ID] = hash
			e.indexModel = cfg.Model
			e.indexDim = dim
		}
		e.mu.Unlock()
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
