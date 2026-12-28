package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/divyam234/riverpro"
	"github.com/divyam234/riverpro/driver/riverpropgxv5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	gendb "github.com/divyam234/aether/gen/db"
	"github.com/divyam234/aether/internal/catalogsync"
	"github.com/divyam234/aether/internal/media"
	"github.com/divyam234/aether/internal/scanner"
	"github.com/divyam234/aether/internal/telemetry"
)

const (
	QueueScan        = "scan"
	QueueProbe       = "probe"
	QueueEnrichment  = "enrichment"
	QueueHeavyMedia  = "heavy_media"
	QueueMaintenance = "maintenance"
)

// =============================================================================
// Job Arguments
// =============================================================================

type ScanLibraryArgs struct {
	LibraryID uuid.UUID `json:"library_id"`
}

func (ScanLibraryArgs) Kind() string { return "aether.scan_library" }

func (a ScanLibraryArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueScan, MaxAttempts: 3}
}

// SequenceOpts enforces strictly serialized scans per library_id via RiverPro Sequences.
func (a ScanLibraryArgs) SequenceOpts() riverpro.SequenceOpts {
	return riverpro.SequenceOpts{
		ByArgs: true,
	}
}

type ProbeFileArgs struct {
	LibraryID   uuid.UUID `json:"library_id"`
	LibraryKind string    `json:"library_kind"`
	MediaFileID uuid.UUID `json:"media_file_id"`
}

func (ProbeFileArgs) Kind() string { return "aether.probe_file" }
func (ProbeFileArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueProbe, MaxAttempts: 3}
}

type MatchMetadataArgs struct {
	MediaItemID uuid.UUID `json:"media_item_id"`
	MediaFileID uuid.UUID `json:"media_file_id"`
	MediaKind   string    `json:"media_kind"`
	Title       string    `json:"title"`
	Year        int       `json:"year,omitempty"`
}

func (MatchMetadataArgs) Kind() string { return "aether.match_metadata" }
func (MatchMetadataArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueEnrichment, MaxAttempts: 3}
}

type FetchArtworkArgs struct {
	MediaItemID uuid.UUID `json:"media_item_id"`
	PosterURL   string    `json:"poster_url,omitempty"`
	BackdropURL string    `json:"backdrop_url,omitempty"`
}

func (FetchArtworkArgs) Kind() string { return "aether.fetch_artwork" }
func (FetchArtworkArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueEnrichment, MaxAttempts: 3}
}

type GenerateThumbnailsArgs struct {
	MediaItemID uuid.UUID `json:"media_item_id"`
	MediaFileID uuid.UUID `json:"media_file_id"`
}

func (GenerateThumbnailsArgs) Kind() string { return "aether.generate_thumbnails" }
func (GenerateThumbnailsArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueHeavyMedia, MaxAttempts: 2}
}

type ExtractSubtitlesArgs struct {
	MediaFileID uuid.UUID `json:"media_file_id"`
}

func (ExtractSubtitlesArgs) Kind() string { return "aether.extract_subtitles" }
func (ExtractSubtitlesArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueEnrichment, MaxAttempts: 2}
}

type FinalizeMediaArgs struct {
	MediaItemID uuid.UUID `json:"media_item_id"`
	MediaFileID uuid.UUID `json:"media_file_id"`
}

func (FinalizeMediaArgs) Kind() string { return "aether.finalize_media" }
func (FinalizeMediaArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueEnrichment, MaxAttempts: 3}
}

type MaintenanceCleanupArgs struct {
	MissingGraceHours int `json:"missing_grace_hours"`
}

func (MaintenanceCleanupArgs) Kind() string { return "aether.maintenance_cleanup" }
func (MaintenanceCleanupArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueMaintenance, MaxAttempts: 2}
}

type SyncCatalogArgs struct{}

func (SyncCatalogArgs) Kind() string { return "aether.sync_catalog" }
func (SyncCatalogArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueMaintenance, MaxAttempts: 3}
}

// =============================================================================
// Manager
// =============================================================================

type Manager struct {
	Client *riverpro.Client[pgx.Tx]
	pool   *pgxpool.Pool
	q      *gendb.Queries
	prober *media.Prober
	cache  *media.Cache
	meta   scanner.MetadataProvider
	hub             *telemetry.Hub
	logger          *slog.Logger
	grace           time.Duration
	onMediaReady    func(ctx context.Context, mediaItemID uuid.UUID)
	onCatalogSynced func()
	catalogSync     *catalogsync.Syncer
}

type Deps struct {
	Pool              *pgxpool.Pool
	Schema            string
	Queries           *gendb.Queries
	Prober            *media.Prober
	Cache             *media.Cache
	Metadata          scanner.MetadataProvider
	Hub               *telemetry.Hub
	Logger            *slog.Logger
	MissingGraceHours int
	OnMediaReady      func(ctx context.Context, mediaItemID uuid.UUID)
	OnCatalogSynced   func()
	CatalogSync       *catalogsync.Syncer
}

