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

func toOASAddon(a gendb.Addon) oas.Addon {
	out := oas.Addon{
		ID:          toOasUUID(a.ID),
		Name:        a.Name,
		ManifestUrl: a.ManifestUrl,
		AddonId:     a.AddonID,
		Version:     a.Version,
		Priority:    a.Priority,
		Enabled:     a.Enabled,
		CreatedAt:   a.CreatedAt.Time,
	}
	if a.Description.Valid {
		out.Description = oas.NewOptString(a.Description.String)
	}
	return out
}

func (h *Handler) ListAddons(ctx context.Context) (oas.ListAddonsRes, error) {
	rows, err := h.queries.ListAddons(ctx)
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.ListAddonsInternalServerError)(&e), nil
	}
	items := make([]oas.Addon, 0, len(rows))
	for _, r := range rows {
		items = append(items, toOASAddon(r))
	}
	return &oas.AddonListResponse{Items: items}, nil
}

func (h *Handler) CreateAddon(ctx context.Context, req *oas.CreateAddonRequest) (oas.CreateAddonRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.CreateAddonUnauthorized)(&e), nil
	}
	if claims.Role != "admin" {
		e := errEnv("forbidden", "admin role required to manage addons")
		return (*oas.CreateAddonForbidden)(&e), nil
	}
	manifestURL := strings.TrimSpace(req.ManifestUrl)
	if manifestURL == "" || (!strings.HasPrefix(manifestURL, "http://") && !strings.HasPrefix(manifestURL, "https://")) {
		e := errEnv("invalid_input", "valid http(s) manifestUrl is required")
		return (*oas.CreateAddonBadRequest)(&e), nil
	}

	manifest, err := h.resolver.FetchManifest(ctx, manifestURL)
	if err != nil {
		e := errEnv("manifest_error", err.Error())
		return (*oas.CreateAddonBadRequest)(&e), nil
	}

	name := manifest.Name
	if req.Name.Set && strings.TrimSpace(req.Name.Value) != "" {
		name = strings.TrimSpace(req.Name.Value)
	}
	priority := int32(100)
	if req.Priority.Set {
		priority = req.Priority.Value
	}
	enabled := true
	if req.Enabled.Set {
		enabled = req.Enabled.Value
	}
	var desc pgtype.Text
	if manifest.Description != "" {
		desc = pgtype.Text{String: manifest.Description, Valid: true}
	}

	id, err := uuid.NewV7()
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.CreateAddonInternalServerError)(&e), nil
	}
	row, err := h.queries.CreateAddon(ctx, gendb.CreateAddonParams{
		ID:           id,
		Name:         name,
		ManifestUrl:  manifestURL,
		AddonID:      manifest.ID,
		Version:      manifest.Version,
		Description:  desc,
		ManifestJson: manifest.Raw,
		Priority:     priority,
		Enabled:      enabled,
	})
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			e := errEnv("conflict", "addon with this manifestUrl already exists")
			return (*oas.CreateAddonConflict)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.CreateAddonInternalServerError)(&e), nil
	}
	out := toOASAddon(row)
	return &out, nil
}

func (h *Handler) UpdateAddon(ctx context.Context, req *oas.UpdateAddonRequest, params oas.UpdateAddonParams) (oas.UpdateAddonRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.UpdateAddonUnauthorized)(&e), nil
	}
	if claims.Role != "admin" {
		e := errEnv("forbidden", "admin role required to manage addons")
		return (*oas.UpdateAddonForbidden)(&e), nil
	}
	var name pgtype.Text
	if req.Name.Set {
		name = pgtype.Text{String: strings.TrimSpace(req.Name.Value), Valid: true}
	}
	var priority pgtype.Int4
	if req.Priority.Set {
		priority = pgtype.Int4{Int32: req.Priority.Value, Valid: true}
	}
	var enabled pgtype.Bool
	if req.Enabled.Set {
		enabled = pgtype.Bool{Bool: req.Enabled.Value, Valid: true}
	}

	row, err := h.queries.UpdateAddon(ctx, gendb.UpdateAddonParams{
		ID:       fromOasUUID(params.AddonId),
		Name:     name,
		Priority: priority,
		Enabled:  enabled,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			e := errEnv("not_found", "addon not found")
			return (*oas.UpdateAddonNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.UpdateAddonInternalServerError)(&e), nil
	}
	out := toOASAddon(row)
	return &out, nil
}

func (h *Handler) DeleteAddon(ctx context.Context, params oas.DeleteAddonParams) (oas.DeleteAddonRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.DeleteAddonUnauthorized)(&e), nil
	}
	if claims.Role != "admin" {
		e := errEnv("forbidden", "admin role required to manage addons")
		return (*oas.DeleteAddonForbidden)(&e), nil
	}
	n, err := h.queries.DeleteAddon(ctx, fromOasUUID(params.AddonId))
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.DeleteAddonInternalServerError)(&e), nil
	}
	if n == 0 {
		e := errEnv("not_found", "addon not found")
		return (*oas.DeleteAddonNotFound)(&e), nil
	}
	return &oas.DeleteAddonNoContent{}, nil
}
