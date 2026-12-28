package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/divyam234/aether/internal/catalogsync"
	"github.com/divyam234/aether/internal/config"
	"github.com/divyam234/aether/internal/db"
	"github.com/divyam234/aether/internal/server"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cfg := config.Load()

	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	switch cmd {
	case "migrate":
		dir := "up"
		if len(os.Args) > 2 {
			dir = os.Args[2]
		}
		store, err := db.Connect(ctx, cfg.DatabaseURL)
		if err != nil {
			logger.Error("database connection failed", "err", err)
			os.Exit(1)
		}
		defer store.Close()

		switch dir {
		case "up":
			if err := db.MigrateUp(ctx, store.Pool, cfg.DBSchema); err != nil {
				logger.Error("migrate up failed", "err", err)
				os.Exit(1)
			}
			logger.Info("migrations applied successfully")
		case "down":
			if err := db.MigrateDown(ctx, store.Pool, cfg.DBSchema); err != nil {
				logger.Error("migrate down failed", "err", err)
				os.Exit(1)
			}
			logger.Info("migration rolled back successfully")
		default:
			logger.Error("unknown migrate direction", "direction", dir)
			os.Exit(1)
		}

	case "catalog-sync":
		store, err := db.Connect(ctx, cfg.DatabaseURL)
		if err != nil {
			logger.Error("database connection failed", "err", err)
			os.Exit(1)
		}
		defer store.Close()
		if err := db.MigrateUp(ctx, store.Pool, cfg.DBSchema); err != nil {
			logger.Error("migrate up failed", "err", err)
			os.Exit(1)
		}
		syncer := catalogsync.NewSyncer(store.Pool, cfg.CatalogBaseURL, logger)
		res, err := syncer.SyncNow(ctx)
		if err != nil {
			logger.Error("catalog sync failed", "err", err)
			os.Exit(1)
		}
		logger.Info("catalog sync finished", "mode", res.Mode, "epoch", res.State.Epoch, "records", res.RecordsApplied, "bytes", res.BytesFetched)

	case "serve":
		app, err := server.New(ctx, cfg, logger)
		if err != nil {
			logger.Error("failed to initialize AETHER server", "err", err)
			os.Exit(1)
		}
		if err := app.StartBackground(ctx); err != nil {
			logger.Error("failed to start background workers", "err", err)
			app.Shutdown(context.Background())
			os.Exit(1)
		}

		httpSrv := &http.Server{
			Addr:              cfg.Addr,
			Handler:           app.Handler,
			ReadHeaderTimeout: 10 * time.Second,
		}

		shutdownDone := make(chan struct{})
		go func() {
			defer close(shutdownDone)
			<-ctx.Done()
			shutCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			logger.Info("shutting down AETHER server...")
			if app.Hub != nil {
				app.Hub.Close()
			}
			_ = httpSrv.Shutdown(shutCtx)
			app.Shutdown(shutCtx)
		}()

		logger.Info("AETHER media server listening", "addr", cfg.Addr)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server error", "err", err)
			stop()
			<-shutdownDone
			os.Exit(1)
		}
		<-shutdownDone

	default:
		logger.Error("unknown command", "command", cmd, "usage", "aether [serve | migrate up | migrate down | catalog-sync]")
		os.Exit(1)
	}
}
