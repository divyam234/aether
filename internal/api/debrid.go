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
	"github.com/divyam234/aether/internal/debrid"
)

func toOASDebridAccount(a gendb.DebridAccount) oas.DebridAccount {
	out := oas.DebridAccount{
		ID:         toOasUUID(a.ID),
		Provider:   oas.DebridProvider(a.Provider),
		Label:      a.Label,
		KeyPreview: a.KeyPreview,
		Priority:   a.Priority,
		Enabled:    a.Enabled,
		CreatedAt:  a.CreatedAt.Time,
	}
	if a.AccountStatus.Valid {
		out.AccountStatus = oas.NewOptString(a.AccountStatus.String)
	}
	if a.ProxyPreview != "" {
		out.ProxyPreview = oas.NewOptString(a.ProxyPreview)
	}
	if a.AccountUsername.Valid {
		out.AccountUsername = oas.NewOptString(a.AccountUsername.String)
	}
	if a.ExpiresAt.Valid {
		out.ExpiresAt = oas.NewOptDateTime(a.ExpiresAt.Time)
	}
	if a.LastCheckedAt.Valid {
		out.LastCheckedAt = oas.NewOptDateTime(a.LastCheckedAt.Time)
	}
	return out
}

func defaultDebridLabel(provider string) string {
	switch provider {
	case debrid.ProviderRealDebrid:
		return "Real-Debrid"
	case debrid.ProviderTorBox:
		return "TorBox"
	case debrid.ProviderAllDebrid:
		return "AllDebrid"
	case debrid.ProviderPremiumize:
		return "Premiumize"
	case debrid.ProviderDebridLink:
		return "Debrid-Link"
	case debrid.ProviderOffcloud:
		return "Offcloud"
	case debrid.ProviderEasyDebrid:
		return "EasyDebrid"
	default:
		return provider
	}
}

func (h *Handler) ListDebridAccounts(ctx context.Context) (oas.ListDebridAccountsRes, error) {
	rows, err := h.queries.ListDebridAccounts(ctx)
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.ListDebridAccountsInternalServerError)(&e), nil
	}
	items := make([]oas.DebridAccount, 0, len(rows))
	for _, r := range rows {
		items = append(items, toOASDebridAccount(r))
	}
	return &oas.DebridAccountListResponse{Items: items}, nil
}

func (h *Handler) CreateDebridAccount(ctx context.Context, req *oas.CreateDebridAccountRequest) (oas.CreateDebridAccountRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.CreateDebridAccountUnauthorized)(&e), nil
	}
	if claims.Role != "admin" {
		e := errEnv("forbidden", "admin role required to manage debrid accounts")
		return (*oas.CreateDebridAccountForbidden)(&e), nil
	}
	if h.debridMgr == nil {
		e := errEnv("internal_error", "debrid manager unavailable")
		return (*oas.CreateDebridAccountInternalServerError)(&e), nil
	}

	provider := string(req.Provider)
	if !debrid.IsValidProvider(provider) {
		e := errEnv("invalid_input", "unsupported debrid provider")
		return (*oas.CreateDebridAccountBadRequest)(&e), nil
	}
	encKey, preview, err := h.debridMgr.EncryptKey(req.ApiKey)
	if err != nil {
		e := errEnv("invalid_input", err.Error())
		return (*oas.CreateDebridAccountBadRequest)(&e), nil
	}
	var encProxy []byte
	var proxyPreview string
	if req.ProxyUrl.Set && strings.TrimSpace(req.ProxyUrl.Value) != "" {
		encProxy, proxyPreview, err = h.debridMgr.EncryptProxyURL(req.ProxyUrl.Value)
		if err != nil {
			e := errEnv("invalid_input", err.Error())
			return (*oas.CreateDebridAccountBadRequest)(&e), nil
		}
	}

	label := defaultDebridLabel(provider)
	if req.Label.Set && strings.TrimSpace(req.Label.Value) != "" {
		label = strings.TrimSpace(req.Label.Value)
	}
	priority := int32(100)
	if req.Priority.Set {
		priority = req.Priority.Value
	}
	enabled := true
	if req.Enabled.Set {
		enabled = req.Enabled.Value
	}

	id, err := uuid.NewV7()
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.CreateDebridAccountInternalServerError)(&e), nil
	}
	row, err := h.queries.CreateDebridAccount(ctx, gendb.CreateDebridAccountParams{
		ID:                id,
		Provider:          provider,
		Label:             label,
		ApiKeyEncrypted:   encKey,
		KeyPreview:        preview,
		ProxyUrlEncrypted: encProxy,
		ProxyPreview:      proxyPreview,
		Priority:          priority,
		Enabled:           enabled,
	})
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.CreateDebridAccountInternalServerError)(&e), nil
	}
	h.debridMgr.InvalidateCache()
	if h.resolver != nil {
		h.resolver.InvalidateCache()
	}
	out := toOASDebridAccount(row)
	return &out, nil
}

