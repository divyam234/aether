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
)

func (h *Handler) ListCollections(ctx context.Context) (oas.ListCollectionsRes, error) {
	pid, err := h.requireProfileID(ctx)
	if err != nil {
		e := errEnv("unauthorized", err.Error())
		return (*oas.ListCollectionsUnauthorized)(&e), nil
	}
	rows, err := h.queries.ListCollectionsByProfile(ctx, pid)
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.ListCollectionsInternalServerError)(&e), nil
	}
	items := make([]oas.Collection, 0, len(rows))
	for _, r := range rows {
		c := oas.Collection{
			ID:        toOasUUID(r.ID),
			ProfileId: toOasUUID(r.ProfileID),
			Name:      r.Name,
			Kind:      oas.CollectionKind(r.Kind),
			ItemCount: r.ItemCount,
			CreatedAt: r.CreatedAt.Time,
		}
		if r.Description.Valid {
			c.Description = oas.NewOptString(r.Description.String)
		}
		items = append(items, c)
	}
	return &oas.CollectionListResponse{Items: items}, nil
}

func (h *Handler) CreateCollection(ctx context.Context, req *oas.CreateCollectionRequest) (oas.CreateCollectionRes, error) {
	pid, err := h.requireProfileID(ctx)
	if err != nil {
		e := errEnv("unauthorized", err.Error())
		return (*oas.CreateCollectionUnauthorized)(&e), nil
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		e := errEnv("invalid_input", "collection name is required")
		return (*oas.CreateCollectionBadRequest)(&e), nil
	}
	id, err := uuid.NewV7()
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.CreateCollectionInternalServerError)(&e), nil
	}
	var desc pgtype.Text
	if req.Description.Set && req.Description.Value != "" {
		desc = pgtype.Text{String: req.Description.Value, Valid: true}
	}
	rulesBytes := []byte(`{}`)
	if req.Rules.Set {
		if b, mErr := req.Rules.Value.MarshalJSON(); mErr == nil {
			rulesBytes = b
		}
	}
	c, err := h.queries.CreateCollection(ctx, gendb.CreateCollectionParams{
		ID:          id,
		ProfileID:   pid,
		Name:        name,
		Kind:        string(req.Kind),
		Description: desc,
		RulesJson:   rulesBytes,
	})
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.CreateCollectionInternalServerError)(&e), nil
	}
	out := oas.Collection{
		ID:        toOasUUID(c.ID),
		ProfileId: toOasUUID(c.ProfileID),
		Name:      c.Name,
		Kind:      oas.CollectionKind(c.Kind),
		ItemCount: 0,
		CreatedAt: c.CreatedAt.Time,
	}
	if c.Description.Valid {
		out.Description = oas.NewOptString(c.Description.String)
	}
	if req.Rules.Set {
		out.Rules = req.Rules
	}
	return &out, nil
}

