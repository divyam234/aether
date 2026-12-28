package api

import (
	"context"

	"github.com/divyam234/aether/gen/oas"
	"github.com/divyam234/aether/internal/auth"
	"github.com/divyam234/aether/internal/discovery"
)

func toOASDiscoveryProvider(c discovery.ProviderConfig) oas.DiscoveryProviderConfig {
	out := oas.DiscoveryProviderConfig{
		Provider:    oas.DiscoveryProviderKind(c.Provider),
		Configured:  c.Configured,
		Enabled:     c.Enabled,
		RequiresKey: c.RequiresKey,
		FromEnv:     c.FromEnv,
	}
	if c.KeyPreview != "" {
		out.KeyPreview = oas.NewOptString(c.KeyPreview)
	}
	if c.UpdatedAt != nil {
		out.UpdatedAt = oas.NewOptDateTime(*c.UpdatedAt)
	}
	return out
}

func toOASExternalIDs(ext map[string]string) oas.ExternalIds {
	out := oas.ExternalIds{}
	if ext == nil {
		return out
	}
	if v := ext["imdb"]; v != "" {
		out.Imdb = oas.NewOptString(v)
	}
	if v := ext["tmdb"]; v != "" {
		out.Tmdb = oas.NewOptString(v)
	}
	if v := ext["tvdb"]; v != "" {
		out.Tvdb = oas.NewOptString(v)
	}
	if v := ext["anilist"]; v != "" {
		out.Anilist = oas.NewOptString(v)
	}
	return out
}

func (h *Handler) ExploreDiscovery(ctx context.Context, params oas.ExploreDiscoveryParams) (oas.ExploreDiscoveryRes, error) {
	pid, err := h.requireProfileID(ctx)
	if err != nil {
		e := errEnv("unauthorized", err.Error())
		return (*oas.ExploreDiscoveryUnauthorized)(&e), nil
	}
	if h.discovery == nil {
		return &oas.DiscoveryExploreResponse{
			Shelves:   []oas.DiscoveryShelf{},
			Providers: []oas.DiscoveryProviderConfig{},
		}, nil
	}

	opts := discovery.ExploreOptions{}
	if params.Kind.Set {
		opts.Kind = string(params.Kind.Value)
	}
	if params.Provider.Set {
		opts.Provider = string(params.Provider.Value)
	}
	if params.Genre.Set {
		opts.Genre = params.Genre.Value
	}
	if params.YearMin.Set {
		opts.YearMin = params.YearMin.Value
	}
	if params.YearMax.Set {
		opts.YearMax = params.YearMax.Value
	}
	if params.MinRating.Set {
		opts.MinRating = params.MinRating.Value
	}
	if params.Season.Set {
		opts.Season = params.Season.Value
	}
	if params.SeasonYear.Set {
		opts.SeasonYear = params.SeasonYear.Value
	}
	if params.Sort.Set {
		opts.Sort = params.Sort.Value
	}

	shelves, providers, err := h.discovery.Explore(ctx, pid, h.maxRatingRankForProfile(ctx), opts)
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.ExploreDiscoveryInternalServerError)(&e), nil
	}

	oasShelves := make([]oas.DiscoveryShelf, 0, len(shelves))
	for _, sh := range shelves {
		items := make([]oas.DiscoveryItem, 0, len(sh.Items))
		for _, it := range sh.Items {
			genres := it.Genres
			if genres == nil {
				genres = []string{}
			}
			oi := oas.DiscoveryItem{
				ID:             it.ID,
				Kind:           oas.MediaKind(it.Kind),
				Title:          it.Title,
				Genres:         genres,
				ExternalIds:    toOASExternalIDs(it.ExternalIDs),
				SourceProvider: it.SourceProvider,
				SourceName:     it.SourceName,
				HasLocalFile:   it.HasLocalFile,
			}
			if it.Overview != "" {
				oi.Overview = oas.NewOptString(it.Overview)
			}
			if it.ReleaseYear > 0 {
				oi.ReleaseYear = oas.NewOptInt32(it.ReleaseYear)
			}
			if it.Rating > 0 {
				oi.Rating = oas.NewOptFloat64(it.Rating)
			}
			if it.PosterURL != "" {
				oi.PosterUrl = oas.NewOptString(it.PosterURL)
			}
			if it.BackdropURL != "" {
				oi.BackdropUrl = oas.NewOptString(it.BackdropURL)
			}
			if it.LocalMediaID != nil {
				oi.LocalMediaId = oas.NewOptUUID(toOasUUID(*it.LocalMediaID))
			}
			if it.Reason != "" {
				oi.Reason = oas.NewOptString(it.Reason)
			}
			items = append(items, oi)
		}
		os := oas.DiscoveryShelf{
			ID:       sh.ID,
			Title:    sh.Title,
			Provider: sh.Provider,
			Kind:     sh.Kind,
			Items:    items,
		}
		if sh.Subtitle != "" {
			os.Subtitle = oas.NewOptString(sh.Subtitle)
		}
		oasShelves = append(oasShelves, os)
	}

	oasProviders := make([]oas.DiscoveryProviderConfig, 0, len(providers))
	for _, p := range providers {
		oasProviders = append(oasProviders, toOASDiscoveryProvider(p))
	}

	return &oas.DiscoveryExploreResponse{
		Shelves:   oasShelves,
		Providers: oasProviders,
	}, nil
}