type syncCatalogWorker struct {
	river.WorkerDefaults[SyncCatalogArgs]
	m *Manager
}

func (w *syncCatalogWorker) Timeout(*river.Job[SyncCatalogArgs]) time.Duration {
	return 60 * time.Minute
}

func (w *syncCatalogWorker) Work(ctx context.Context, job *river.Job[SyncCatalogArgs]) error {
	return w.m.workSyncCatalog(ctx, job)
}

func NewManager(deps Deps) (*Manager, error) {
	if deps.Logger == nil {
		deps.Logger = slog.Default()
	}
	if deps.MissingGraceHours <= 0 {
		deps.MissingGraceHours = 72
	}
	m := &Manager{
		pool:            deps.Pool,
		q:               deps.Queries,
		prober:          deps.Prober,
		cache:           deps.Cache,
		meta:            deps.Metadata,
		hub:             deps.Hub,
		logger:          deps.Logger,
		grace:           time.Duration(deps.MissingGraceHours) * time.Hour,
		onMediaReady:    deps.OnMediaReady,
		onCatalogSynced: deps.OnCatalogSynced,
		catalogSync:     deps.CatalogSync,
	}

	workers := river.NewWorkers()
	river.AddWorker(workers, river.WorkFunc(m.workScanLibrary))
	river.AddWorker(workers, river.WorkFunc(m.workProbeFile))
	river.AddWorker(workers, river.WorkFunc(m.workMatchMetadata))
	river.AddWorker(workers, river.WorkFunc(m.workFetchArtwork))
	river.AddWorker(workers, river.WorkFunc(m.workGenerateThumbnails))
	river.AddWorker(workers, river.WorkFunc(m.workExtractSubtitles))
	river.AddWorker(workers, river.WorkFunc(m.workFinalizeMedia))
	river.AddWorker(workers, river.WorkFunc(m.workMaintenanceCleanup))
	river.AddWorker(workers, &syncCatalogWorker{m: m})

	schema := strings.TrimSpace(deps.Schema)
	if schema == "" {
		schema = gendb.CurrentSchema()
	}
	driver := riverpropgxv5.New(deps.Pool)
	cfg := (&riverpro.Config{
		Config: river.Config{
			Schema:  schema,
			Logger:  deps.Logger,
			Workers: workers,
			Queues: map[string]river.QueueConfig{
				QueueScan:        {MaxWorkers: 2},
				QueueProbe:       {MaxWorkers: 4},
				QueueEnrichment:  {MaxWorkers: 4},
				QueueHeavyMedia:  {MaxWorkers: 2},
				QueueMaintenance: {MaxWorkers: 1},
			},
		},
		DurablePeriodicJobs: riverpro.DurablePeriodicJobsConfig{
			Enabled: true,
		},
	}).WithDefaults()

	client, err := riverpro.NewClient(driver, cfg)
	if err != nil {
		return nil, fmt.Errorf("create riverpro client: %w", err)
	}
	m.Client = client
	return m, nil
}

func (m *Manager) Start(ctx context.Context) error {
	if _, err := m.Client.PeriodicJobUpsert(ctx, &riverpro.PeriodicJobUpsertOpts{
		ID:      "aether_hourly_maintenance",
		JobArgs: MaintenanceCleanupArgs{MissingGraceHours: int(m.grace.Hours())},
		Schedule: &riverpro.PeriodicJobSchedule{
			CronExpression: "@hourly",
		},
	}); err != nil {
		return fmt.Errorf("upsert periodic maintenance job: %w", err)
	}
	if m.catalogSync != nil {
		if _, err := m.Client.PeriodicJobUpsert(ctx, &riverpro.PeriodicJobUpsertOpts{
			ID:      "aether_catalog_sync",
			JobArgs: SyncCatalogArgs{},
			Schedule: &riverpro.PeriodicJobSchedule{
				CronExpression: "0 9,21 * * *",
			},
		}); err != nil {
			return fmt.Errorf("upsert periodic catalog sync job: %w", err)
		}
	}
	return m.Client.Start(ctx)
}

func (m *Manager) Stop(ctx context.Context) error {
	return m.Client.Stop(ctx)
}

func (m *Manager) EnqueueLibraryScan(ctx context.Context, libraryID uuid.UUID) (int64, error) {
	res, err := m.Client.Insert(ctx, ScanLibraryArgs{LibraryID: libraryID}, nil)
	if err != nil {
		return 0, err
	}
	return res.Job.ID, nil
}

func (m *Manager) EnqueueCatalogSync(ctx context.Context) (int64, error) {
	res, err := m.Client.Insert(ctx, SyncCatalogArgs{}, nil)
	if err != nil {
		return 0, err
	}
	return res.Job.ID, nil
}

