package api

import (
	"context"
	"strings"

	"github.com/divyam234/aether/gen/oas"
	"github.com/divyam234/aether/internal/auth"
	"github.com/divyam234/aether/internal/embeddings"
)

func toOASEmbeddingStatus(st embeddings.Status) oas.EmbeddingStatus {
	out := oas.EmbeddingStatus{
		Enabled:         st.Enabled,
		Configured:      st.Configured,
		EndpointUrl:     st.EndpointURL,
		Model:           st.Model,
		Dimensions:      st.Dimensions,
		FromEnv:         st.FromEnv,
		IndexedCount:    st.IndexedCount,
		TotalMediaCount: st.TotalMediaCount,
		Indexing:        st.Indexing,
	}
	if st.KeyPreview != "" {
		out.KeyPreview = oas.NewOptString(st.KeyPreview)
	}
	if st.LastError != "" {
		out.LastError = oas.NewOptString(st.LastError)
	}
	if st.LastRunAt != nil {
		out.LastRunAt = oas.NewOptDateTime(*st.LastRunAt)
	}
	return out
}

func (h *Handler) GetEmbeddingStatus(ctx context.Context) (oas.GetEmbeddingStatusRes, error) {
	if h.embeddings == nil {
		return &oas.EmbeddingStatus{
			EndpointUrl: embeddings.DefaultEndpointURL,
			Model:       embeddings.DefaultModel,
		}, nil
	}
	out := toOASEmbeddingStatus(h.embeddings.GetStatus(ctx))
	return &out, nil
}

func (h *Handler) UpdateEmbeddingConfig(ctx context.Context, req *oas.UpdateEmbeddingConfigRequest) (oas.UpdateEmbeddingConfigRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.UpdateEmbeddingConfigUnauthorized)(&e), nil
	}
	if claims.Role != "admin" {
		e := errEnv("forbidden", "admin role required to configure embeddings")
		return (*oas.UpdateEmbeddingConfigForbidden)(&e), nil
	}
	if h.embeddings == nil {
		e := errEnv("internal_error", "embeddings engine unavailable")
		return (*oas.UpdateEmbeddingConfigInternalServerError)(&e), nil
	}
	var enabledPtr *bool
	if req.Enabled.Set {
		v := req.Enabled.Value
		enabledPtr = &v
	}
	var urlPtr *string
	if req.EndpointUrl.Set {
		v := req.EndpointUrl.Value
		urlPtr = &v
	}
	var modelPtr *string
	if req.Model.Set {
		v := req.Model.Value
		modelPtr = &v
	}
	var keyPtr *string
	if req.ApiKey.Set {
		v := req.ApiKey.Value
		keyPtr = &v
	}
	st, err := h.embeddings.UpdateConfig(ctx, enabledPtr, urlPtr, modelPtr, keyPtr)
	if err != nil {
		e := errEnv("invalid_input", err.Error())
		return (*oas.UpdateEmbeddingConfigBadRequest)(&e), nil
	}
	out := toOASEmbeddingStatus(st)
	return &out, nil
}

func (h *Handler) TestEmbeddingProvider(ctx context.Context) (oas.TestEmbeddingProviderRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.TestEmbeddingProviderUnauthorized)(&e), nil
	}
	if claims.Role != "admin" {
		e := errEnv("forbidden", "admin role required to test embeddings")
		return (*oas.TestEmbeddingProviderForbidden)(&e), nil
	}
	if h.embeddings == nil {
		return &oas.EmbeddingTestResponse{
			Ok:      false,
			Status:  "error",
			Message: oas.NewOptString("embeddings engine unavailable"),
		}, nil
	}
	okTest, status, dims, latencyMs, msg := h.embeddings.Test(ctx)
	out := &oas.EmbeddingTestResponse{
		Ok:     okTest,
		Status: status,
	}
	if dims > 0 {
		out.Dimensions = oas.NewOptInt32(dims)
	}
	if latencyMs >= 0 {
		out.LatencyMs = oas.NewOptInt64(latencyMs)
	}
	if msg != "" {
		out.Message = oas.NewOptString(msg)
	}
	return out, nil
}

func (h *Handler) ReindexEmbeddings(ctx context.Context) (oas.ReindexEmbeddingsRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.ReindexEmbeddingsUnauthorized)(&e), nil
	}
	if claims.Role != "admin" {
		e := errEnv("forbidden", "admin role required to reindex embeddings")
		return (*oas.ReindexEmbeddingsForbidden)(&e), nil
	}
	if h.embeddings == nil {
		e := errEnv("invalid_input", "embeddings engine unavailable")
		return (*oas.ReindexEmbeddingsBadRequest)(&e), nil
	}
	st, err := h.embeddings.TriggerReindex(ctx)
	if err != nil {
		e := errEnv("invalid_input", err.Error())
		return (*oas.ReindexEmbeddingsBadRequest)(&e), nil
	}
	out := toOASEmbeddingStatus(st)
	return &out, nil
}

func (h *Handler) VibeSearch(ctx context.Context, params oas.VibeSearchParams) (oas.VibeSearchRes, error) {
	query := strings.TrimSpace(params.Q)
	if query == "" {
		e := errEnv("invalid_input", "q is required")
		return (*oas.VibeSearchBadRequest)(&e), nil
	}
	if h.embeddings == nil {
		return &oas.VibeSearchResponse{
			Query: query,
			Model: embeddings.DefaultModel,
			Items: []oas.VibeSearchHit{},
		}, nil
	}
	kind := ""
	if params.Kind.Set {
		kind = string(params.Kind.Value)
	}
	limit := 18
	if params.Limit.Set {
		limit = int(params.Limit.Value)
	}
	model, hits, err := h.embeddings.VibeSearch(ctx, query, kind, h.maxRatingRankForProfile(ctx), limit)
	if err != nil {
		return &oas.VibeSearchResponse{
			Query: query,
			Model: model,
			Items: []oas.VibeSearchHit{},
		}, nil
	}
	out := make([]oas.VibeSearchHit, 0, len(hits))
	for _, hit := range hits {
		out = append(out, oas.VibeSearchHit{
			Item:         toOASMediaItem(hit.Item),
			Score:        hit.Score,
			MatchPercent: hit.MatchPercent,
		})
	}
	return &oas.VibeSearchResponse{
		Query: query,
		Model: model,
		Items: out,
	}, nil
}