func (h *Handler) GetReleaseCalendar(ctx context.Context, params oas.GetReleaseCalendarParams) (oas.GetReleaseCalendarRes, error) {
	pid, err := h.requireProfileID(ctx)
	if err != nil {
		e := errEnv("unauthorized", err.Error())
		return (*oas.GetReleaseCalendarUnauthorized)(&e), nil
	}
	days := int32(14)
	if params.Days.Set {
		days = params.Days.Value
	}
	if h.discovery == nil {
		return &oas.ReleaseCalendarResponse{Days: days, Items: []oas.CalendarEntry{}}, nil
	}
	kind := ""
	if params.Kind.Set {
		kind = string(params.Kind.Value)
	}
	trackedOnly := params.TrackedOnly.Set && params.TrackedOnly.Value

	entries, err := h.discovery.ReleaseCalendar(ctx, pid, h.maxRatingRankForProfile(ctx), int(days), kind, trackedOnly)
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.GetReleaseCalendarInternalServerError)(&e), nil
	}

	items := make([]oas.CalendarEntry, 0, len(entries))
	for _, ce := range entries {
		oe := oas.CalendarEntry{
			ID:             ce.ID,
			Kind:           oas.MediaKind(ce.Kind),
			Title:          ce.Title,
			AirDate:        ce.AirDate,
			ExternalIds:    toOASExternalIDs(ce.ExternalIDs),
			SourceProvider: ce.SourceProvider,
			SourceName:     ce.SourceName,
			InLibrary:      ce.InLibrary,
			HasLocalFile:   ce.HasLocalFile,
		}
		if ce.EpisodeLabel != "" {
			oe.EpisodeLabel = oas.NewOptString(ce.EpisodeLabel)
		}
		if ce.AirTimestamp != nil {
			oe.AirTimestamp = oas.NewOptDateTime(*ce.AirTimestamp)
		}
		if ce.Overview != "" {
			oe.Overview = oas.NewOptString(ce.Overview)
		}
		if ce.Rating > 0 {
			oe.Rating = oas.NewOptFloat64(ce.Rating)
		}
		if ce.PosterURL != "" {
			oe.PosterUrl = oas.NewOptString(ce.PosterURL)
		}
		if ce.BackdropURL != "" {
			oe.BackdropUrl = oas.NewOptString(ce.BackdropURL)
		}
		if ce.LocalMediaID != nil {
			oe.LocalMediaId = oas.NewOptUUID(toOasUUID(*ce.LocalMediaID))
		}
		items = append(items, oe)
	}
	return &oas.ReleaseCalendarResponse{Days: days, Items: items}, nil
}

func (h *Handler) ListDiscoveryProviders(ctx context.Context) (oas.ListDiscoveryProvidersRes, error) {
	if h.discovery == nil {
		return &oas.DiscoveryProviderListResponse{Items: []oas.DiscoveryProviderConfig{}}, nil
	}
	configs := h.discovery.ListProviders(ctx)
	items := make([]oas.DiscoveryProviderConfig, 0, len(configs))
	for _, c := range configs {
		items = append(items, toOASDiscoveryProvider(c))
	}
	return &oas.DiscoveryProviderListResponse{Items: items}, nil
}

func (h *Handler) UpsertDiscoveryProvider(ctx context.Context, req *oas.UpsertDiscoveryProviderRequest, params oas.UpsertDiscoveryProviderParams) (oas.UpsertDiscoveryProviderRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.UpsertDiscoveryProviderUnauthorized)(&e), nil
	}
	if claims.Role != "admin" {
		e := errEnv("forbidden", "admin role required to manage discovery providers")
		return (*oas.UpsertDiscoveryProviderForbidden)(&e), nil
	}
	if h.discovery == nil {
		e := errEnv("internal_error", "discovery engine unavailable")
		return (*oas.UpsertDiscoveryProviderInternalServerError)(&e), nil
	}
	provider := string(params.Provider)
	if !discovery.IsValidProvider(provider) {
		e := errEnv("invalid_input", "unsupported discovery provider")
		return (*oas.UpsertDiscoveryProviderBadRequest)(&e), nil
	}
	var apiKeyPtr *string
	if req.ApiKey.Set {
		v := req.ApiKey.Value
		apiKeyPtr = &v
	}
	var enabledPtr *bool
	if req.Enabled.Set {
		v := req.Enabled.Value
		enabledPtr = &v
	}
	cfg, err := h.discovery.UpsertProvider(ctx, provider, apiKeyPtr, enabledPtr)
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.UpsertDiscoveryProviderInternalServerError)(&e), nil
	}
	out := toOASDiscoveryProvider(cfg)
	return &out, nil
}

func (h *Handler) TestDiscoveryProvider(ctx context.Context, params oas.TestDiscoveryProviderParams) (oas.TestDiscoveryProviderRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		e := errEnv("unauthorized", "missing claims")
		return (*oas.TestDiscoveryProviderUnauthorized)(&e), nil
	}
	if claims.Role != "admin" {
		e := errEnv("forbidden", "admin role required to test discovery providers")
		return (*oas.TestDiscoveryProviderForbidden)(&e), nil
	}
	if h.discovery == nil {
		e := errEnv("internal_error", "discovery engine unavailable")
		return (*oas.TestDiscoveryProviderInternalServerError)(&e), nil
	}
	res, err := h.discovery.TestProvider(ctx, string(params.Provider))
	if err != nil {
		e := errEnv("internal_error", err.Error())
		return (*oas.TestDiscoveryProviderInternalServerError)(&e), nil
	}
	out := &oas.DiscoveryProviderTestResponse{
		Ok:     res.Ok,
		Status: res.Status,
	}
	if res.Message != "" {
		out.Message = oas.NewOptString(res.Message)
	}
	return out, nil
}
