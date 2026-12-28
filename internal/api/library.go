package api

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	gendb "github.com/divyam234/aether/gen/db"
	"github.com/divyam234/aether/gen/oas"
	"github.com/divyam234/aether/internal/auth"
)

func (h *Handler) ListLibraries(ctx context.Context) (oas.ListLibrariesRes, error) {
	rows, err := h.queries.ListLibraries(ctx)
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.ListLibrariesInternalServerError)(&e), nil
	}
	items := make([]oas.Library, 0, len(rows))
	for _, r := range rows {
		items = append(items, toOASLibrary(r))
	}
	return &oas.LibraryListResponse{Items: items}, nil
}

func (h *Handler) CreateLibrary(ctx context.Context, req *oas.CreateLibraryRequest) (oas.CreateLibraryRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.CreateLibraryUnauthorized)(&e), nil
	}
	if claims.Role != "admin" {
		e := errEnv("forbidden", "admin role required to manage libraries")
		return (*oas.CreateLibraryForbidden)(&e), nil
	}
	if strings.TrimSpace(req.Name) == "" || len(req.Paths) == 0 {
		e := errEnv("invalid_input", "name and at least one path are required")
		return (*oas.CreateLibraryBadRequest)(&e), nil
	}

	autoScan := true
	if req.AutoScan.Set {
		autoScan = req.AutoScan.Value
	}
	id, err := uuid.NewV7()
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.CreateLibraryInternalServerError)(&e), nil
	}
	lib, err := h.queries.CreateLibrary(ctx, gendb.CreateLibraryParams{
		ID:            id,
		Name:          strings.TrimSpace(req.Name),
		Kind:          string(req.Kind),
		Paths:         req.Paths,
		ScannerConfig: []byte(`{}`),
		AutoScan:      autoScan,
	})
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.CreateLibraryInternalServerError)(&e), nil
	}
	if autoScan && h.watcher != nil {
		_ = h.watcher.WatchLibrary(lib.ID, lib.Paths)
	}
	out := toOASLibrary(lib)
	return &out, nil
}

func (h *Handler) UpdateLibrary(ctx context.Context, req *oas.UpdateLibraryRequest, params oas.UpdateLibraryParams) (oas.UpdateLibraryRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.UpdateLibraryUnauthorized)(&e), nil
	}
	if claims.Role != "admin" {
		e := errEnv("forbidden", "admin role required to update libraries")
		return (*oas.UpdateLibraryForbidden)(&e), nil
	}
	arg := gendb.UpdateLibraryParams{
		ID: fromOasUUID(params.LibraryId),
	}
	if req.Name.Set {
		name := strings.TrimSpace(req.Name.Value)
		if name == "" {
			e := errEnv("invalid_input", "library name cannot be empty")
			return (*oas.UpdateLibraryBadRequest)(&e), nil
		}
		arg.Name = pgtype.Text{String: name, Valid: true}
	}
	if len(req.Paths) > 0 {
		arg.Paths = req.Paths
	}
	if req.AutoScan.Set {
		arg.AutoScan = pgtype.Bool{Bool: req.AutoScan.Value, Valid: true}
	}
	lib, err := h.queries.UpdateLibrary(ctx, arg)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			e := errEnv("not_found", "library not found")
			return (*oas.UpdateLibraryNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.UpdateLibraryInternalServerError)(&e), nil
	}
	if h.watcher != nil {
		h.watcher.UnwatchLibrary(lib.ID)
		if lib.AutoScan {
			_ = h.watcher.WatchLibrary(lib.ID, lib.Paths)
		}
	}
	out := toOASLibrary(lib)
	return &out, nil
}

func (h *Handler) DeleteLibrary(ctx context.Context, params oas.DeleteLibraryParams) (oas.DeleteLibraryRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.DeleteLibraryUnauthorized)(&e), nil
	}
	if claims.Role != "admin" {
		e := errEnv("forbidden", "admin role required to delete libraries")
		return (*oas.DeleteLibraryForbidden)(&e), nil
	}
	libID := fromOasUUID(params.LibraryId)
	n, err := h.queries.DeleteLibrary(ctx, libID)
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.DeleteLibraryInternalServerError)(&e), nil
	}
	if n == 0 {
		e := errEnv("not_found", "library not found")
		return (*oas.DeleteLibraryNotFound)(&e), nil
	}
	if h.watcher != nil {
		h.watcher.UnwatchLibrary(libID)
	}
	return &oas.DeleteLibraryNoContent{}, nil
}

func (h *Handler) TriggerLibraryScan(ctx context.Context, params oas.TriggerLibraryScanParams) (oas.TriggerLibraryScanRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.TriggerLibraryScanUnauthorized)(&e), nil
	}
	if claims.Role != "admin" {
		e := errEnv("forbidden", "admin role required to trigger library scans")
		return (*oas.TriggerLibraryScanForbidden)(&e), nil
	}
	libID := fromOasUUID(params.LibraryId)
	if _, err := h.queries.GetLibrary(ctx, libID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			e := errEnv("not_found", "library not found")
			return (*oas.TriggerLibraryScanNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.TriggerLibraryScanInternalServerError)(&e), nil
	}
	jobID, err := h.jobsMgr.EnqueueLibraryScan(ctx, libID)
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.TriggerLibraryScanInternalServerError)(&e), nil
	}
	return &oas.ScanTriggerResponse{
		LibraryId: params.LibraryId,
		JobId:     jobID,
		Status:    "queued",
	}, nil
}