// EnqueueMediaEnrichment triggers an on-demand riverworkflow DAG for a single media item
// (used by POST /api/v1/media/{id}/identify and POST /api/v1/media/{id}/refresh).
func (m *Manager) EnqueueMediaEnrichment(ctx context.Context, mediaItemID, mediaFileID uuid.UUID, mediaKind, title string, year int) (int64, error) {
	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	wf := m.Client.NewWorkflow(&riverpro.WorkflowOpts{
		Name: fmt.Sprintf("refresh_%s", mediaItemID.String()),
	})
	wf.Add("match_metadata", MatchMetadataArgs{
		MediaItemID: mediaItemID,
		MediaFileID: mediaFileID,
		MediaKind:   mediaKind,
		Title:       title,
		Year:        year,
	}, nil, nil)
	wf.Add("fetch_artwork", FetchArtworkArgs{
		MediaItemID: mediaItemID,
	}, nil, &riverpro.WorkflowTaskOpts{Deps: []string{"match_metadata"}})

	finalDeps := []string{"fetch_artwork"}
	if mediaFileID != uuid.Nil {
		wf.Add("generate_thumbnails", GenerateThumbnailsArgs{
			MediaItemID: mediaItemID,
			MediaFileID: mediaFileID,
		}, nil, &riverpro.WorkflowTaskOpts{Deps: []string{"match_metadata"}})
		wf.Add("extract_subtitles", ExtractSubtitlesArgs{
			MediaFileID: mediaFileID,
		}, nil, &riverpro.WorkflowTaskOpts{Deps: []string{"match_metadata"}})
		finalDeps = append(finalDeps, "generate_thumbnails", "extract_subtitles")
	}
	wf.Add("finalize_media", FinalizeMediaArgs{
		MediaItemID: mediaItemID,
		MediaFileID: mediaFileID,
	}, nil, &riverpro.WorkflowTaskOpts{Deps: finalDeps})

	prepared, err := wf.Prepare(ctx)
	if err != nil {
		_ = tx.Rollback(ctx)
		return 0, fmt.Errorf("prepare refresh workflow: %w", err)
	}
	res, err := m.Client.InsertManyTx(ctx, tx, prepared.Jobs)
	if err != nil {
		_ = tx.Rollback(ctx)
		return 0, fmt.Errorf("insert refresh workflow: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	if len(res) > 0 {
		return res[0].Job.ID, nil
	}
	return 0, nil
}

// =============================================================================
// Stage 1: Discovery (ScanLibrary)
// =============================================================================

func (m *Manager) workScanLibrary(ctx context.Context, job *river.Job[ScanLibraryArgs]) error {
	lib, err := m.q.GetLibrary(ctx, job.Args.LibraryID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}

	existingFiles, err := m.q.ListMediaFilesByLibrary(ctx, lib.ID)
	if err != nil {
		return err
	}
	byPath := make(map[string]gendb.MediaFile, len(existingFiles))
	for _, f := range existingFiles {
		byPath[f.FilePath] = f
	}

	seenPaths := make(map[string]struct{})
	var discoveredPaths []string
	for _, root := range lib.Paths {
		if _, err := os.Stat(root); err != nil {
			continue
		}
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if scanner.IsVideoFile(p) {
				discoveredPaths = append(discoveredPaths, p)
			}
			return nil
		})
	}

	m.publish("library.scan_progress", map[string]any{
		"libraryId":  lib.ID,
		"stage":      "discovering",
		"totalFiles": len(discoveredPaths),
		"processed":  0,
	})

	processed := 0
	for _, path := range discoveredPaths {
		seenPaths[path] = struct{}{}
		st, err := os.Stat(path)
		if err != nil {
			continue
		}
		size := st.Size()
		mtime := st.ModTime().UTC().Truncate(time.Microsecond)

		if existing, ok := byPath[path]; ok {
			if existing.FileSize == size && existing.FileMtime.Valid && existing.FileMtime.Time.UTC().Truncate(time.Microsecond).Equal(mtime) && !existing.MissingSince.Valid {
				processed++
				continue
			}
		}

		fileHash, _, err := scanner.ComputePartialXXHash64(path)
		if err != nil {
			m.logger.Warn("partial xxhash64 failed", "path", path, "err", err)
			continue
		}

		// Instant move/rename detection without re-probing via partial xxHash64 + file size.
		if moved, err := m.q.FindMissingMediaFileByHashAndSize(ctx, gendb.FindMissingMediaFileByHashAndSizeParams{
			LibraryID: lib.ID,
			FileHash:  fileHash,
			FileSize:  size,
		}); err == nil && moved.FilePath != path {
			if _, statErr := os.Stat(moved.FilePath); os.IsNotExist(statErr) {
				if _, relErr := m.q.RelocateMediaFile(ctx, gendb.RelocateMediaFileParams{
					ID:        moved.ID,
					FilePath:  path,
					FileMtime: pgtype.Timestamptz{Time: mtime, Valid: true},
				}); relErr == nil {
					seenPaths[moved.FilePath] = struct{}{}
					processed++
					continue
				}
			}
		}

		// Atomically insert new media_file and enqueue ProbeFileArgs via InsertTx.
		tx, err := m.pool.Begin(ctx)
		if err != nil {
			return err
		}
		qtx := m.q.WithTx(tx)

		var mediaFileID uuid.UUID
		if existing, ok := byPath[path]; ok {
			mediaFileID = existing.ID
		} else {
			newID, err := uuid.NewV7()
			if err != nil {
				_ = tx.Rollback(ctx)
				return err
			}
			parsed := scanner.ParseFilename(path, lib.Kind)
			var edition pgtype.Text
			if parsed.Edition != "" {
				edition = pgtype.Text{String: parsed.Edition, Valid: true}
			}
			mf, err := qtx.CreateMediaFile(ctx, gendb.CreateMediaFileParams{
				ID:        newID,
				LibraryID: lib.ID,
				FilePath:  path,
				FileSize:  size,
				FileMtime: pgtype.Timestamptz{Time: mtime, Valid: true},
				FileHash:  fileHash,
				Container: strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), "."),
				Edition:   edition,
			})
			if err != nil {
				_ = tx.Rollback(ctx)
				return err
			}
			mediaFileID = mf.ID
		}

		if _, err := m.Client.InsertTx(ctx, tx, ProbeFileArgs{
			LibraryID:   lib.ID,
			LibraryKind: lib.Kind,
			MediaFileID: mediaFileID,
		}, nil); err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}

		processed++
		m.publish("library.scan_progress", map[string]any{
			"libraryId":  lib.ID,
			"stage":      "scanning",
			"totalFiles": len(discoveredPaths),
			"processed":  processed,
		})
	}

	// Mark vanished files with missing_since instead of deleting watch history immediately.
	for path, existing := range byPath {
		if _, stillThere := seenPaths[path]; !stillThere {
			if _, err := os.Stat(path); os.IsNotExist(err) {
				_ = m.q.MarkMediaFileMissing(ctx, existing.ID)
			}
		}
	}

	_ = m.q.UpdateLibraryLastScanned(ctx, lib.ID)
	m.publish("library.scan_progress", map[string]any{
		"libraryId":  lib.ID,
		"stage":      "completed",
		"totalFiles": len(discoveredPaths),
		"processed":  processed,
	})
	return nil
}

