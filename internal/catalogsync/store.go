package catalogsync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	pgvector "github.com/pgvector/pgvector-go"

	gendb "github.com/divyam234/aether/gen/db"
)

const DefaultReleaseBaseURL = "https://github.com/divyam234/aether-catalog/releases/download/catalog-live"

// SyncStatus summarizes local catalog sync state and row counts.
type SyncStatus struct {
	Epoch              string
	Model              string
	Dimensions         int32
	ItemCount          int64
	ShelfCount         int64
	CalendarCount      int64
	LastMode           string
	LastRecordsApplied int32
	LastBytesFetched   int64
	LastSyncedAt       *time.Time
	Syncing            bool
	BaseURL            string
}

// Syncer applies rolling aether-catalog.zst frames and shelves.json updates into Postgres.
type Syncer struct {
	pool    *pgxpool.Pool
	client  *Client
	baseURL string
	logger  *slog.Logger
	syncing atomic.Bool
}

func NewSyncer(pool *pgxpool.Pool, baseURL string, logger *slog.Logger) *Syncer {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmed == "" {
		trimmed = DefaultReleaseBaseURL
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Syncer{
		pool:    pool,
		client:  NewClient(trimmed, nil),
		baseURL: trimmed,
		logger:  logger,
	}
}

// IsSyncing reports whether a catalog sync is currently executing on this instance.
func (s *Syncer) IsSyncing() bool {
	return s.syncing.Load()
}

// HasSynced reports whether the local catalog has completed at least one sync.
func (s *Syncer) HasSynced(ctx context.Context) bool {
	var ok bool
	err := s.pool.QueryRow(ctx, gendb.RenderSchema(`
SELECT EXISTS (
    SELECT 1 FROM /* TEMPLATE: schema */catalog_sync_state WHERE id = 1 AND byte_offset > 0
)
`)).Scan(&ok)
	return err == nil && ok
}

// GetStatus returns current catalog sync metadata and table row counts.
func (s *Syncer) GetStatus(ctx context.Context) (SyncStatus, error) {
	st := SyncStatus{
		Syncing: s.syncing.Load(),
		BaseURL: s.baseURL,
	}
	var lastSynced pgtype.Timestamptz
	err := s.pool.QueryRow(ctx, gendb.RenderSchema(`
SELECT epoch, model, dimensions, last_mode, last_records_applied, last_bytes_fetched, last_synced_at
FROM /* TEMPLATE: schema */catalog_sync_state
WHERE id = 1
`)).Scan(&st.Epoch, &st.Model, &st.Dimensions, &st.LastMode, &st.LastRecordsApplied, &st.LastBytesFetched, &lastSynced)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return st, err
	}
	if lastSynced.Valid {
		t := lastSynced.Time
		st.LastSyncedAt = &t
	}
	if err := s.pool.QueryRow(ctx, gendb.RenderSchema(`SELECT COUNT(*) FROM /* TEMPLATE: schema */catalog_items`)).Scan(&st.ItemCount); err != nil {
		return st, err
	}
	if err := s.pool.QueryRow(ctx, gendb.RenderSchema(`SELECT COUNT(*) FROM /* TEMPLATE: schema */catalog_shelves`)).Scan(&st.ShelfCount); err != nil {
		return st, err
	}
	if err := s.pool.QueryRow(ctx, gendb.RenderSchema(`SELECT COUNT(*) FROM /* TEMPLATE: schema */catalog_calendar`)).Scan(&st.CalendarCount); err != nil {
		return st, err
	}
	return st, nil
}