func (h *Handler) UpdateDebridAccount(ctx context.Context, req *oas.UpdateDebridAccountRequest, params oas.UpdateDebridAccountParams) (oas.UpdateDebridAccountRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.UpdateDebridAccountUnauthorized)(&e), nil
	}
	if claims.Role != "admin" {
		e := errEnv("forbidden", "admin role required to manage debrid accounts")
		return (*oas.UpdateDebridAccountForbidden)(&e), nil
	}
	if h.debridMgr == nil {
		e := errEnv("internal_error", "debrid manager unavailable")
		return (*oas.UpdateDebridAccountInternalServerError)(&e), nil
	}

	arg := gendb.UpdateDebridAccountParams{
		ID: fromOasUUID(params.AccountId),
	}
	if req.Label.Set {
		arg.Label = pgtype.Text{String: strings.TrimSpace(req.Label.Value), Valid: true}
	}
	if req.Priority.Set {
		arg.Priority = pgtype.Int4{Int32: req.Priority.Value, Valid: true}
	}
	if req.Enabled.Set {
		arg.Enabled = pgtype.Bool{Bool: req.Enabled.Value, Valid: true}
	}
	if req.ApiKey.Set && strings.TrimSpace(req.ApiKey.Value) != "" {
		enc, preview, err := h.debridMgr.EncryptKey(req.ApiKey.Value)
		if err != nil {
			e := errEnv("invalid_input", err.Error())
			return (*oas.UpdateDebridAccountBadRequest)(&e), nil
		}
		arg.ApiKeyEncrypted = enc
		arg.KeyPreview = pgtype.Text{String: preview, Valid: true}
	}
	if req.ProxyUrl.Set {
		arg.SetProxy = true
		if strings.TrimSpace(req.ProxyUrl.Value) == "" {
			arg.ProxyUrlEncrypted = nil
			arg.ProxyPreview = pgtype.Text{String: "", Valid: true}
		} else {
			enc, preview, err := h.debridMgr.EncryptProxyURL(req.ProxyUrl.Value)
			if err != nil {
				e := errEnv("invalid_input", err.Error())
				return (*oas.UpdateDebridAccountBadRequest)(&e), nil
			}
			arg.ProxyUrlEncrypted = enc
			arg.ProxyPreview = pgtype.Text{String: preview, Valid: true}
		}
	}

	row, err := h.queries.UpdateDebridAccount(ctx, arg)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			e := errEnv("not_found", "debrid account not found")
			return (*oas.UpdateDebridAccountNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.UpdateDebridAccountInternalServerError)(&e), nil
	}
	h.debridMgr.InvalidateCache()
	if h.resolver != nil {
		h.resolver.InvalidateCache()
	}
	out := toOASDebridAccount(row)
	return &out, nil
}

func (h *Handler) DeleteDebridAccount(ctx context.Context, params oas.DeleteDebridAccountParams) (oas.DeleteDebridAccountRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.DeleteDebridAccountUnauthorized)(&e), nil
	}
	if claims.Role != "admin" {
		e := errEnv("forbidden", "admin role required to manage debrid accounts")
		return (*oas.DeleteDebridAccountForbidden)(&e), nil
	}
	n, err := h.queries.DeleteDebridAccount(ctx, fromOasUUID(params.AccountId))
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.DeleteDebridAccountInternalServerError)(&e), nil
	}
	if n == 0 {
		e := errEnv("not_found", "debrid account not found")
		return (*oas.DeleteDebridAccountNotFound)(&e), nil
	}
	if h.debridMgr != nil {
		h.debridMgr.InvalidateCache()
	}
	if h.resolver != nil {
		h.resolver.InvalidateCache()
	}
	return &oas.DeleteDebridAccountNoContent{}, nil
}

func (h *Handler) TestDebridAccount(ctx context.Context, params oas.TestDebridAccountParams) (oas.TestDebridAccountRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.TestDebridAccountUnauthorized)(&e), nil
	}
	if claims.Role != "admin" {
		e := errEnv("forbidden", "admin role required to manage debrid accounts")
		return (*oas.TestDebridAccountForbidden)(&e), nil
	}
	if h.debridMgr == nil {
		e := errEnv("internal_error", "debrid manager unavailable")
		return (*oas.TestDebridAccountInternalServerError)(&e), nil
	}

	acct, err := h.queries.GetDebridAccount(ctx, fromOasUUID(params.AccountId))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			e := errEnv("not_found", "debrid account not found")
			return (*oas.TestDebridAccountNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.TestDebridAccountInternalServerError)(&e), nil
	}

	info, testErr := h.debridMgr.TestAccount(ctx, acct)
	if testErr != nil {
		_, _ = h.queries.UpdateDebridAccountStatus(ctx, gendb.UpdateDebridAccountStatusParams{
			ID:            acct.ID,
			AccountStatus: pgtype.Text{String: "error", Valid: true},
		})
		return &oas.DebridTestResponse{
			Ok:      false,
			Status:  "error",
			Message: oas.NewOptString(testErr.Error()),
		}, nil
	}

	status := info.Status
	if status == "" {
		status = "active"
	}
	upd := gendb.UpdateDebridAccountStatusParams{
		ID:            acct.ID,
		AccountStatus: pgtype.Text{String: status, Valid: true},
	}
	if info.Username != "" {
		upd.AccountUsername = pgtype.Text{String: info.Username, Valid: true}
	}
	if info.ExpiresAt != nil {
		upd.ExpiresAt = pgtype.Timestamptz{Time: *info.ExpiresAt, Valid: true}
	}
	_, _ = h.queries.UpdateDebridAccountStatus(ctx, upd)

	res := &oas.DebridTestResponse{
		Ok:     true,
		Status: status,
	}
	if info.Username != "" {
		res.Username = oas.NewOptString(info.Username)
	}
	if info.ExpiresAt != nil {
		res.ExpiresAt = oas.NewOptDateTime(*info.ExpiresAt)
	}
	if info.Message != "" {
		res.Message = oas.NewOptString(info.Message)
	}
	return res, nil
}
