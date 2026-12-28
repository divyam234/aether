package catalogsync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	pgvector "github.com/pgvector/pgvector-go"

	gendb "github.com/divyam234/aether/gen/db"
)

const DefaultReleaseBaseURL = "https://github.com/divyam234/aether-catalog/releases/download/catalog-live"

// Syncer applies rolling aether-catalog.zst frames and shelves.json updates into Postgres.
type Syncer struct {
	pool   *pgxpool.Pool
	client *Client
	logger *slog.Logger
}

func NewSyncer(pool *pgxpool.Pool, baseURL string, logger *slog.Logger) *Syncer {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = DefaultReleaseBaseURL
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Syncer{
		pool:   pool,
		client: NewClient(baseURL, nil),
		logger: logger,
	}
}

// SyncNow performs a conditional ETag check on index.json and shelves.json,
// streams only new Zstd frames via HTTP Range, and commits all changes to Postgres.
func (s *Syncer) SyncNow(ctx context.Context) (*SyncResult, error) {
	state, err := s.loadState(ctx)
	if err != nil {
		return nil, fmt.Errorf("load catalog sync state: %w", err)
	}

	const batchSize = 250
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin catalog sync tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	batch := &pgx.Batch{}
	flush := func() error {
		if batch.Len() == 0 {
			return nil
		}
		br := tx.SendBatch(ctx, batch)
		for i := 0; i < batch.Len(); i++ {
			if _, err := br.Exec(); err != nil {
				_ = br.Close()
				return err
			}
		}
		if err := br.Close(); err != nil {
			return err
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
    $15, $16, $17, $18, $19, $20, NOW()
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
    updated_at = NOW()
`), item.ID, item.Kind, item.Title, item.OriginalTitle, item.Overview, item.Tagline, year,
					genres, studios, directors, castNames, poster, backdrop, extJSON,
					item.VoteAverage, item.VoteCount, contentRating, metaJSON, len(rec.Vector), vec)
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
    $15, $16, $17, $18, NOW()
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
    updated_at = NOW()
`), item.ID, item.Kind, item.Title, item.OriginalTitle, item.Overview, item.Tagline, year,
					genres, studios, directors, castNames, poster, backdrop, extJSON,
					item.VoteAverage, item.VoteCount, contentRating, metaJSON)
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

	if res.Shelves != nil {
		for key, ids := range res.Shelves.Shelves {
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
`), slot.ID, slot.Kind, slot.Title, slot.ReleaseDate, slot.Poster)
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

// ListShelfPage returns one paginated slice of catalog_items preserving the exact shelf order.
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
SELECT COALESCE(array_length(item_ids, 1), 0)
FROM /* TEMPLATE: schema */catalog_shelves
WHERE shelf_key = $1
`), shelfKey).Scan(&total); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, 0, nil
		}
		return nil, 0, err
	}
	if total == 0 || offset >= total {
		return nil, total, nil
	}

	rows, err := s.pool.Query(ctx, gendb.RenderSchema(`
WITH slice AS (
    SELECT id, ord
    FROM /* TEMPLATE: schema */catalog_shelves, unnest(item_ids) WITH ORDINALITY AS t(id, ord)
    WHERE shelf_key = $1
    ORDER BY ord
    LIMIT $2 OFFSET $3
)
SELECT c.id, c.kind, c.title, c.original_title, c.overview, c.tagline, c.release_year,
       c.genres, c.studios, c.directors, c.cast_names, c.poster, c.backdrop, c.ext,
       c.rating, c.votes, c.content_rating
FROM slice s
JOIN /* TEMPLATE: schema */catalog_items c ON c.id = s.id
ORDER BY s.ord
`), shelfKey, pageSize, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var items []CatalogItem
	for rows.Next() {
		var (
			it            CatalogItem
			year          int32
			genres        []string
			studios       []string
			directors     []string
			castNames     []string
			extRaw        []byte
			contentRating string
		)
		if err := rows.Scan(
			&it.ID, &it.Kind, &it.Title, &it.OriginalTitle, &it.Overview, &it.Tagline, &year,
			&genres, &studios, &directors, &castNames, &it.PosterPath, &it.BackdropPath, &extRaw,
			&it.VoteAverage, &it.VoteCount, &contentRating,
		); err != nil {
			return nil, 0, err
		}
		if year > 0 {
			if it.Kind == "series" {
				it.FirstAirDate = fmt.Sprintf("%04d-01-01", year)
			} else {
				it.ReleaseDate = fmt.Sprintf("%04d-01-01", year)
			}
		}
		for _, name := range genres {
			it.Genres = append(it.Genres, Genre{Name: name})
		}
		for _, name := range studios {
			it.ProductionCompanies = append(it.ProductionCompanies, ProductionCompany{Name: name})
		}
		if len(directors) > 0 || len(castNames) > 0 {
			cred := &Credits{}
			for _, name := range directors {
				cred.Crew = append(cred.Crew, CrewMember{Name: name, Job: "Director"})
			}
			for i, name := range castNames {
				cred.Cast = append(cred.Cast, CastMember{Name: name, Order: i})
			}
			it.Credits = cred
		}
		if len(extRaw) > 0 {
			var ext map[string]string
			if json.Unmarshal(extRaw, &ext) == nil {
				it.IMDBID = ext["imdb"]
				it.ExternalIDs = &ExternalIDs{IMDBID: ext["imdb"], WikidataID: ext["wikidata"]}
			}
		}
		if contentRating != "" {
			it.ContentRatings = []ContentRating{{ISO31661: "US", Rating: contentRating}}
		}
		items = append(items, it)
	}
	return items, total, rows.Err()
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

// SearchItems performs local Postgres title search against catalog_items.
func (s *Syncer) SearchItems(ctx context.Context, kind, title string, year int, limit int) ([]CatalogItem, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	q := strings.TrimSpace(title)
	if q == "" {
		return nil, nil
	}
	rows, err := s.pool.Query(ctx, gendb.RenderSchema(`
SELECT metadata
FROM /* TEMPLATE: schema */catalog_items
WHERE ($1 = '' OR kind = $1)
  AND (LOWER(title) = LOWER($2) OR LOWER(original_title) = LOWER($2) OR title ILIKE '%' || $2 || '%' OR original_title ILIKE '%' || $2 || '%')
  AND ($3 = 0 OR ABS(release_year - $3) <= 1)
ORDER BY
  CASE WHEN LOWER(title) = LOWER($2) OR LOWER(original_title) = LOWER($2) THEN 0 ELSE 1 END,
  CASE WHEN $3 > 0 AND release_year = $3 THEN 0 ELSE 1 END,
  votes DESC,
  rating DESC
LIMIT $4
`), kind, q, year, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMetadataItems(rows)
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
		orderBy = "rating DESC, votes DESC"
	case "newest", "year", "release_date":
		orderBy = "release_year DESC, votes DESC"
	}
	query := gendb.RenderSchema(fmt.Sprintf(`
SELECT metadata
FROM /* TEMPLATE: schema */catalog_items
WHERE ($1 = '' OR kind = $1)
  AND ($2 = '' OR $2 = ANY(genres))
  AND ($3 = 0 OR release_year >= $3)
  AND ($4 = 0 OR release_year <= $4)
  AND ($5 = 0 OR rating >= $5)
ORDER BY %s
LIMIT $6 OFFSET $7
`, orderBy))
	rows, err := s.pool.Query(ctx, query, opts.Kind, strings.TrimSpace(opts.Genre), opts.YearMin, opts.YearMax, opts.MinRating, opts.Limit, opts.Offset)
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
		out = append(out, slot)
	}
	return out, rows.Err()
}

// RecommendByTMDBID returns semantically similar items using local pgvector cosine distance.
func (s *Syncer) RecommendByTMDBID(ctx context.Context, kind, tmdbID string, limit int) ([]CatalogItem, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	seedID := fmt.Sprintf("tmdb:%s:%s", kind, strings.TrimSpace(tmdbID))
	rows, err := s.pool.Query(ctx, gendb.RenderSchema(`
WITH seed AS (
    SELECT embedding
    FROM /* TEMPLATE: schema */catalog_items
    WHERE id = $1 AND embedding IS NOT NULL AND dimensions = 768
)
SELECT c.metadata
FROM /* TEMPLATE: schema */catalog_items c, seed
WHERE c.id <> $1
  AND c.embedding IS NOT NULL
  AND c.dimensions = 768
  AND ($2 = '' OR c.kind = $2)
ORDER BY (c.embedding::halfvec(768)) <=> (seed.embedding::halfvec(768))
LIMIT $3
`), seedID, kind, limit)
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
