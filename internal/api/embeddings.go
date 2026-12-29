package api

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	gendb "github.com/divyam234/aether/gen/db"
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

func (h *Handler) GetMediaFeedback(ctx context.Context, params oas.GetMediaFeedbackParams) (oas.GetMediaFeedbackRes, error) {
	pid, err := h.requireProfileID(ctx)
	if err != nil {
		e := errEnv("unauthorized", err.Error())
		return (*oas.GetMediaFeedbackUnauthorized)(&e), nil
	}
	if _, _, ok := parseCatalogRef(params.MediaId); ok {
		res := &oas.MediaFeedbackResponse{
			MediaItemId: toOasUUID(uuid.NewSHA1(uuid.NameSpaceURL, []byte(params.MediaId))),
		}
		var fb string
		if err := h.pool.QueryRow(ctx, gendb.RenderSchema(`
SELECT feedback FROM /* TEMPLATE: schema */catalog_profile_feedback
WHERE profile_id = $1 AND catalog_id = $2
`), pid, params.MediaId).Scan(&fb); err == nil && fb != "" {
			res.Feedback = oas.NewOptMediaFeedbackKind(oas.MediaFeedbackKind(fb))
		}
		return res, nil
	}
	mediaID, err := uuid.Parse(params.MediaId)
	if err != nil {
		e := errEnv("not_found", "media item not found")
		return (*oas.GetMediaFeedbackNotFound)(&e), nil
	}
	if _, err := h.queries.GetMediaItem(ctx, mediaID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			e := errEnv("not_found", "media item not found")
			return (*oas.GetMediaFeedbackNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.GetMediaFeedbackInternalServerError)(&e), nil
	}
	res := &oas.MediaFeedbackResponse{
		MediaItemId: toOasUUID(mediaID),
	}
	fb, err := h.queries.GetProfileMediaFeedback(ctx, gendb.GetProfileMediaFeedbackParams{
		ProfileID:   pid,
		MediaItemID: mediaID,
	})
	if err == nil && fb != "" {
		res.Feedback = oas.NewOptMediaFeedbackKind(oas.MediaFeedbackKind(fb))
	} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		e := errEnv("internal_error", err.Error())
		return (*oas.GetMediaFeedbackInternalServerError)(&e), nil
	}
	return res, nil
}

func (h *Handler) SetMediaFeedback(ctx context.Context, req *oas.SetMediaFeedbackRequest, params oas.SetMediaFeedbackParams) (oas.SetMediaFeedbackRes, error) {
	pid, err := h.requireProfileID(ctx)
	if err != nil {
		e := errEnv("unauthorized", err.Error())
		return (*oas.SetMediaFeedbackUnauthorized)(&e), nil
	}
	if req == nil {
		e := errEnv("invalid_input", "request body is required")
		return (*oas.SetMediaFeedbackBadRequest)(&e), nil
	}
	if err := req.Feedback.Validate(); err != nil {
		e := errEnv("invalid_input", "feedback must be liked, disliked, or dismissed")
		return (*oas.SetMediaFeedbackBadRequest)(&e), nil
	}
	if _, _, ok := parseCatalogRef(params.MediaId); ok {
		if _, err := h.pool.Exec(ctx, gendb.RenderSchema(`
INSERT INTO /* TEMPLATE: schema */catalog_profile_feedback (profile_id, catalog_id, feedback, updated_at)
VALUES ($1, $2, $3, NOW())
ON CONFLICT (profile_id, catalog_id) DO UPDATE SET feedback = EXCLUDED.feedback, updated_at = NOW()
`), pid, params.MediaId, string(req.Feedback)); err != nil {
			e := errEnv("internal_error", err.Error())
			return (*oas.SetMediaFeedbackInternalServerError)(&e), nil
		}
		if h.discovery != nil {
			h.discovery.InvalidateForYouCache(pid)
		}
		return &oas.MediaFeedbackResponse{
			MediaItemId: toOasUUID(uuid.NewSHA1(uuid.NameSpaceURL, []byte(params.MediaId))),
			Feedback:    oas.NewOptMediaFeedbackKind(req.Feedback),
		}, nil
	}
	mediaID, err := uuid.Parse(params.MediaId)
	if err != nil {
		e := errEnv("not_found", "media item not found")
		return (*oas.SetMediaFeedbackNotFound)(&e), nil
	}
	if _, err := h.queries.GetMediaItem(ctx, mediaID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			e := errEnv("not_found", "media item not found")
			return (*oas.SetMediaFeedbackNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.SetMediaFeedbackInternalServerError)(&e), nil
	}
	if err := h.queries.UpsertProfileMediaFeedback(ctx, gendb.UpsertProfileMediaFeedbackParams{
		ProfileID:   pid,
		MediaItemID: mediaID,
		Feedback:    string(req.Feedback),
	}); err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.SetMediaFeedbackInternalServerError)(&e), nil
	}
	if h.discovery != nil {
		h.discovery.InvalidateForYouCache(pid)
	}
	return &oas.MediaFeedbackResponse{
		MediaItemId: toOasUUID(mediaID),
		Feedback:    oas.NewOptMediaFeedbackKind(req.Feedback),
	}, nil
}

func (h *Handler) DeleteMediaFeedback(ctx context.Context, params oas.DeleteMediaFeedbackParams) (oas.DeleteMediaFeedbackRes, error) {
	pid, err := h.requireProfileID(ctx)
	if err != nil {
		e := errEnv("unauthorized", err.Error())
		return (*oas.DeleteMediaFeedbackUnauthorized)(&e), nil
	}
	if _, _, ok := parseCatalogRef(params.MediaId); ok {
		_, _ = h.pool.Exec(ctx, gendb.RenderSchema(`
DELETE FROM /* TEMPLATE: schema */catalog_profile_feedback
WHERE profile_id = $1 AND catalog_id = $2
`), pid, params.MediaId)
		if h.discovery != nil {
			h.discovery.InvalidateForYouCache(pid)
		}
		return &oas.DeleteMediaFeedbackNoContent{}, nil
	}
	mediaID, err := uuid.Parse(params.MediaId)
	if err != nil {
		e := errEnv("not_found", "media item not found")
		return (*oas.DeleteMediaFeedbackNotFound)(&e), nil
	}
	if _, err := h.queries.GetMediaItem(ctx, mediaID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			e := errEnv("not_found", "media item not found")
			return (*oas.DeleteMediaFeedbackNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.DeleteMediaFeedbackInternalServerError)(&e), nil
	}
	if err := h.queries.DeleteProfileMediaFeedback(ctx, gendb.DeleteProfileMediaFeedbackParams{
		ProfileID:   pid,
		MediaItemID: mediaID,
	}); err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.DeleteMediaFeedbackInternalServerError)(&e), nil
	}
	if h.discovery != nil {
		h.discovery.InvalidateForYouCache(pid)
	}
	return &oas.DeleteMediaFeedbackNoContent{}, nil
}