// SyncNow performs a conditional ETag check on index.json and shelves.json,
// streams only new Zstd frames via HTTP Range, and commits all changes to Postgres
// using bounded chunk transactions so large bootstraps never hold one giant tx open.
func (s *Syncer) SyncNow(ctx context.Context) (*SyncResult, error) {
	if !s.syncing.CompareAndSwap(false, true) {
		return &SyncResult{Mode: "noop"}, nil
	}
	defer s.syncing.Store(false)

	state, err := s.loadState(ctx)
	if err != nil {
		return nil, fmt.Errorf("load catalog sync state: %w", err)
	}

	syncStamp := time.Now().UTC().Truncate(time.Microsecond)
	const batchSize = 500
	batch := &pgx.Batch{}
	flush := func() error {
		if batch.Len() == 0 {
			return nil
		}
		tx, err := s.pool.Begin(ctx)
		if err != nil {
			return fmt.Errorf("begin batch tx: %w", err)
		}
		br := tx.SendBatch(ctx, batch)
		for i := 0; i < batch.Len(); i++ {
			if _, err := br.Exec(); err != nil {
				_ = br.Close()
				_ = tx.Rollback(ctx)
				return err
			}
		}
		if err := br.Close(); err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("commit batch tx: %w", err)
		}
		batch = &pgx.Batch{}
		return nil
	}

	res, err := s.client.Sync(ctx, state, func(rec Record) error {
		switch rec.Op {
		case OpUpsertItem:
			item, err := rec.DecodeItem()
			if err != nil {
				return err
			}
			extJSON, err := json.Marshal(item.ExternalIDsMap())
			if err != nil || len(extJSON) == 0 {
				extJSON = []byte(`{}`)
			}
			year := item.ReleaseYear()
			genres := item.GenreNames()
			studios := item.StudioNames()
			directors := item.DirectorNames()
			castNames := item.CastNames()
			poster := item.PosterURL()
			backdrop := item.BackdropURL()
			contentRating := item.ContentRatingUS()

			metaJSON := rec.Meta
			if len(metaJSON) == 0 {
				metaJSON = []byte(`{}`)
			}
			if len(rec.Vector) > 0 {
				vec := pgvector.NewHalfVector(rec.Vector)
				batch.Queue(gendb.RenderSchema(`
INSERT INTO /* TEMPLATE: schema */catalog_items (
    id, kind, title, original_title, overview, tagline, release_year,
    genres, studios, directors, cast_names, poster, backdrop, ext,
    rating, votes, content_rating, metadata, dimensions, embedding, updated_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7,
    $8, $9, $10, $11, $12, $13, $14,
    $15, $16, $17, $18, $19, $20, $21
)
ON CONFLICT (id) DO UPDATE SET
    kind = EXCLUDED.kind,
    title = EXCLUDED.title,
    original_title = EXCLUDED.original_title,
    overview = EXCLUDED.overview,
    tagline = EXCLUDED.tagline,
    release_year = EXCLUDED.release_year,
    genres = EXCLUDED.genres,
    studios = EXCLUDED.studios,
    directors = EXCLUDED.directors,
    cast_names = EXCLUDED.cast_names,
    poster = EXCLUDED.poster,
    backdrop = EXCLUDED.backdrop,
    ext = EXCLUDED.ext,
    rating = EXCLUDED.rating,
    votes = EXCLUDED.votes,
    content_rating = EXCLUDED.content_rating,
    metadata = EXCLUDED.metadata,
    dimensions = EXCLUDED.dimensions,
    embedding = EXCLUDED.embedding,
    updated_at = EXCLUDED.updated_at
`), item.ID, item.Kind, item.Title, item.OriginalTitle, item.Overview, item.Tagline, year,
					genres, studios, directors, castNames, poster, backdrop, extJSON,
					item.VoteAverage, item.VoteCount, contentRating, metaJSON, len(rec.Vector), vec, syncStamp)
			} else {
				// Metadata-only update (vec_dims=0): preserve existing embedding and dimensions.
				batch.Queue(gendb.RenderSchema(`
INSERT INTO /* TEMPLATE: schema */catalog_items (
    id, kind, title, original_title, overview, tagline, release_year,
    genres, studios, directors, cast_names, poster, backdrop, ext,
    rating, votes, content_rating, metadata, updated_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7,
    $8, $9, $10, $11, $12, $13, $14,
    $15, $16, $17, $18, $19
)
ON CONFLICT (id) DO UPDATE SET
    kind = EXCLUDED.kind,
    title = EXCLUDED.title,
    original_title = EXCLUDED.original_title,
    overview = EXCLUDED.overview,
    tagline = EXCLUDED.tagline,
    release_year = EXCLUDED.release_year,
    genres = EXCLUDED.genres,
    studios = EXCLUDED.studios,
    directors = EXCLUDED.directors,
    cast_names = EXCLUDED.cast_names,
    poster = EXCLUDED.poster,
    backdrop = EXCLUDED.backdrop,
    ext = EXCLUDED.ext,
    rating = EXCLUDED.rating,
    votes = EXCLUDED.votes,
    content_rating = EXCLUDED.content_rating,
    metadata = EXCLUDED.metadata,
    updated_at = EXCLUDED.updated_at
`), item.ID, item.Kind, item.Title, item.OriginalTitle, item.Overview, item.Tagline, year,
					genres, studios, directors, castNames, poster, backdrop, extJSON,
					item.VoteAverage, item.VoteCount, contentRating, metaJSON, syncStamp)
			}
		case OpDeleteItem:
			del, err := rec.DecodeDelete()
			if err != nil {
				return err
			}
			batch.Queue(gendb.RenderSchema(`DELETE FROM /* TEMPLATE: schema */catalog_items WHERE id = $1`), del.ID)
		default:
			return nil
		}
		if batch.Len() >= batchSize {
			return flush()
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("catalog sync stream: %w", err)
	}
	if err := flush(); err != nil {
		return nil, fmt.Errorf("flush catalog items batch: %w", err)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin catalog finalize tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Full bootstrap / epoch compaction purge: remove rows dropped since the new epoch base frame.
	if res.Mode == "bootstrap" && res.RecordsApplied > 0 {
		if _, err := tx.Exec(ctx, gendb.RenderSchema(`DELETE FROM /* TEMPLATE: schema */catalog_items WHERE updated_at <> $1`), syncStamp); err != nil {
			return nil, fmt.Errorf("purge stale compacted catalog items: %w", err)
		}
	}

	if res.Shelves != nil {
		shelfKeys := make([]string, 0, len(res.Shelves.Shelves))
		for key, ids := range res.Shelves.Shelves {
			shelfKeys = append(shelfKeys, key)
			if _, err := tx.Exec(ctx, gendb.RenderSchema(`
INSERT INTO /* TEMPLATE: schema */catalog_shelves (shelf_key, item_ids, updated_at)
VALUES ($1, $2, NOW())
ON CONFLICT (shelf_key) DO UPDATE SET
    item_ids = EXCLUDED.item_ids,
    updated_at = NOW()
`), key, nonNilSlice(ids)); err != nil {
				return nil, fmt.Errorf("upsert shelf %s: %w", key, err)
			}
		}
		if len(shelfKeys) > 0 {
			if _, err := tx.Exec(ctx, gendb.RenderSchema(`DELETE FROM /* TEMPLATE: schema */catalog_shelves WHERE NOT (shelf_key = ANY($1::text[]))`), shelfKeys); err != nil {
				return nil, fmt.Errorf("prune removed shelves: %w", err)
			}
		}
		if _, err := tx.Exec(ctx, gendb.RenderSchema(`DELETE FROM /* TEMPLATE: schema */catalog_calendar`)); err != nil {
			return nil, fmt.Errorf("clear catalog_calendar: %w", err)
		}
		if len(res.Shelves.Calendar) > 0 {
			calBatch := &pgx.Batch{}
			for _, slot := range res.Shelves.Calendar {
				calBatch.Queue(gendb.RenderSchema(`
INSERT INTO /* TEMPLATE: schema */catalog_calendar (id, kind, title, release_date, poster, updated_at)
VALUES ($1, $2, $3, $4, $5, NOW())
ON CONFLICT (id, release_date) DO UPDATE SET
    kind = EXCLUDED.kind,
    title = EXCLUDED.title,
    poster = EXCLUDED.poster,
    updated_at = NOW()
`), slot.ID, slot.Kind, slot.Title, slot.ReleaseDate, ImageURL("w500", slot.Poster))
			}
			br := tx.SendBatch(ctx, calBatch)
			for i := 0; i < calBatch.Len(); i++ {
				if _, err := br.Exec(); err != nil {
					_ = br.Close()
					return nil, fmt.Errorf("upsert calendar slot: %w", err)
				}
			}
			if err := br.Close(); err != nil {
				return nil, fmt.Errorf("close calendar batch: %w", err)
			}
		}
	}

	model := ""
	dims := 0
	if res.Index != nil {
		model = res.Index.Model
		dims = res.Index.Dimensions
	}
	if _, err := tx.Exec(ctx, gendb.RenderSchema(`
INSERT INTO /* TEMPLATE: schema */catalog_sync_state (
    id, epoch, byte_offset, index_etag, shelves_etag, model, dimensions,
    last_mode, last_records_applied, last_bytes_fetched, last_synced_at, updated_at
) VALUES (
    1, $1, $2, $3, $4, $5, $6,
    $7, $8, $9, NOW(), NOW()
)
ON CONFLICT (id) DO UPDATE SET
    epoch = EXCLUDED.epoch,
    byte_offset = EXCLUDED.byte_offset,
    index_etag = EXCLUDED.index_etag,
    shelves_etag = EXCLUDED.shelves_etag,
    model = CASE WHEN EXCLUDED.model <> '' THEN EXCLUDED.model ELSE catalog_sync_state.model END,
    dimensions = CASE WHEN EXCLUDED.dimensions > 0 THEN EXCLUDED.dimensions ELSE catalog_sync_state.dimensions END,
    last_mode = EXCLUDED.last_mode,
    last_records_applied = EXCLUDED.last_records_applied,
    last_bytes_fetched = EXCLUDED.last_bytes_fetched,
    last_synced_at = NOW(),
    updated_at = NOW()
`), res.State.Epoch, res.State.ByteOffset, res.State.IndexETag, res.State.ShelvesETag,
		model, dims, res.Mode, res.RecordsApplied, res.BytesFetched); err != nil {
		return nil, fmt.Errorf("save catalog sync state: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit catalog sync tx: %w", err)
	}

	s.logger.Info("catalog sync completed",
		"mode", res.Mode,
		"epoch", res.State.Epoch,
		"records", res.RecordsApplied,
		"bytes_fetched", res.BytesFetched,
		"shelves_updated", res.Shelves != nil,
	)
	return res, nil
}

// ListShelfPage returns one paginated slice of full CatalogItems preserving exact shelf order.
func (s *Syncer) ListShelfPage(ctx context.Context, shelfKey string, page, pageSize int) ([]CatalogItem, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	var total int
	if err := s.pool.QueryRow(ctx, gendb.RenderSchema(`
SELECT COUNT(*)
FROM /* TEMPLATE: schema */catalog_shelves s, unnest(s.item_ids) AS u(id)
JOIN /* TEMPLATE: schema */catalog_items c ON c.id = u.id
WHERE s.shelf_key = $1
`), shelfKey).Scan(&total); err != nil {
		return nil, 0, err
	}
	if total == 0 || offset >= total {
		return nil, total, nil
	}

	rows, err := s.pool.Query(ctx, gendb.RenderSchema(`
SELECT c.metadata
FROM /* TEMPLATE: schema */catalog_shelves s,
     unnest(s.item_ids) WITH ORDINALITY AS u(id, ord)
JOIN /* TEMPLATE: schema */catalog_items c ON c.id = u.id
WHERE s.shelf_key = $1
ORDER BY u.ord
LIMIT $2 OFFSET $3
`), shelfKey, pageSize, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items, err := scanMetadataItems(rows)
	return items, total, err
}

// ListShelfTop returns the first limit full CatalogItems for a shelf preserving exact shelf order
// without computing total shelf cardinality or unnesting thousands of trailing IDs.
func (s *Syncer) ListShelfTop(ctx context.Context, shelfKey string, limit int) ([]CatalogItem, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	window := limit * 4
	rows, err := s.pool.Query(ctx, gendb.RenderSchema(`
SELECT c.metadata
FROM /* TEMPLATE: schema */catalog_shelves s,
     unnest(s.item_ids[1:$2]) WITH ORDINALITY AS u(id, ord)
JOIN /* TEMPLATE: schema */catalog_items c ON c.id = u.id
WHERE s.shelf_key = $1
ORDER BY u.ord
LIMIT $3
`), shelfKey, window, limit)
	if err != nil {
		return nil, err
	}
	items, err := scanMetadataItems(rows)
	rows.Close()
	if err != nil || len(items) >= limit {
		return items, err
	}

	var totalIDs int
	if err := s.pool.QueryRow(ctx, gendb.RenderSchema(`
SELECT COALESCE(cardinality(item_ids), 0)
FROM /* TEMPLATE: schema */catalog_shelves
WHERE shelf_key = $1
`), shelfKey).Scan(&totalIDs); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return items, nil
		}
		return items, nil
	}
	if totalIDs <= window {
		return items, nil
	}

	fullRows, err := s.pool.Query(ctx, gendb.RenderSchema(`
SELECT c.metadata
FROM /* TEMPLATE: schema */catalog_shelves s,
     unnest(s.item_ids) WITH ORDINALITY AS u(id, ord)
JOIN /* TEMPLATE: schema */catalog_items c ON c.id = u.id
WHERE s.shelf_key = $1
ORDER BY u.ord
LIMIT $2
`), shelfKey, limit)
	if err != nil {
		return nil, err
	}
	defer fullRows.Close()
	return scanMetadataItems(fullRows)
}

// LookupByTMDBID returns the full typed CatalogItem from local Postgres catalog_items.
func (s *Syncer) LookupByTMDBID(ctx context.Context, kind, tmdbID string) (*CatalogItem, error) {
	id := fmt.Sprintf("tmdb:%s:%s", kind, strings.TrimSpace(tmdbID))
	var raw []byte
	err := s.pool.QueryRow(ctx, gendb.RenderSchema(`
SELECT metadata
FROM /* TEMPLATE: schema */catalog_items
WHERE id = $1
`), id).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return nil, nil
	}
	var item CatalogItem
	if err := json.Unmarshal(raw, &item); err != nil {
		return nil, err
	}
	return &item, nil
}