func (h *Handler) GetCollection(ctx context.Context, params oas.GetCollectionParams) (oas.GetCollectionRes, error) {
	row, err := h.queries.GetCollection(ctx, fromOasUUID(params.CollectionId))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			e := errEnv("not_found", "collection not found")
			return (*oas.GetCollectionNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.GetCollectionInternalServerError)(&e), nil
	}
	col := oas.Collection{
		ID:        toOasUUID(row.ID),
		ProfileId: toOasUUID(row.ProfileID),
		Name:      row.Name,
		Kind:      oas.CollectionKind(row.Kind),
		ItemCount: row.ItemCount,
		CreatedAt: row.CreatedAt.Time,
	}
	if row.Description.Valid {
		col.Description = oas.NewOptString(row.Description.String)
	}

	var mediaRows []gendb.MediaItem
	if row.Kind == "smart" {
		var rules oas.SmartCollectionRules
		_ = rules.UnmarshalJSON(row.RulesJson)
		col.Rules = oas.NewOptSmartCollectionRules(rules)

		limit := int32(50)
		if rules.Limit.Set && rules.Limit.Value > 0 {
			limit = rules.Limit.Value
		}
		var kindArg pgtype.Text
		if rules.MediaKind.Set {
			kindArg = pgtype.Text{String: string(rules.MediaKind.Value), Valid: true}
		}
		var minRating pgtype.Float8
		if rules.MinRating.Set {
			minRating = pgtype.Float8{Float64: rules.MinRating.Value, Valid: true}
		}
		var minYear, maxYear pgtype.Int4
		if rules.MinYear.Set {
			minYear = pgtype.Int4{Int32: rules.MinYear.Value, Valid: true}
		}
		if rules.MaxYear.Set {
			maxYear = pgtype.Int4{Int32: rules.MaxYear.Value, Valid: true}
		}
		sortBy := "recent"
		if rules.SortBy.Set && rules.SortBy.Value != "" {
			sortBy = rules.SortBy.Value
		}
		pid, _ := h.requireProfileID(ctx)
		var genresArg []string
		if len(rules.Genres) > 0 {
			genresArg = rules.Genres
		}
		mediaRows, err = h.queries.EvaluateSmartCollection(ctx, gendb.EvaluateSmartCollectionParams{
			Limit:         limit,
			MaxRatingRank: h.maxRatingRankForProfile(ctx),
			Kind:          kindArg,
			Genres:        genresArg,
			MinRating:     minRating,
			MinYear:       minYear,
			MaxYear:       maxYear,
			HdrOnly:       rules.HdrOnly.Value,
			UnwatchedOnly: rules.UnwatchedOnly.Value,
			ProfileID:     pid,
			SortBy:        sortBy,
		})
		if err != nil {
			e := errEnv("internal_error", err.Error())
			return (*oas.GetCollectionInternalServerError)(&e), nil
		}
		col.ItemCount = int64(len(mediaRows))
	} else {
		mediaRows, err = h.queries.ListCollectionMediaItems(ctx, row.ID)
		if err != nil {
			e := errEnv("internal_error", err.Error())
			return (*oas.GetCollectionInternalServerError)(&e), nil
		}
	}

	items := make([]oas.MediaItem, 0, len(mediaRows))
	if row.Kind != "smart" {
		if catItems, cErr := h.listCatalogCollectionItems(ctx, row.ID); cErr == nil && len(catItems) > 0 {
			items = append(items, catItems...)
		}
	}
	for _, m := range mediaRows {
		items = append(items, toOASMediaItem(m))
	}
	col.ItemCount = int64(len(items))
	return &oas.CollectionDetailResponse{
		Collection: col,
		Items:      items,
	}, nil
}

func (h *Handler) AddCollectionItem(ctx context.Context, req *oas.AddCollectionItemRequest, params oas.AddCollectionItemParams) (oas.AddCollectionItemRes, error) {
	colID := fromOasUUID(params.CollectionId)
	if _, err := h.queries.GetCollection(ctx, colID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			e := errEnv("not_found", "collection not found")
			return (*oas.AddCollectionItemNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.AddCollectionItemInternalServerError)(&e), nil
	}
	if _, _, ok := parseCatalogRef(req.MediaItemId); ok {
		if err := h.addCatalogCollectionItem(ctx, colID, req.MediaItemId); err != nil {
			e := errEnv("internal_error", err.Error())
			return (*oas.AddCollectionItemInternalServerError)(&e), nil
		}
		return &oas.AddCollectionItemNoContent{}, nil
	}
	mediaUUID, err := uuid.Parse(req.MediaItemId)
	if err != nil {
		e := errEnv("not_found", "media item not found")
		return (*oas.AddCollectionItemNotFound)(&e), nil
	}
	if err := h.queries.AddCollectionItem(ctx, gendb.AddCollectionItemParams{
		CollectionID: colID,
		MediaItemID:  mediaUUID,
		Position:     0,
	}); err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.AddCollectionItemInternalServerError)(&e), nil
	}
	return &oas.AddCollectionItemNoContent{}, nil
}

func (h *Handler) RemoveCollectionItem(ctx context.Context, params oas.RemoveCollectionItemParams) (oas.RemoveCollectionItemRes, error) {
	colID := fromOasUUID(params.CollectionId)
	if _, _, ok := parseCatalogRef(params.MediaItemId); ok {
		if err := h.removeCatalogCollectionItem(ctx, colID, params.MediaItemId); err != nil {
			e := errEnv("internal_error", err.Error())
			return (*oas.RemoveCollectionItemInternalServerError)(&e), nil
		}
		return &oas.RemoveCollectionItemNoContent{}, nil
	}
	mediaUUID, err := uuid.Parse(params.MediaItemId)
	if err != nil {
		e := errEnv("not_found", "item not in collection")
		return (*oas.RemoveCollectionItemNotFound)(&e), nil
	}
	n, err := h.queries.RemoveCollectionItem(ctx, gendb.RemoveCollectionItemParams{
		CollectionID: colID,
		MediaItemID:  mediaUUID,
	})
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.RemoveCollectionItemInternalServerError)(&e), nil
	}
	if n == 0 {
		e := errEnv("not_found", "item not in collection")
		return (*oas.RemoveCollectionItemNotFound)(&e), nil
	}
	return &oas.RemoveCollectionItemNoContent{}, nil
}