// =============================================================================
// Stage 2: Fast Ingestion (ProbeFile -> Enqueue riverworkflow DAG)
// =============================================================================

func (m *Manager) workProbeFile(ctx context.Context, job *river.Job[ProbeFileArgs]) error {
	mf, err := m.q.GetMediaFile(ctx, job.Args.MediaFileID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}

	parsed := scanner.ParseFilename(mf.FilePath, job.Args.LibraryKind)
	probeRes, err := m.prober.ProbeFile(ctx, mf.FilePath)
	if err != nil {
		return err
	}

	resLabel := probeRes.Resolution
	if resLabel == "" {
		resLabel = parsed.Resolution
	}
	hdrLabel := probeRes.HDRFormat
	if hdrLabel == "" {
		hdrLabel = parsed.HDRFormat
	}

	videoJSON, _ := json.Marshal(probeRes.Video)
	audioJSON, _ := json.Marshal(probeRes.AudioTracks)
	subJSON, _ := json.Marshal(probeRes.Subtitles)

	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return err
	}
	qtx := m.q.WithTx(tx)
	// Serialize logical media item creation per (kind, lowercase title) so concurrent
	// episode probes for the same series never create duplicate series rows.
	if _, lockErr := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, parsed.Kind+":"+strings.ToLower(parsed.Title)); lockErr != nil {
		_ = tx.Rollback(ctx)
		return lockErr
	}

	// Resolve or create logical MediaItem (strict separation from physical MediaFile).
	var yearArg pgtype.Int4
	if parsed.Year > 0 {
		yearArg = pgtype.Int4{Int32: int32(parsed.Year), Valid: true}
	}
	item, err := qtx.FindMediaItemByTitleAndKind(ctx, gendb.FindMediaItemByTitleAndKindParams{
		Kind:        parsed.Kind,
		Lower:       parsed.Title,
		ReleaseYear: yearArg,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		itemID, idErr := uuid.NewV7()
		if idErr != nil {
			_ = tx.Rollback(ctx)
			return idErr
		}
		var runtimeSecs pgtype.Int4
		if probeRes.Duration > 0 {
			runtimeSecs = pgtype.Int4{Int32: int32(probeRes.Duration), Valid: true}
		}
		item, err = qtx.CreateMediaItem(ctx, gendb.CreateMediaItemParams{
			ID:             itemID,
			Kind:           parsed.Kind,
			Title:          parsed.Title,
			ReleaseYear:    yearArg,
			RuntimeSeconds: runtimeSecs,
			Genres:         []string{},
			ExternalIds:    []byte(`{}`),
			AccentColor:    "#FFFFFF",
		})
	}
	if err != nil {
		_ = tx.Rollback(ctx)
		return err
	}

	var episodeID uuid.NullUUID
	if parsed.Kind == "series" {
		seasonNum := max(1, parsed.Season)
		epNum := max(1, parsed.Episode)

		seasonUUID, _ := uuid.NewV7()
		season, err := qtx.UpsertSeason(ctx, gendb.UpsertSeasonParams{
			ID:           seasonUUID,
			MediaItemID:  item.ID,
			SeasonNumber: int32(seasonNum),
			Title:        fmt.Sprintf("Season %d", seasonNum),
		})
		if err != nil {
			_ = tx.Rollback(ctx)
			return err
		}

		var absNum pgtype.Int4
		if parsed.AbsoluteNumber > 0 {
			absNum = pgtype.Int4{Int32: int32(parsed.AbsoluteNumber), Valid: true}
		}
		var epRuntime pgtype.Int4
		if probeRes.Duration > 0 {
			epRuntime = pgtype.Int4{Int32: int32(probeRes.Duration), Valid: true}
		}
		epUUID, _ := uuid.NewV7()
		ep, err := qtx.UpsertEpisode(ctx, gendb.UpsertEpisodeParams{
			ID:             epUUID,
			SeasonID:       season.ID,
			MediaItemID:    item.ID,
			SeasonNumber:   int32(seasonNum),
			EpisodeNumber:  int32(epNum),
			AbsoluteNumber: absNum,
			Title:          fmt.Sprintf("Episode %d", epNum),
			RuntimeSeconds: epRuntime,
		})
		if err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		episodeID = uuid.NullUUID{UUID: ep.ID, Valid: true}
	}

	var resText, hdrText, editionText pgtype.Text
	if resLabel != "" {
		resText = pgtype.Text{String: resLabel, Valid: true}
	}
	if hdrLabel != "" {
		hdrText = pgtype.Text{String: hdrLabel, Valid: true}
	}
	if parsed.Edition != "" {
		editionText = pgtype.Text{String: parsed.Edition, Valid: true}
	}

	if _, err := qtx.UpdateMediaFileProbe(ctx, gendb.UpdateMediaFileProbeParams{
		ID:             mf.ID,
		MediaItemID:    uuid.NullUUID{UUID: item.ID, Valid: true},
		EpisodeID:      episodeID,
		Container:      probeRes.Container,
		VideoSpec:      videoJSON,
		AudioTracks:    audioJSON,
		SubtitleTracks: subJSON,
		Resolution:     resText,
		HdrFormat:      hdrText,
		Bitrate:        probeRes.Bitrate,
		DurationSecs:   probeRes.Duration,
		Edition:        editionText,
	}); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}

	// Atomically enqueue Stage 3 Enrichment DAG via riverworkflow.
	wf := m.Client.NewWorkflow(&riverpro.WorkflowOpts{
		Name: fmt.Sprintf("enrich_%s", item.ID.String()),
	})
	wf.Add("match_metadata", MatchMetadataArgs{
		MediaItemID: item.ID,
		MediaFileID: mf.ID,
		MediaKind:   parsed.Kind,
		Title:       parsed.Title,
		Year:        parsed.Year,
	}, nil, nil)

	wf.Add("fetch_artwork", FetchArtworkArgs{
		MediaItemID: item.ID,
	}, nil, &riverpro.WorkflowTaskOpts{
		Deps: []string{"match_metadata"},
	})

	wf.Add("generate_thumbnails", GenerateThumbnailsArgs{
		MediaItemID: item.ID,
		MediaFileID: mf.ID,
	}, nil, &riverpro.WorkflowTaskOpts{
		Deps: []string{"match_metadata"},
	})

	wf.Add("extract_subtitles", ExtractSubtitlesArgs{
		MediaFileID: mf.ID,
	}, nil, &riverpro.WorkflowTaskOpts{
		Deps: []string{"match_metadata"},
	})

	wf.Add("finalize_media", FinalizeMediaArgs{
		MediaItemID: item.ID,
		MediaFileID: mf.ID,
	}, nil, &riverpro.WorkflowTaskOpts{
		Deps: []string{"fetch_artwork", "generate_thumbnails", "extract_subtitles"},
	})

	prepared, err := wf.Prepare(ctx)
	if err != nil {
		_ = tx.Rollback(ctx)
		return fmt.Errorf("prepare enrichment workflow: %w", err)
	}
	if _, err := m.Client.InsertManyTx(ctx, tx, prepared.Jobs); err != nil {
		_ = tx.Rollback(ctx)
		return fmt.Errorf("insert enrichment workflow: %w", err)
	}

	return tx.Commit(ctx)
}