// SearchItems performs multi-signal local Postgres search against catalog_items:
//   - Direct external ID lookup (tt0133093 / tmdb:603 / tmdb:movie:603)
//   - Weighted full-text search across title, original_title, directors, cast,
//     studios, genres, release_year, tagline, and overview
//   - Typo-tolerant pg_trgm similarity + prefix/substring matching
//   - Popularity & rating tie-breaking
func (s *Syncer) SearchItems(ctx context.Context, kind, title string, year int, limit int) ([]CatalogItem, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	q := strings.TrimSpace(title)
	if q == "" {
		return nil, nil
	}

	// Fast path: direct IMDb ID lookup (e.g. tt0133093)
	lowerQ := strings.ToLower(q)
	if strings.HasPrefix(lowerQ, "tt") && len(lowerQ) >= 7 && isDigits(lowerQ[2:]) {
		rows, err := s.pool.Query(ctx, gendb.RenderSchema(`
SELECT metadata
FROM /* TEMPLATE: schema */catalog_items
WHERE ($1 = '' OR kind = $1)
  AND ext->>'imdb' = $2
LIMIT $3
`), kind, lowerQ, limit)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		return scanMetadataItems(rows)
	}

	// Fast path: direct TMDB ID lookup (e.g. tmdb:603 or tmdb:movie:603)
	if strings.HasPrefix(lowerQ, "tmdb:") {
		parts := strings.Split(lowerQ, ":")
		tmdbID := parts[len(parts)-1]
		if isDigits(tmdbID) {
			if len(parts) == 3 && (parts[1] == "movie" || parts[1] == "series") && kind == "" {
				kind = parts[1]
			}
			rows, err := s.pool.Query(ctx, gendb.RenderSchema(`
SELECT metadata
FROM /* TEMPLATE: schema */catalog_items
WHERE ($1 = '' OR kind = $1)
  AND ext->>'tmdb' = $2
LIMIT $3
`), kind, tmdbID, limit)
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			return scanMetadataItems(rows)
		}
	}

	rows, err := s.pool.Query(ctx, gendb.RenderSchema(`
WITH q AS (
  SELECT websearch_to_tsquery('english', $2) AS tsq
)
SELECT c.metadata
FROM /* TEMPLATE: schema */catalog_items c, q
WHERE ($1 = '' OR c.kind = $1)
  AND ($3 = 0 OR ABS(c.release_year - $3) <= 1)
  AND (
    c.search_vector @@ q.tsq
    OR c.title % $2
    OR c.original_title % $2
    OR c.title ILIKE '%' || $2 || '%'
    OR c.original_title ILIKE '%' || $2 || '%'
  )
ORDER BY
  (
    CASE WHEN LOWER(c.title) = LOWER($2) OR LOWER(c.original_title) = LOWER($2) THEN 100.0 ELSE 0.0 END
    + CASE WHEN LOWER(c.title) LIKE LOWER($2) || '%' THEN 30.0 ELSE 0.0 END
    + CASE WHEN $3 > 0 AND c.release_year = $3 THEN 25.0 ELSE 0.0 END
    + COALESCE(ts_rank_cd(c.search_vector, q.tsq, 32), 0.0) * 40.0
    + GREATEST(word_similarity($2, c.title), word_similarity($2, c.original_title)) * 30.0
    + LN(GREATEST(c.votes, 1) + 1) * 1.5
    + c.rating * 0.5
  ) DESC
LIMIT $4
`), kind, q, year, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMetadataItems(rows)
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// DiscoverOptions defines local Postgres filtering over catalog_items.
type DiscoverOptions struct {
	Kind      string
	Genre     string
	YearMin   int32
	YearMax   int32
	MinRating float64
	Sort      string
	Limit     int
	Offset    int
}

func expandCatalogGenres(genre string) []string {
	g := strings.TrimSpace(genre)
	if g == "" || strings.EqualFold(g, "all") {
		return []string{}
	}
	switch strings.ToLower(g) {
	case "sci-fi", "science fiction":
		return []string{"Sci-Fi", "Science Fiction", "Sci-Fi & Fantasy"}
	case "fantasy":
		return []string{"Fantasy", "Sci-Fi & Fantasy"}
	case "action":
		return []string{"Action", "Action & Adventure"}
	case "adventure":
		return []string{"Adventure", "Action & Adventure"}
	case "war":
		return []string{"War", "War & Politics"}
	default:
		return []string{g}
	}
}

// DiscoverItems queries catalog_items locally with genre, year, rating, and sort filters.
func (s *Syncer) DiscoverItems(ctx context.Context, opts DiscoverOptions) ([]CatalogItem, error) {
	if opts.Limit <= 0 || opts.Limit > 100 {
		opts.Limit = 24
	}
	if opts.Offset < 0 {
		opts.Offset = 0
	}
	orderBy := "votes DESC, rating DESC"
	switch strings.ToLower(strings.TrimSpace(opts.Sort)) {
	case "rating", "top_rated":
		// Bayesian rating shrinkage toward 6.8 with m=50 votes prevents 5-vote 10.0 outliers from dominating.
		orderBy = "((votes::double precision / (votes + 50.0)) * rating + (50.0 / (votes + 50.0)) * 6.8) DESC, votes DESC"
	case "newest", "year", "release_date":
		orderBy = "release_year DESC, votes DESC, rating DESC"
	case "title":
		orderBy = "LOWER(title) ASC, votes DESC"
	}
	genreAliases := expandCatalogGenres(opts.Genre)
	query := gendb.RenderSchema(fmt.Sprintf(`
SELECT metadata
FROM /* TEMPLATE: schema */catalog_items
WHERE ($1 = '' OR kind = $1)
  AND (cardinality($2::text[]) = 0 OR genres && $2::text[])
  AND ($3 = 0 OR release_year >= $3)
  AND ($4 = 0 OR release_year <= $4)
  AND ($5 = 0 OR rating >= $5)
ORDER BY %s
LIMIT $6 OFFSET $7
`, orderBy))
	rows, err := s.pool.Query(ctx, query, opts.Kind, genreAliases, opts.YearMin, opts.YearMax, opts.MinRating, opts.Limit, opts.Offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMetadataItems(rows)
}

// ListCalendar returns upcoming catalog_calendar slots within [startDate, endDate] (YYYY-MM-DD).
func (s *Syncer) ListCalendar(ctx context.Context, startDate, endDate string) ([]CalendarSlot, error) {
	rows, err := s.pool.Query(ctx, gendb.RenderSchema(`
SELECT id, kind, title, release_date, poster
FROM /* TEMPLATE: schema */catalog_calendar
WHERE release_date >= $1 AND release_date <= $2
ORDER BY release_date ASC, title ASC
`), startDate, endDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CalendarSlot
	for rows.Next() {
		var slot CalendarSlot
		if err := rows.Scan(&slot.ID, &slot.Kind, &slot.Title, &slot.ReleaseDate, &slot.Poster); err != nil {
			return nil, err
		}
		slot.Poster = ImageURL("w500", slot.Poster)
		out = append(out, slot)
	}
	return out, rows.Err()
}

// LookupEmbeddingByTMDBID returns the pre-computed catalog halfvec embedding and model for an item.
func (s *Syncer) LookupEmbeddingByTMDBID(ctx context.Context, kind, tmdbID string) (model string, dims int32, vec pgvector.HalfVector, ok bool, err error) {
	id := fmt.Sprintf("tmdb:%s:%s", kind, strings.TrimSpace(tmdbID))
	err = s.pool.QueryRow(ctx, gendb.RenderSchema(`
SELECT COALESCE((SELECT NULLIF(model, '') FROM /* TEMPLATE: schema */catalog_sync_state WHERE id = 1), 'embeddinggemma-300m'),
       c.dimensions,
       c.embedding
FROM /* TEMPLATE: schema */catalog_items c
WHERE c.id = $1
  AND c.embedding IS NOT NULL
  AND c.dimensions > 0
`), id).Scan(&model, &dims, &vec)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", 0, pgvector.HalfVector{}, false, nil
	}
	if err != nil {
		return "", 0, pgvector.HalfVector{}, false, err
	}
	return model, dims, vec, true, nil
}

// RecommendByTMDBID returns semantically similar items using local pgvector cosine distance.
// Splits seed lookup from ANN scan so PostgreSQL uses idx_catalog_items_vchordrq_768.
func (s *Syncer) RecommendByTMDBID(ctx context.Context, kind, tmdbID string, limit int) ([]CatalogItem, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	seedID := fmt.Sprintf("tmdb:%s:%s", kind, strings.TrimSpace(tmdbID))

	var seedVec pgvector.HalfVector
	err := s.pool.QueryRow(ctx, gendb.RenderSchema(`
SELECT embedding::halfvec(768)
FROM /* TEMPLATE: schema */catalog_items
WHERE id = $1 AND embedding IS NOT NULL AND dimensions = 768
`), seedID).Scan(&seedVec)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var rows pgx.Rows
	if kind != "" {
		rows, err = s.pool.Query(ctx, gendb.RenderSchema(`
SELECT c.metadata
FROM /* TEMPLATE: schema */catalog_items c
WHERE c.id <> $1
  AND c.embedding IS NOT NULL
  AND c.dimensions = 768
  AND c.kind = $3
ORDER BY (c.embedding::halfvec(768)) <=> $2::halfvec(768)
LIMIT $4
`), seedID, seedVec, kind, limit)
	} else {
		rows, err = s.pool.Query(ctx, gendb.RenderSchema(`
SELECT c.metadata
FROM /* TEMPLATE: schema */catalog_items c
WHERE c.id <> $1
  AND c.embedding IS NOT NULL
  AND c.dimensions = 768
ORDER BY (c.embedding::halfvec(768)) <=> $2::halfvec(768)
LIMIT $3
`), seedID, seedVec, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMetadataItems(rows)
}

// RecommendForProfile returns personalized recommendations using the profile's
// watched, watchlisted, and liked catalog_items 768-D embeddings (vchordrq),
// excluding already watched/watchlisted/disliked items.
// Splits centroid computation from the ANN scan so PostgreSQL uses idx_catalog_items_vchordrq_768
// instead of falling back to a full sequential scan over catalog_items.
func (s *Syncer) RecommendForProfile(ctx context.Context, profileID string, kind string, limit int) ([]CatalogItem, error) {
	if limit <= 0 || limit > 50 {
		limit = 24
	}

	var (
		centroid   pgvector.HalfVector
		excludeIDs []string
	)
	err := s.pool.QueryRow(ctx, gendb.RenderSchema(`
WITH pos_ids AS (
    SELECT catalog_id FROM /* TEMPLATE: schema */catalog_playback_progress
    WHERE profile_id = $1::uuid AND (completed = TRUE OR position_seconds > 60)
    UNION
    SELECT ci.catalog_id FROM /* TEMPLATE: schema */catalog_collection_items ci
    JOIN /* TEMPLATE: schema */collections col ON col.id = ci.collection_id
    WHERE col.profile_id = $1::uuid
    UNION
    SELECT catalog_id FROM /* TEMPLATE: schema */catalog_profile_feedback
    WHERE profile_id = $1::uuid AND feedback = 'liked'
),
neg_ids AS (
    SELECT catalog_id FROM /* TEMPLATE: schema */catalog_profile_feedback
    WHERE profile_id = $1::uuid AND feedback IN ('disliked', 'dismissed')
),
centroid AS (
    SELECT AVG(c.embedding)::halfvec(768) AS vec
    FROM /* TEMPLATE: schema */catalog_items c
    JOIN pos_ids p ON p.catalog_id = c.id
    WHERE c.embedding IS NOT NULL AND c.dimensions = 768
)
SELECT centroid.vec,
       COALESCE(ARRAY(SELECT catalog_id FROM pos_ids UNION SELECT catalog_id FROM neg_ids), ARRAY[]::text[])
FROM centroid
WHERE centroid.vec IS NOT NULL
`), profileID).Scan(&centroid, &excludeIDs)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var rows pgx.Rows
	if kind != "" {
		rows, err = s.pool.Query(ctx, gendb.RenderSchema(`
SELECT c.metadata
FROM /* TEMPLATE: schema */catalog_items c
WHERE c.embedding IS NOT NULL
  AND c.dimensions = 768
  AND c.kind = $2
  AND NOT (c.id = ANY($3::text[]))
ORDER BY (c.embedding::halfvec(768)) <=> $1::halfvec(768)
LIMIT $4
`), centroid, kind, excludeIDs, limit)
	} else {
		rows, err = s.pool.Query(ctx, gendb.RenderSchema(`
SELECT c.metadata
FROM /* TEMPLATE: schema */catalog_items c
WHERE c.embedding IS NOT NULL
  AND c.dimensions = 768
  AND NOT (c.id = ANY($2::text[]))
ORDER BY (c.embedding::halfvec(768)) <=> $1::halfvec(768)
LIMIT $3
`), centroid, excludeIDs, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMetadataItems(rows)
}

func scanMetadataItems(rows pgx.Rows) ([]CatalogItem, error) {
	var out []CatalogItem
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		if len(raw) == 0 {
			continue
		}
		var item CatalogItem
		if err := json.Unmarshal(raw, &item); err != nil {
			continue
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Syncer) loadState(ctx context.Context) (SyncState, error) {
	var st SyncState
	err := s.pool.QueryRow(ctx, gendb.RenderSchema(`
SELECT epoch, byte_offset, index_etag, shelves_etag
FROM /* TEMPLATE: schema */catalog_sync_state
WHERE id = 1
`)).Scan(&st.Epoch, &st.ByteOffset, &st.IndexETag, &st.ShelvesETag)
	if errors.Is(err, pgx.ErrNoRows) {
		return SyncState{}, nil
	}
	return st, err
}

func nonNilSlice(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}