func (h *Handler) UpdateCollection(ctx context.Context, req *oas.UpdateCollectionRequest, params oas.UpdateCollectionParams) (oas.UpdateCollectionRes, error) {
	pid, err := h.requireProfileID(ctx)
	if err != nil {
		e := errEnv("unauthorized", err.Error())
		return (*oas.UpdateCollectionUnauthorized)(&e), nil
	}
	arg := gendb.UpdateCollectionParams{
		ID:        fromOasUUID(params.CollectionId),
		ProfileID: pid,
	}
	if req.Name.Set {
		name := strings.TrimSpace(req.Name.Value)
		if name == "" {
			e := errEnv("invalid_input", "collection name cannot be empty")
			return (*oas.UpdateCollectionBadRequest)(&e), nil
		}
		arg.Name = pgtype.Text{String: name, Valid: true}
	}
	if req.Description.Set {
		arg.Description = pgtype.Text{String: req.Description.Value, Valid: true}
	}
	if req.Rules.Set {
		b, mErr := req.Rules.Value.MarshalJSON()
		if mErr != nil {
			e := errEnv("invalid_input", mErr.Error())
			return (*oas.UpdateCollectionBadRequest)(&e), nil
		}
		arg.RulesJson = b
	}
	c, err := h.queries.UpdateCollection(ctx, arg)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			e := errEnv("not_found", "collection not found")
			return (*oas.UpdateCollectionNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.UpdateCollectionInternalServerError)(&e), nil
	}
	out := oas.Collection{
		ID:        toOasUUID(c.ID),
		ProfileId: toOasUUID(c.ProfileID),
		Name:      c.Name,
		Kind:      oas.CollectionKind(c.Kind),
		CreatedAt: c.CreatedAt.Time,
	}
	if c.Description.Valid {
		out.Description = oas.NewOptString(c.Description.String)
	}
	if c.Kind == "smart" && len(c.RulesJson) > 0 {
		var rules oas.SmartCollectionRules
		if rules.UnmarshalJSON(c.RulesJson) == nil {
			out.Rules = oas.NewOptSmartCollectionRules(rules)
		}
	}
	return &out, nil
}

func (h *Handler) DeleteCollection(ctx context.Context, params oas.DeleteCollectionParams) (oas.DeleteCollectionRes, error) {
	pid, err := h.requireProfileID(ctx)
	if err != nil {
		e := errEnv("unauthorized", err.Error())
		return (*oas.DeleteCollectionUnauthorized)(&e), nil
	}
	colID := fromOasUUID(params.CollectionId)
	existing, err := h.queries.GetCollection(ctx, colID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			e := errEnv("not_found", "collection not found")
			return (*oas.DeleteCollectionNotFound)(&e), nil
		}
		e := errEnv("internal_error", err.Error())
		return (*oas.DeleteCollectionInternalServerError)(&e), nil
	}
	if existing.ProfileID != pid {
		e := errEnv("not_found", "collection not found")
		return (*oas.DeleteCollectionNotFound)(&e), nil
	}
	if existing.Kind == "watchlist" {
		e := errEnv("invalid_input", "default watchlist cannot be deleted")
		return (*oas.DeleteCollectionBadRequest)(&e), nil
	}
	n, err := h.queries.DeleteCollection(ctx, gendb.DeleteCollectionParams{
		ID:        colID,
		ProfileID: pid,
	})
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.DeleteCollectionInternalServerError)(&e), nil
	}
	if n == 0 {
		e := errEnv("not_found", "collection not found")
		return (*oas.DeleteCollectionNotFound)(&e), nil
	}
	return &oas.DeleteCollectionNoContent{}, nil
}