// =============================================================================
// Stage 3: Enrichment DAG Workers
// =============================================================================

func (m *Manager) workMatchMetadata(ctx context.Context, job *river.Job[MatchMetadataArgs]) error {
	existing, err := m.q.GetMediaItem(ctx, job.Args.MediaItemID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	if existing.MetadataLocked {
		return nil
	}

	var nfo *scanner.NFOMetadata
	if job.Args.MediaFileID != uuid.Nil {
		if mf, mfErr := m.q.GetMediaFile(ctx, job.Args.MediaFileID); mfErr == nil {
			nfo, _ = scanner.DiscoverAndParseNFO(mf.FilePath)
		}
	}

	extIDs := make(map[string]string)
	// Start with existing external IDs if present, then fold in .nfo IDs so first scans
	// can perform exact FetchByTMDBID lookups against the local catalog.
	_ = json.Unmarshal(existing.ExternalIds, &extIDs)
	if nfo != nil {
		for k, v := range nfo.ExternalIDs {
			if strings.TrimSpace(v) != "" {
				extIDs[k] = strings.TrimSpace(v)
			}
		}
	}

	var match *scanner.MetadataMatch
	if m.meta != nil {
		var matchErr error
		if tmdbID := strings.TrimSpace(extIDs["tmdb"]); tmdbID != "" {
			if byID, ok := m.meta.(scanner.MetadataByIDProvider); ok {
				match, matchErr = byID.FetchByTMDBID(ctx, job.Args.MediaKind, tmdbID)
			}
		}
		if match == nil {
			match, matchErr = m.meta.Match(ctx, job.Args.MediaKind, job.Args.Title, job.Args.Year)
		}
		if matchErr != nil && match == nil {
			m.logger.Warn("metadata match failed, continuing with local metadata", "title", job.Args.Title, "err", matchErr)
		}
	}

	if nfo == nil && match == nil {
		return nil
	}

	title := job.Args.Title
	var origTitleStr, overviewStr, taglineStr, contentRatingStr string
	var yearVal, runtimeVal int
	var ratingVal float64
	var genres, studios []string
	var credits []scanner.NFOCredit

	if match != nil {
		if match.Title != "" {
			title = match.Title
		}
		origTitleStr = match.OriginalTitle
		overviewStr = match.Overview
		taglineStr = match.Tagline
		contentRatingStr = match.ContentRating
		yearVal = match.ReleaseYear
		ratingVal = match.Rating
		runtimeVal = match.RuntimeSecs
		genres = match.Genres
		studios = match.Studios
		credits = match.Credits
		for k, v := range match.ExternalIDs {
			extIDs[k] = v
		}
	}

	// Sidecar Kodi/Jellyfin .nfo takes precedence for zero-friction migration fidelity.
	if nfo != nil {
		if nfo.Title != "" {
			title = nfo.Title
		}
		if nfo.OriginalTitle != "" {
			origTitleStr = nfo.OriginalTitle
		}
		if nfo.Overview != "" {
			overviewStr = nfo.Overview
		}
		if nfo.Tagline != "" {
			taglineStr = nfo.Tagline
		}
		if nfo.Year > 0 {
			yearVal = nfo.Year
		}
		if nfo.Rating > 0 {
			ratingVal = nfo.Rating
		}
		if nfo.ContentRating != "" {
			contentRatingStr = nfo.ContentRating
		}
		if len(nfo.Genres) > 0 {
			genres = nfo.Genres
		}
		if len(nfo.Studios) > 0 {
			studios = nfo.Studios
		}
		for k, v := range nfo.ExternalIDs {
			extIDs[k] = v
		}
	}

	if title == "" {
		title = existing.Title
	}
	extJSON, _ := json.Marshal(extIDs)

	var origTitle, overview, tagline, contentRating pgtype.Text
	if origTitleStr != "" {
		origTitle = pgtype.Text{String: origTitleStr, Valid: true}
	}
	if overviewStr != "" {
		overview = pgtype.Text{String: overviewStr, Valid: true}
	}
	if taglineStr != "" {
		tagline = pgtype.Text{String: taglineStr, Valid: true}
	}
	if contentRatingStr != "" {
		contentRating = pgtype.Text{String: contentRatingStr, Valid: true}
	}
	var year, runtimeSecs pgtype.Int4
	if yearVal > 0 {
		year = pgtype.Int4{Int32: int32(yearVal), Valid: true}
	}
	if runtimeVal > 0 {
		runtimeSecs = pgtype.Int4{Int32: int32(runtimeVal), Valid: true}
	}
	var rating pgtype.Float8
	if ratingVal > 0 {
		rating = pgtype.Float8{Float64: ratingVal, Valid: true}
	}

	contentRatingRank := existing.ContentRatingRank
	if contentRatingStr != "" {
		contentRatingRank = scanner.ContentRatingRank(contentRatingStr)
	}

	if _, err := m.q.UpdateMediaItemRichMetadata(ctx, gendb.UpdateMediaItemRichMetadataParams{
		ID:                job.Args.MediaItemID,
		Title:             title,
		OriginalTitle:     origTitle,
		Overview:          overview,
		Tagline:           tagline,
		ReleaseYear:       year,
		Rating:            rating,
		RuntimeSeconds:    runtimeSecs,
		ContentRating:     contentRating,
		ContentRatingRank: contentRatingRank,
		Genres:            genres,
		Studios:           studios,
		ExternalIds:       extJSON,
	}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}

	if nfo != nil && len(nfo.Credits) > 0 {
		credits = nfo.Credits
	}
	for _, c := range credits {
		personID, _ := uuid.NewV7()
		person, pErr := m.q.UpsertPerson(ctx, gendb.UpsertPersonParams{
			ID:          personID,
			Name:        c.Name,
			ProfileKey:  pgtype.Text{String: c.ProfileURL, Valid: c.ProfileURL != ""},
			ExternalIds: []byte(`{}`),
		})
		if pErr != nil {
			continue
		}
		var charName pgtype.Text
		if c.CharacterName != "" {
			charName = pgtype.Text{String: c.CharacterName, Valid: true}
		}
		_ = m.q.UpsertMediaCredit(ctx, gendb.UpsertMediaCreditParams{
			MediaItemID:   job.Args.MediaItemID,
			PersonID:      person.ID,
			Role:          c.Role,
			CharacterName: charName,
			CreditOrder:   int32(c.Order),
		})
	}

	if match != nil && (match.PosterURL != "" || match.BackdropURL != "") {
		return river.RecordOutput(ctx, map[string]string{
			"poster_url":   match.PosterURL,
			"backdrop_url": match.BackdropURL,
		})
	}
	return nil
}

func (m *Manager) workFetchArtwork(ctx context.Context, job *river.Job[FetchArtworkArgs]) error {
	posterURL := job.Args.PosterURL
	backdropURL := job.Args.BackdropURL

	if posterURL == "" && backdropURL == "" {
		// Check if upstream match_metadata recorded artwork URLs via workflow metadata.
		var wfMeta struct {
			WorkflowID string `json:"workflow_id"`
		}
		if json.Unmarshal(job.Metadata, &wfMeta) == nil && wfMeta.WorkflowID != "" {
			wf := m.Client.NewWorkflow(&riverpro.WorkflowOpts{ID: wfMeta.WorkflowID})
			if deps, err := wf.LoadDeps(ctx, "fetch_artwork", nil); err == nil {
				var out map[string]string
				if deps.Output("match_metadata", &out) == nil {
					posterURL = out["poster_url"]
					backdropURL = out["backdrop_url"]
				}
			}
		}
	}

	if posterURL == "" && backdropURL == "" {
		return nil
	}

	httpClient := &http.Client{Timeout: 8 * time.Second}
	var posterKey, backdropKey pgtype.Text
	accent := "#FFFFFF"

	if posterURL != "" {
		if raw, err := downloadBytes(ctx, httpClient, posterURL); err == nil && len(raw) > 0 {
			if key, _, err := m.cache.PutBytes("artwork", "jpg", raw); err == nil {
				posterKey = pgtype.Text{String: key, Valid: true}
				accent = media.ExtractAccentColor(raw)
			}
		}
	}
	if backdropURL != "" {
		if raw, err := downloadBytes(ctx, httpClient, backdropURL); err == nil && len(raw) > 0 {
			if key, _, err := m.cache.PutBytes("artwork", "jpg", raw); err == nil {
				backdropKey = pgtype.Text{String: key, Valid: true}
				if accent == "#FFFFFF" {
					accent = media.ExtractAccentColor(raw)
				}
			}
		}
	}

	if !posterKey.Valid && !backdropKey.Valid {
		return nil
	}
	_, err := m.q.UpdateMediaItemArtwork(ctx, gendb.UpdateMediaItemArtworkParams{
		ID:          job.Args.MediaItemID,
		PosterKey:   posterKey,
		BackdropKey: backdropKey,
		AccentColor: accent,
	})
	return err
}

func (m *Manager) workGenerateThumbnails(ctx context.Context, job *river.Job[GenerateThumbnailsArgs]) error {
	mf, err := m.q.GetMediaFile(ctx, job.Args.MediaFileID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}

	bundle, err := m.prober.GenerateThumbnailsAndTrickplay(ctx, mf.ID.String(), mf.FilePath)
	if err != nil {
		return err
	}

	var thumbKey, spriteKey, vttKey pgtype.Text
	if bundle.ThumbnailKey != "" {
		thumbKey = pgtype.Text{String: bundle.ThumbnailKey, Valid: true}
	}
	if bundle.SpriteKey != "" {
		spriteKey = pgtype.Text{String: bundle.SpriteKey, Valid: true}
	}
	if bundle.VTTKey != "" {
		vttKey = pgtype.Text{String: bundle.VTTKey, Valid: true}
	}

	if _, err := m.q.UpdateMediaFileThumbnails(ctx, gendb.UpdateMediaFileThumbnailsParams{
		ID:           mf.ID,
		ThumbnailKey: thumbKey,
		SpriteKey:    spriteKey,
		VttKey:       vttKey,
	}); err != nil {
		return err
	}

	if mf.EpisodeID.Valid && thumbKey.Valid {
		_ = m.q.UpdateEpisodeStill(ctx, gendb.UpdateEpisodeStillParams{
			ID:       mf.EpisodeID.UUID,
			StillKey: thumbKey,
		})
	}

	// If item still has default #FFFFFF accent color or no poster, populate from video frame.
	if item, err := m.q.GetMediaItem(ctx, job.Args.MediaItemID); err == nil {
		var posterArg pgtype.Text
		accentVal := item.AccentColor
		changed := false
		if !item.PosterKey.Valid && thumbKey.Valid {
			posterArg = thumbKey
			changed = true
		}
		if item.AccentColor == "#FFFFFF" && bundle.AccentColor != "" && bundle.AccentColor != "#FFFFFF" {
			accentVal = bundle.AccentColor
			changed = true
		}
		if changed {
			_, _ = m.q.UpdateMediaItemArtwork(ctx, gendb.UpdateMediaItemArtworkParams{
				ID:          item.ID,
				PosterKey:   posterArg,
				AccentColor: accentVal,
			})
		}
	}

	return nil
}

func (m *Manager) workExtractSubtitles(ctx context.Context, job *river.Job[ExtractSubtitlesArgs]) error {
	mf, err := m.q.GetMediaFile(ctx, job.Args.MediaFileID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	tracks := m.prober.CacheSidecarSubtitles(mf.FilePath)
	if len(tracks) == 0 {
		return nil
	}
	b, _ := json.Marshal(tracks)
	return m.q.UpdateMediaFileSubtitles(ctx, gendb.UpdateMediaFileSubtitlesParams{
		ID:             mf.ID,
		SubtitleTracks: b,
	})
}

func (m *Manager) workFinalizeMedia(ctx context.Context, job *river.Job[FinalizeMediaArgs]) error {
	if err := m.q.RefreshMediaItemSearchVector(ctx, job.Args.MediaItemID); err != nil {
		return err
	}
	if m.onMediaReady != nil {
		m.onMediaReady(ctx, job.Args.MediaItemID)
	}
	m.publish("library.item_ready", map[string]any{
		"mediaItemId": job.Args.MediaItemID,
		"mediaFileId": job.Args.MediaFileID,
	})
	return nil
}

// =============================================================================
// Stage 4: Maintenance (Missing-File Grace Period & Orphan Cache GC)
// =============================================================================

func (m *Manager) workMaintenanceCleanup(ctx context.Context, job *river.Job[MaintenanceCleanupArgs]) error {
	grace := m.grace
	if job.Args.MissingGraceHours > 0 {
		grace = time.Duration(job.Args.MissingGraceHours) * time.Hour
	}
	cutoff := time.Now().UTC().Add(-grace)
	deleted, err := m.q.DeleteExpiredMissingMediaFiles(ctx, pgtype.Timestamptz{Time: cutoff, Valid: true})
	if err != nil {
		return err
	}

	keys, err := m.q.ListReferencedCacheKeys(ctx)
	if err != nil {
		return err
	}
	refSet := make(map[string]struct{}, len(keys))
	for _, k := range keys {
		if k.Valid && k.String != "" {
			refSet[k.String] = struct{}{}
		}
	}
	purged, err := m.cache.PurgeOrphans(refSet)
	if err != nil {
		return err
	}

	m.logger.Info("maintenance cleanup completed", "expired_files_deleted", deleted, "orphan_cache_removed", purged)
	return nil
}

func (m *Manager) workSyncCatalog(ctx context.Context, _ *river.Job[SyncCatalogArgs]) error {
	if m.catalogSync == nil {
		return nil
	}
	res, err := m.catalogSync.SyncNow(ctx)
	if err != nil {
		return err
	}
	if m.onCatalogSynced != nil {
		m.onCatalogSynced()
	}
	m.publish("catalog.synced", map[string]any{
		"mode":           res.Mode,
		"epoch":          res.State.Epoch,
		"recordsApplied": res.RecordsApplied,
		"shelvesUpdated": res.Shelves != nil,
	})
	return nil
}

func (m *Manager) publish(eventType string, payload any) {
	if m.hub != nil {
		m.hub.Publish(eventType, payload)
	}
}

func downloadBytes(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 15<<20))
}
