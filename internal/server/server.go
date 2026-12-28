package server

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	gendb "github.com/divyam234/aether/gen/db"
	"github.com/divyam234/aether/gen/oas"
	"github.com/divyam234/aether/internal/api"
	"github.com/divyam234/aether/internal/auth"
	"github.com/divyam234/aether/internal/catalogsync"
	"github.com/divyam234/aether/internal/config"
	"github.com/divyam234/aether/internal/db"
	"github.com/divyam234/aether/internal/debrid"
	"github.com/divyam234/aether/internal/discovery"
	"github.com/divyam234/aether/internal/embeddings"
	"github.com/divyam234/aether/internal/jobs"
	"github.com/divyam234/aether/internal/media"
	"github.com/divyam234/aether/internal/resolver"
	"github.com/divyam234/aether/internal/scanner"
	"github.com/divyam234/aether/internal/stream"
	"github.com/divyam234/aether/internal/telemetry"
	"github.com/divyam234/aether/internal/watchparty"
	"github.com/divyam234/aether/web"
	"github.com/google/uuid"
)

type App struct {
	Config   config.Config
	Store    *db.Store
	Cache    *media.Cache
	Prober   *media.Prober
	Auth     *auth.Service
	Hub      *telemetry.Hub
	Jobs        *jobs.Manager
	Resolver    *resolver.Resolver
	Embeddings  *embeddings.Engine
	CatalogSync *catalogsync.Syncer
	Watcher     *scanner.Watcher
	Handler     http.Handler
	Logger      *slog.Logger
}

func New(ctx context.Context, cfg config.Config, logger *slog.Logger) (*App, error) {
	if logger == nil {
		logger = slog.Default()
	}

	if err := gendb.ConfigureSchema(cfg.DBSchema); err != nil {
		return nil, fmt.Errorf("configure database schema: %w", err)
	}
	schema := gendb.CurrentSchema()

	store, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}
	if err := db.MigrateUp(ctx, store.Pool, schema); err != nil {
		store.Close()
		return nil, err
	}

	cache, err := media.NewCache(cfg.CacheDir)
	if err != nil {
		store.Close()
		return nil, err
	}
	prober := media.NewProber(cache)
	authSvc := auth.NewService(store.Queries, cfg.JWTSecret, cfg.AccessTokenTTL, cfg.RefreshTokenTTL)
	authSvc.SetAllowRegistration(cfg.AllowRegistration)
	hub := telemetry.NewHub()
	catalogSyncer := catalogsync.NewSyncer(store.Pool, cfg.CatalogBaseURL, logger)
	metaProvider := scanner.NewCatalogMetadataProvider(catalogSyncer)
	debridMgr, err := debrid.NewManager(store.Queries, cfg.JWTSecret)
	if err != nil {
		store.Close()
		return nil, fmt.Errorf("init debrid manager: %w", err)
	}
	discoveryEngine, err := discovery.NewEngine(store.Queries, cfg.JWTSecret)
	if err != nil {
		store.Close()
		return nil, fmt.Errorf("init discovery engine: %w", err)
	}
	discoveryEngine.SetCatalogSyncer(catalogSyncer)
	embeddingsEngine, err := embeddings.NewEngine(store.Queries, cfg.JWTSecret, embeddings.EnvDefaults{
		EndpointURL: cfg.EmbeddingURL,
		Model:       cfg.EmbeddingModel,
		APIKey:      cfg.EmbeddingAPIKey,
	})
	if err != nil {
		store.Close()
		return nil, fmt.Errorf("init embeddings engine: %w", err)
	}
	discoveryEngine.SetSemanticRecommender(func(rCtx context.Context, posSeeds []discovery.SeedSignal, negIDs []uuid.UUID, exclude map[uuid.UUID]bool, limit int) []discovery.SemanticPick {
		embSeeds := make([]embeddings.SeedSignal, len(posSeeds))
		for i, s := range posSeeds {
			embSeeds[i] = embeddings.SeedSignal{ID: s.ID, Weight: s.Weight}
		}
		scored := embeddingsEngine.RecommendByProfile(rCtx, embSeeds, negIDs, exclude, limit)
		if len(scored) == 0 {
			return nil
		}
		out := make([]discovery.SemanticPick, 0, len(scored))
		for _, s := range scored {
			pct := int32(s.Score * 100)
			if pct < 0 {
				pct = 0
			} else if pct > 100 {
				pct = 100
			}
			out = append(out, discovery.SemanticPick{
				ID:           s.ID,
				Score:        float64(s.Score),
				MatchPercent: pct,
				SeedMediaID:  s.MedoidID,
			})
		}
		return out
	})
	proxySigner := stream.NewTokenSigner(cfg.JWTSecret)
	streamResolver := resolver.New(store.Queries, cfg.AddonTimeout, cfg.StreamCacheTTL).WithProxyAndDebrid(debridMgr, proxySigner)

	jobsMgr, err := jobs.NewManager(jobs.Deps{
		Pool:              store.Pool,
		Schema:            schema,
		Queries:           store.Queries,
		Prober:            prober,
		Cache:             cache,
		Metadata:          metaProvider,
		Hub:               hub,
		Logger:            logger,
		MissingGraceHours: cfg.MissingGraceHours,
		CatalogSync:       catalogSyncer,
		OnMediaReady: func(_ context.Context, id uuid.UUID) {
			embeddingsEngine.IndexMediaItemByIDAsync(id)
		},
		OnCatalogSynced: func() {
			discoveryEngine.InvalidateCache()
		},
	})
	if err != nil {
		store.Close()
		return nil, err
	}

	watcher, err := scanner.NewWatcher(func(scanCtx context.Context, libraryID uuid.UUID) error {
		_, err := jobsMgr.EnqueueLibraryScan(scanCtx, libraryID)
		return err
	}, logger)
	if err != nil {
		store.Close()
		return nil, err
	}

	wpMgr := watchparty.NewManager(hub)

	apiHandler := api.NewHandler(api.Deps{
		Pool:       store.Pool,
		Queries:    store.Queries,
		Auth:       authSvc,
		Jobs:       jobsMgr,
		Resolver:   streamResolver,
		Debrid:     debridMgr,
		Discovery:   discoveryEngine,
		Embeddings:  embeddingsEngine,
		CatalogSync: catalogSyncer,
		Watcher:     watcher,
		Hub:        hub,
		WatchParty: wpMgr,
		Version:    "1.0.0",
	})

	oasServer, err := oas.NewServer(apiHandler, apiHandler, oas.WithPathPrefix("/api/v1"))
	if err != nil {
		store.Close()
		return nil, fmt.Errorf("init ogen server: %w", err)
	}

	streamHandler := stream.NewHandler(store.Queries, cache, hub, authSvc).WithProxy(debridMgr, proxySigner)

	// Strict route isolation:
	//   /api/v1/* -> ogen zero-reflection router
	//   /stream/* -> lightweight net/http Range/HLS/Asset/SSE mux (never routed through ogen)
	root := http.NewServeMux()
	root.Handle("/api/v1/", oasServer)
	root.Handle("/stream/", streamHandler.Routes())
	if spaFS := resolveWebFS(cfg.WebDir); spaFS != nil {
		root.Handle("/", spaFSHandler(spaFS))
	}

	return &App{
		Config:   cfg,
		Store:    store,
		Cache:    cache,
		Prober:   prober,
		Auth:     authSvc,
		Hub:      hub,
		Jobs:        jobsMgr,
		Resolver:    streamResolver,
		Embeddings:  embeddingsEngine,
		CatalogSync: catalogSyncer,
		Watcher:     watcher,
		Handler:    withCORS(root),
		Logger:     logger,
	}, nil
}

func (a *App) StartBackground(ctx context.Context) error {
	if err := a.Jobs.Start(ctx); err != nil {
		return err
	}
	a.Hub.StartTelemetryLoop(ctx, 3*time.Second)

	if strings.TrimSpace(os.Getenv("AETHER_OFFLINE_DISCOVERY")) != "1" &&
		strings.TrimSpace(a.Config.CatalogBaseURL) != "" &&
		a.CatalogSync != nil &&
		!a.CatalogSync.HasSynced(ctx) {
		if _, err := a.Jobs.EnqueueCatalogSync(ctx); err != nil {
			a.Logger.Warn("failed to enqueue initial catalog sync", "err", err)
		}
	}

	// Register existing auto-scan libraries with fsnotify watcher.
	if libs, err := a.Store.Queries.ListLibraries(ctx); err == nil {
		for _, lib := range libs {
			if lib.AutoScan {
				_ = a.Watcher.WatchLibrary(lib.ID, lib.Paths)
			}
		}
	}
	go a.Watcher.Run(ctx)
	return nil
}

func (a *App) Shutdown(ctx context.Context) {
	if a.Hub != nil {
		a.Hub.Close()
	}
	if a.Jobs != nil {
		_ = a.Jobs.Stop(ctx)
	}
	if a.Store != nil {
		a.Store.Close()
	}
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Range")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Expose-Headers", "Content-Range, Accept-Ranges, Content-Length, Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func resolveWebFS(webDir string) fs.FS {
	if webDir != "" {
		dirFS := os.DirFS(filepath.Clean(webDir))
		if info, err := fs.Stat(dirFS, "index.html"); err == nil && !info.IsDir() {
			return dirFS
		}
	}
	if embeddedFS, err := web.DistFS(); err == nil {
		if info, err := fs.Stat(embeddedFS, "index.html"); err == nil && !info.IsDir() {
			return embeddedFS
		}
	}
	return nil
}

func spaFSHandler(webFS fs.FS) http.Handler {
	fileServer := http.FileServerFS(webFS)
	indexHTML, _ := fs.ReadFile(webFS, "index.html")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/stream/") {
			http.NotFound(w, r)
			return
		}
		rel := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if rel != "" && rel != "." {
			if info, err := fs.Stat(webFS, rel); err == nil && !info.IsDir() {
				fileServer.ServeHTTP(w, r)
				return
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(indexHTML)
	})
}
