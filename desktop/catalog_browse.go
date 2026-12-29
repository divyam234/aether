package main

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/divyam234/aether/gen/oas"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/google/uuid"
)

func (a *app) catalogHome() {
	pageFullBleed(func() {
		explore := ui.NewAsync(nil, func(ctx context.Context, _ struct{}) (*oas.DiscoveryExploreResponse, error) {
			return cached(ctx, a, "/discover/explore", func(ctx context.Context) (*oas.DiscoveryExploreResponse, error) {
				return expect[*oas.DiscoveryExploreResponse](a.client.ExploreDiscovery(ctx, oas.ExploreDiscoveryParams{}))
			})
		})
		home := ui.NewAsync(nil, func(ctx context.Context, _ struct{}) (*oas.HomeHubResponse, error) {
			return cached(ctx, a, "/home", func(ctx context.Context) (*oas.HomeHubResponse, error) {
				return expect[*oas.HomeHubResponse](a.client.GetHomeHub(ctx))
			})
		})

		// Full-bleed hero carousel (matches HomePage.tsx)
		ui.Loading(func() {
			ui.Box().Style(style.Width(style.Fill), style.Height(500), style.Background(surface))
		}, func() {
			ui.Dynamic(func() {
				if explore.Err() == nil {
					if slides := catalogFeatured(explore.Get().Shelves); len(slides) != 0 {
						a.catalogHomeHero(slides)
						return
					}
				}
				if home.Err() == nil && home.Get().Hero.Set {
					a.catalogHomeHero([]catalogMedia{catalogFromMedia(home.Get().Hero.Value)})
				}
			})
		})

		// Main shelves below hero (px-10 space-y-10 mt-6)
		ui.Column().Style(style.Width(style.Fill), style.Padding(28, 40, 56, 40), style.Gap(36)).Children(func() {
			catalogRenderAsync(home, a.catalogHomeLibrary)
			catalogRenderAsync(explore, func(data *oas.DiscoveryExploreResponse) {
				for _, shelf := range data.Shelves {
					switch shelf.ID {
					case "for-you", "catalog-movies", "catalog-series":
						a.catalogDiscoveryRail(shelf, discoverFilters{})
					}
				}
			})
		})
	})
}

func catalogFeatured(shelves []oas.DiscoveryShelf) []catalogMedia {
	var slides []catalogMedia
	for _, shelf := range shelves {
		if len(slides) > 0 && shelf.ID != "catalog-movies" {
			continue
		}
		var candidates []catalogMedia
		for _, item := range shelf.Items {
			m := catalogFromDiscovery(item)
			if m.detailPath() != "" && firstCatalogText(m.BackdropURL, m.PosterURL) != "" {
				candidates = append(candidates, m)
				if len(candidates) == 6 {
					break
				}
			}
		}
		if len(candidates) != 0 {
			slides = candidates
		}
		if len(slides) != 0 && shelf.ID == "catalog-movies" {
			break
		}
	}
	return slides
}

func (a *app) catalogHomeHero(slides []catalogMedia) {
	if len(slides) == 0 {
		return
	}
	selected := ui.NewSignal(0)
	hovered := ui.NewSignal(false)
	step := func(delta int) { selected.Set((selected.Get() + delta + len(slides)) % len(slides)) }
	c := ui.Current()
	if len(slides) > 1 {
		var cancel func()
		ui.OnCleanup(func() {
			if cancel != nil {
				cancel()
			}
		})
		ui.Effect(func() {
			if cancel != nil {
				cancel()
				cancel = nil
			}
			selected.Get()
			if !hovered.Get() && !c.Preferences().ReduceMotion {
				cancel = c.After(8*time.Second, func() { step(1) })
			}
		})
	}
	ui.Box().Style(style.Width(style.Fill)).OnHover(hovered.Set).Children(func() {
		ui.DynamicOn(selected.Get, func(i int) {
			m := slides[i]
			kicker := "Trending · Movie"
			if m.Kind == "series" {
				kicker = "Trending · Series"
			}
			var bottomRight func()
			if len(slides) > 1 {
				bottomRight = func() {
					ui.Row().Style(style.Align(style.Center), style.Gap(6)).Children(func() {
						for idx := range slides {
							n := idx
							active := n == i
							w := float32(6)
							bg := ink.Alpha(0.32)
							if active {
								w = 24
								bg = style.Palette.Accent
							}
							ui.ButtonBase().Label(fmt.Sprintf("Slide %d", n+1)).Style(
								style.Width(w), style.Height(6), style.Radius(999),
								style.Background(bg), style.Cursor(style.CursorPointer),
								style.Hover(style.Opacity(0.85)),
							).OnClick(func() { selected.Set(n) })
						}
					})
					ui.Row().Style(style.Align(style.Center), style.Gap(6)).Children(func() {
						aetherCircleIconButton(iconChevronLeft, "Previous featured title", nil, func() { step(-1) })
						aetherCircleIconButton(iconChevronRight, "Next featured title", nil, func() { step(1) })
					})
				}
			}
			a.catalogFullBleedHero(m, kicker, 500, false, nil, func() {
				a.catalogHeroPlayButton(m)
				aetherButton(btnGlass, "Details & Streams", nil, func() { a.router.Push(m.detailPath()) })
			}, bottomRight)
		})
	})
}

func (a *app) catalogHomeLibrary(home *oas.HomeHubResponse) {
	a.catalogWatchingRail("Continue Watching", "/continue", catalogMap(home.ContinueWatching, catalogFromContinue), true, nil)
	a.catalogWatchingRail("Next Up", "/continue", catalogMap(home.NextUp, catalogFromNext), false, nil)
	a.catalogPosterRail("Recently Added Movies", "", "/movies", catalogMap(home.RecentlyAddedMovies, catalogFromMedia))
	a.catalogPosterRail("Recently Added Series", "", "/tv", catalogMap(home.RecentlyAddedSeries, catalogFromMedia))
	a.catalogPosterRail("Top Rated", "", "", catalogMap(home.TopRated, catalogFromMedia))
	if !home.Hero.Set && len(home.ContinueWatching)+len(home.NextUp)+len(home.RecentlyAddedMovies)+len(home.RecentlyAddedSeries)+len(home.TopRated) == 0 {
		aetherCard(func() {
			ui.Text("Your library is empty").Style(style.FontSize(16), style.FontWeight(style.Bold), style.TextColor(ink))
			ui.Text("Add a local media folder, connect streaming sources, or explore the catalog.").Style(style.FontSize(13), style.TextColor(muted))
			ui.Row().Style(style.Wrap(true), style.Gap(8), style.Padding(6, 0, 0, 0)).Children(func() {
				aetherButton(btnAccent, "Explore Discover", iconSparkles, func() { a.router.Push("/discover") })
				aetherButton(btnSurface, "Configure Sources", iconServer, func() { a.router.Push("/sources") })
				aetherButton(btnSurface, "Manage Libraries", iconLibrary, func() { a.router.Push("/library-mgmt") })
			})
		})
	}
}

func (a *app) catalogSearch(initial, initialMode string) {
	page("Search", "Find titles across your library and catalogs, or search by vibe", func() {
		if initialMode != "vibe" {
			initialMode = "keyword"
		}
		mode, query := ui.NewSignal(initialMode), ui.NewSignal(initial)
		kind, rating := ui.NewSignal(""), ui.NewSignal("")
		c := ui.Current()
		type searchKey struct{ text, mode string }
		submitted := ui.NewSignal(searchKey{strings.TrimSpace(initial), initialMode})
		var cancel func()
		ui.OnCleanup(func() {
			if cancel != nil {
				cancel()
			}
		})
		change := func() { submitted.Set(searchKey{strings.TrimSpace(query.Get()), mode.Get()}) }
		ui.Effect(func() {
			key := searchKey{strings.TrimSpace(query.Get()), mode.Get()}
			if cancel != nil {
				cancel()
			}
			cancel = c.After(250*time.Millisecond, func() { submitted.Set(key) })
		})

		// Search bar + Keyword/Vibe segmented tabs
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(12)).Children(func() {
			ui.TextInput(query).Placeholder("Search movies, series, anime, or describe a vibe…").OnSubmit(change).Style(
				style.Grow(1), style.MinWidth(260), style.Height(42),
				style.Radius(999), style.Padding(0, 18),
				style.Background(surface), style.BorderWidth(1), style.BorderColor(lineStrong),
				style.TextColor(ink), style.FontSize(13),
			)
			aetherSegmentedTabs([]segTab{
				{key: "keyword", label: "Keyword", icon: iconSearch},
				{key: "vibe", label: "Vibe AI", icon: iconSparkles},
			}, mode, false, surface)
			aetherButton(btnAccent, "Search", iconSearch, change)
		})

		// Filter pill bar
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(8)).Children(func() {
			for _, opt := range catalogKinds {
				o := opt
				aetherFilterPill(o.label, func() bool { return kind.Get() == o.value }, func() { kind.Set(o.value) })
			}
			ui.Box().Style(style.Width(1), style.Height(18), style.Background(line))
			for _, opt := range catalogRatings {
				o := opt
				aetherFilterPill(o.label, func() bool { return rating.Get() == o.value }, func() { rating.Set(o.value) })
			}
		})

		ui.DynamicOn(submitted.Get, func(key searchKey) {
			show := func(items []catalogMedia, empty string) {
				ui.Dynamic(func() { a.catalogGrid(catalogFilter(items, "", rating.Get()), empty) })
			}
			if key.mode == "vibe" {
				if len([]rune(key.text)) < 2 {
					catalogMessage("Describe what you're in the mood for to search by vibe.")
					return
				}
				catalogStatic(a, "embedding-status", a.client.GetEmbeddingStatus, func(status *oas.EmbeddingStatus) {
					if !status.Enabled || status.IndexedCount == 0 {
						catalogMessage("Vibe search needs embeddings enabled and an indexed library.")
						return
					}
					catalogViewQuery(a, "vibe-search", func() oas.VibeSearchParams {
						return oas.VibeSearchParams{Q: key.text, Kind: catalogKind(kind.Get()), Limit: oas.NewOptInt32(24)}
					}, catalogCall[*oas.VibeSearchResponse](a.client.VibeSearch), func(data *oas.VibeSearchResponse) {
						show(catalogMap(data.Items, func(hit oas.VibeSearchHit) catalogMedia {
							m := catalogFromMedia(hit.Item)
							m.Reason = fmt.Sprintf("%d%% match", hit.MatchPercent)
							return m
						}), "No matching titles.")
					})
				})
				return
			}
			if key.text == "" {
				section("Recently Added", func() {
					catalogViewQuery(a, "media", func() oas.ListMediaParams {
						return oas.ListMediaParams{Kind: catalogKind(kind.Get()), Sort: catalogString("newest"), Limit: oas.NewOptInt32(24)}
					}, catalogCall[*oas.MediaListResponse](a.client.ListMedia), func(data *oas.MediaListResponse) {
						show(catalogMap(data.Items, catalogFromMedia), "No recent library titles.")
					})
				})
				return
			}
			section("Library Results", func() {
				catalogViewQuery(a, "search", func() oas.SearchMediaParams {
					return oas.SearchMediaParams{Q: key.text, Kind: catalogKind(kind.Get()), Limit: oas.NewOptInt32(48)}
				}, catalogCall[*oas.SearchResponse](a.client.SearchMedia), func(data *oas.SearchResponse) {
					show(catalogMap(data.Items, catalogFromMedia), "No matching library titles.")
				})
			})
			if len([]rune(key.text)) >= 2 {
				section("Catalog Results", func() {
					catalogLoad(func() string { return kind.Get() }, func(ctx context.Context, kind string) (*oas.CatalogBrowseResponse, error) {
						if kind == "" {
							return catalogQuery(ctx, a, key.text)
						}
						params := oas.BrowseCatalogsParams{Search: catalogString(key.text), Kind: catalogKind(kind)}
						return cached(ctx, a, "catalog:filtered-search:"+kind+":"+key.text, func(ctx context.Context) (*oas.CatalogBrowseResponse, error) {
							return expect[*oas.CatalogBrowseResponse](a.client.BrowseCatalogs(ctx, params))
						})
					}, func(data *oas.CatalogBrowseResponse) {
						show(catalogMap(data.Items, catalogFromAddon), "No matching catalog titles.")
					})
				})
			}
		})
	})
}

func catalogFilter(items []catalogMedia, kind, rating string) []catalogMedia {
	if kind == "" && rating == "" {
		return items
	}
	minRating, _ := strconv.ParseFloat(rating, 64)
	filtered := make([]catalogMedia, 0, len(items))
	for _, item := range items {
		if (kind == "" || item.Kind == kind) && item.Rating >= minRating {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

func (a *app) catalogGenres(genre *ui.Signal[string], fallback ...string) {
	catalogStatic(a, "/genres", a.client.ListGenres, func(data *oas.GenreListResponse) {
		options := []catalogOption{{"", "All genres"}}
		for _, g := range data.Items {
			options = append(options, catalogOption{g.Name, g.Name})
		}
		if len(data.Items) == 0 {
			for _, name := range fallback {
				options = append(options, catalogOption{name, name})
			}
		}
		if len(options) > 1 {
			catalogSelect(genre, "Genre", options)
		}
	})
}

func (a *app) catalogBrowse(title, fixedKind string, library bool) {
	page(title, "Browse titles indexed in your library", func() { a.catalogMediaBrowser(fixedKind, library) })
}

func (a *app) catalogMediaBrowser(fixedKind string, library bool) {
	kind, genre, libraryID, sort := ui.NewSignal(fixedKind), ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal("newest")
	viewMode := ui.NewSignal("grid")

	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(10)).Children(func() {
		ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(8)).Children(func() {
			if fixedKind == "" {
				for _, opt := range catalogKinds {
					o := opt
					aetherFilterPill(o.label, func() bool { return kind.Get() == o.value }, func() { kind.Set(o.value) })
				}
			}
			a.catalogGenres(genre)
			catalogSelect(sort, "Sort titles", catalogSorts)
			if library {
				catalogStatic(a, "libraries", a.client.ListLibraries, func(data *oas.LibraryListResponse) {
					options := []catalogOption{{"", "All libraries"}}
					for _, lib := range data.Items {
						options = append(options, catalogOption{uuid.UUID(lib.ID).String(), lib.Name + " (" + string(lib.Kind) + ")"})
					}
					if len(options) > 1 {
						catalogSelect(libraryID, "Library folder", options)
					}
				})
			}
		})
		if library {
			aetherSegmentedTabs([]segTab{
				{key: "grid", label: "Grid"},
				{key: "list", label: "List", icon: iconList},
			}, viewMode, false, surface)
		}
	})

	const limit = 48
	ui.DynamicOn(func() oas.ListMediaParams {
		return oas.ListMediaParams{Kind: catalogKind(kind.Get()), Genre: catalogString(genre.Get()), LibraryId: catalogOptionalID(libraryID.Get()), Sort: catalogString(sort.Get()), Limit: oas.NewOptInt32(limit)}
	}, func(filters oas.ListMediaParams) {
		offset := ui.NewSignal(int32(0))
		catalogViewQuery(a, "media", func() oas.ListMediaParams { p := filters; p.Offset = oas.NewOptInt32(offset.Get()); return p }, catalogCall[*oas.MediaListResponse](a.client.ListMedia), func(data *oas.MediaListResponse) {
			start := data.Offset
			if data.Total > limit {
				catalogRow(func() {
					aetherButton(btnSurface, "Previous", iconChevronLeft, func() { offset.Set(max(0, start-limit)) })
					ui.Text(fmt.Sprintf("%d–%d of %d", start+1, int(start)+len(data.Items), data.Total)).Style(style.FontSize(12), style.TextColor(muted))
					aetherButton(btnSurface, "Next", iconChevronRight, func() {
						if int64(start)+limit < data.Total {
							offset.Set(start + limit)
						}
					})
				})
			} else if data.Total > 0 {
				ui.Text(fmt.Sprintf("%d titles", data.Total)).Style(style.FontSize(12), style.TextColor(inkSubtle))
			}
			items := catalogMap(data.Items, catalogFromMedia)
			ui.Dynamic(func() {
				if viewMode.Get() != "list" || len(items) == 0 {
					a.catalogGrid(items, "No titles match these filters.")
					return
				}
				ui.Column().Style(style.Gap(8), style.Width(style.Fill)).Children(func() {
					for _, m := range items {
						item := m
						ui.Row().Style(
							style.Width(style.Fill), style.Align(style.Center), style.Gap(14),
							style.Padding(10, 14), style.Radius(14),
							style.Background(surface), style.BorderWidth(1), style.BorderColor(line),
							style.Hover(style.BorderColor(lineStrong)),
						).Children(func() {
							a.catalogArtRounded(item.PosterURL, item.Title, 44, 66, 8)
							ui.Column().Style(style.Grow(1), style.MinWidth(120), style.Gap(3)).Children(func() {
								ui.Text(item.Title).Style(style.FontSize(14), style.FontWeight(style.Bold), style.TextColor(ink), style.SingleLine(true), style.Ellipsis("…"))
								ui.Text(item.meta()).Style(style.FontSize(12), style.TextColor(muted), style.SingleLine(true))
							})
							aetherButton(btnGlass, "Details", nil, func() { a.router.Push(item.detailPath()) })
							a.catalogQuickPlay(item)
						})
					}
				})
			})
		})
	})
}

type discoverFilters struct{ provider, kind, genre, rating, sort, season string }

func (f discoverFilters) params() oas.ExploreDiscoveryParams {
	p := oas.ExploreDiscoveryParams{Kind: catalogKind(f.kind), Genre: catalogString(f.genre), Sort: catalogString(f.sort), Season: catalogString(f.season)}
	if f.provider == "catalog" || f.provider == "anilist" {
		p.Provider = oas.NewOptExploreProviderFilter(oas.ExploreProviderFilter(f.provider))
	}
	if rating, err := strconv.ParseFloat(f.rating, 64); err == nil && rating > 0 {
		p.MinRating = oas.NewOptFloat64(rating)
	}
	return p
}

func (a *app) catalogDiscover() {
	page("Discover", "Explore curated shelves, anime seasons, add-on catalogs, and your library", func() {
		provider, kind, genre, rating, sort := ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal("")
		season := ui.NewSignal([]string{"WINTER", "SPRING", "SUMMER", "FALL"}[(int(time.Now().UTC().Month())-1)/3])
		byCatalog := ui.NewSignal("")
		filters := func() discoverFilters {
			f := discoverFilters{provider: provider.Get(), kind: kind.Get(), genre: genre.Get(), rating: rating.Get(), sort: sort.Get()}
			if f.provider == "anilist" {
				f.season = season.Get()
			}
			return f
		}

		// Source filter pills
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(8)).Children(func() {
			providers := []catalogOption{
				{"", "Explore All"},
				{"catalog", "Catalog"},
				{"anilist", "AniList"},
				{"local", "Local Library"},
				{"addons", "Add-ons"},
			}
			for _, opt := range providers {
				o := opt
				aetherFilterPill(o.label, func() bool { return provider.Get() == o.value }, func() { provider.Set(o.value) })
			}
		})

		// Secondary filters (kind pills + genre/rating/sort/season selects)
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(8)).Children(func() {
			for _, opt := range catalogKinds {
				o := opt
				aetherFilterPill(o.label, func() bool { return kind.Get() == o.value }, func() { kind.Set(o.value) })
			}
			a.catalogGenres(genre, "Action", "Sci-Fi", "Drama", "Comedy", "Thriller", "Fantasy", "Animation")
			catalogSelect(rating, "Minimum rating", catalogRatings)
			catalogSelect(sort, "Sort discovery", append([]catalogOption{{"", "Featured"}}, catalogSorts...))
			ui.Show(func() bool { return provider.Get() == "anilist" }, func() {
				catalogSelect(season, "Anime season", []catalogOption{{"WINTER", "Winter"}, {"SPRING", "Spring"}, {"SUMMER", "Summer"}, {"FALL", "Fall"}})
			})
		})

		ui.Show(func() bool { return provider.Get() == "addons" }, func() {
			catalogViewQuery(a, "catalog-browse", func() oas.BrowseCatalogsParams { return oas.BrowseCatalogsParams{} }, catalogCall[*oas.CatalogBrowseResponse](a.client.BrowseCatalogs), func(data *oas.CatalogBrowseResponse) {
				if len(data.Catalogs) == 0 {
					catalogMessage("No add-on catalogs are configured.")
					return
				}
				options := []catalogOption{{"", "All add-on catalogs"}}
				sources := make(map[string]oas.CatalogSourceSummary, len(data.Catalogs))
				for _, s := range data.Catalogs {
					key := fmt.Sprintf("%s:%s:%s", uuid.UUID(s.AddonId), s.Type, s.CatalogId)
					sources[key] = s
					options = append(options, catalogOption{key, s.AddonName + " · " + s.Name})
				}
				catalogSelect(byCatalog, "Add-on catalog", options)
				ui.DynamicOn(byCatalog.Get, func(selected string) { a.catalogAddonGrid(sources[selected], filters) })
			})
		})
		ui.Show(func() bool { return provider.Get() != "local" && provider.Get() != "addons" }, func() {
			ui.DynamicOn(filters, func(f discoverFilters) {
				catalogViewQuery(a, "/discover/explore", f.params, catalogCall[*oas.DiscoveryExploreResponse](a.client.ExploreDiscovery), func(data *oas.DiscoveryExploreResponse) {
					any := false
					for _, shelf := range data.Shelves {
						if len(shelf.Items) == 0 {
							continue
						}
						if f == (discoverFilters{}) && (shelf.ID == "for-you" || shelf.ID == "catalog-movies" || shelf.ID == "catalog-series") {
							continue
						}
						any = true
						a.catalogDiscoveryRail(shelf, f)
					}
					if !any {
						catalogMessage("No discovery shelves match these filters.")
					}
				})
			})
		})
		ui.Show(func() bool { return provider.Get() == "" || provider.Get() == "local" }, func() {
			section("From Your Library", func() {
				catalogViewQuery(a, "media", func() oas.ListMediaParams {
					return oas.ListMediaParams{Kind: catalogKind(kind.Get()), Genre: catalogString(genre.Get()), Sort: catalogString(firstCatalogText(sort.Get(), "rating")), Limit: oas.NewOptInt32(48)}
				}, catalogCall[*oas.MediaListResponse](a.client.ListMedia), func(data *oas.MediaListResponse) {
					items := catalogMap(data.Items, catalogFromMedia)
					ui.Dynamic(func() { a.catalogGrid(catalogFilter(items, "", rating.Get()), "No matching library titles.") })
				})
			})
		})
		ui.Show(func() bool { return provider.Get() == "" }, func() {
			section("Add-on Catalogs", func() { a.catalogAddonGrid(oas.CatalogSourceSummary{}, filters) })
		})
	})
}

func catalogFromAddon(m oas.CatalogItem) catalogMedia {
	return catalogMedia{Kind: string(m.Kind), Title: m.Title, Overview: m.Overview.Value, Rating: m.Rating.Value,
		PosterURL: m.PosterUrl.Value, BackdropURL: m.BackdropUrl.Value, ReleaseYear: m.ReleaseYear.Value,
		Genres: m.Genres, TMDB: m.ExternalIds.Tmdb.Value, LocalMediaID: catalogUUID(m.LocalMediaId), Reason: m.SourceAddonName}.remote()
}

func (a *app) catalogAddonGrid(source oas.CatalogSourceSummary, filters func() discoverFilters) {
	catalogViewQuery(a, "catalog-browse", func() oas.BrowseCatalogsParams {
		f := filters()
		p := oas.BrowseCatalogsParams{Kind: catalogKind(f.kind), Genre: catalogString(f.genre)}
		if source.CatalogId != "" {
			p.CatalogId = catalogString(source.CatalogId)
			p.AddonId = oas.NewOptUUID(source.AddonId)
			p.Kind = catalogKind(source.Type)
		}
		return p
	}, catalogCall[*oas.CatalogBrowseResponse](a.client.BrowseCatalogs), func(data *oas.CatalogBrowseResponse) {
		ui.DynamicOn(filters, func(f discoverFilters) {
			items := catalogFilter(catalogMap(data.Items, catalogFromAddon), f.kind, f.rating)
			if f.sort != "" {
				slices.SortStableFunc(items, func(a, b catalogMedia) int {
					switch f.sort {
					case "rating":
						if a.Rating > b.Rating {
							return -1
						}
						if a.Rating < b.Rating {
							return 1
						}
						return 0
					case "year", "newest":
						return int(b.ReleaseYear - a.ReleaseYear)
					default:
						return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
					}
				})
			}
			a.catalogGrid(items, "No matching add-on titles.")
		})
	})
}

func (a *app) catalogDiscoveryRail(shelf oas.DiscoveryShelf, f discoverFilters) {
	link := catalogURL("/shelf/"+catalogPathID(shelf.ID), "provider", f.provider, "kind", f.kind, "genre", f.genre, "minRating", f.rating, "sort", f.sort, "season", f.season)
	items := catalogMap(shelf.Items[:min(18, len(shelf.Items))], catalogFromDiscovery)
	a.catalogPosterRail(shelf.Title, shelf.Subtitle.Value, link, items)
}

func (a *app) catalogShelf(id string, r *ui.Route) {
	page("", "", func() {
		aetherButton(btnGhost, "Back to Discover", iconArrowLeft, func() {
			if a.router.CanGoBack() {
				a.router.Back()
			} else {
				a.router.Push("/discover")
			}
		})
		catalogViewQuery(a, "/discover/explore", func() oas.ExploreDiscoveryParams {
			_, query, _ := strings.Cut(r.Location(), "?")
			q, _ := url.ParseQuery(query)
			return (discoverFilters{q.Get("provider"), q.Get("kind"), q.Get("genre"), q.Get("minRating"), q.Get("sort"), q.Get("season")}).params()
		}, catalogCall[*oas.DiscoveryExploreResponse](a.client.ExploreDiscovery), func(explore *oas.DiscoveryExploreResponse) {
			for _, shelf := range explore.Shelves {
				if shelf.ID != id {
					continue
				}
				aetherPageHeader(shelf.Title, shelf.Subtitle.Value, nil)
				a.catalogGrid(catalogMap(shelf.Items, catalogFromDiscovery), "This shelf is empty.")
				return
			}
			catalogMessage("This shelf is no longer available.")
			aetherButton(btnSurface, "Back to Discover", iconArrowLeft, func() { a.router.Push("/discover") })
		})
	})
}

func (a *app) catalogCalendar() {
	page("Release Calendar", "Upcoming movies, series episodes, and anime broadcasts", func() {
		days, kind, tracked := ui.NewSignal("14"), ui.NewSignal(""), ui.NewSignal(false)
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(8)).Children(func() {
			for _, opt := range []catalogOption{{"7", "7 days"}, {"14", "14 days"}, {"30", "30 days"}} {
				o := opt
				aetherFilterPill(o.label, func() bool { return days.Get() == o.value }, func() { days.Set(o.value) })
			}
			ui.Box().Style(style.Width(1), style.Height(18), style.Background(line))
			for _, opt := range catalogKinds {
				o := opt
				aetherFilterPill(o.label, func() bool { return kind.Get() == o.value }, func() { kind.Set(o.value) })
			}
			ui.Box().Style(style.Width(1), style.Height(18), style.Background(line))
			aetherFilterPill("Tracked Only", tracked.Get, func() { tracked.Set(!tracked.Get()) })
		})

		catalogViewQuery(a, "/discover/calendar", func() oas.GetReleaseCalendarParams {
			p := oas.GetReleaseCalendarParams{Kind: catalogKind(kind.Get())}
			if d, _ := strconv.Atoi(days.Get()); d != 14 {
				p.Days = oas.NewOptInt32(int32(d))
			}
			if tracked.Get() {
				p.TrackedOnly = oas.NewOptBool(true)
			}
			return p
		}, catalogCall[*oas.ReleaseCalendarResponse](a.client.GetReleaseCalendar), func(data *oas.ReleaseCalendarResponse) {
			if len(data.Items) == 0 {
				catalogMessage("No upcoming releases in this window.")
				return
			}
			groups := make(map[string][]oas.CalendarEntry)
			var dates []string
			for _, item := range data.Items {
				if _, ok := groups[item.AirDate]; !ok {
					dates = append(dates, item.AirDate)
				}
				groups[item.AirDate] = append(groups[item.AirDate], item)
			}
			slices.Sort(dates)
			now := time.Now().UTC()
			today, tomorrow := now.Format(time.DateOnly), now.AddDate(0, 0, 1).Format(time.DateOnly)
			for _, date := range dates {
				label := date
				switch date {
				case today:
					label = "Today"
				case tomorrow:
					label = "Tomorrow"
				default:
					if t, err := time.Parse(time.DateOnly, date); err == nil {
						label = t.Format("Monday, January 2")
					}
				}
				section(label, func() {
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Start), style.Gap(18)).Children(func() {
						for _, item := range groups[date] {
							m := catalogMedia{Kind: string(item.Kind), Title: item.Title, PosterURL: item.PosterUrl.Value, BackdropURL: item.BackdropUrl.Value, TMDB: item.ExternalIds.Tmdb.Value, LocalMediaID: catalogUUID(item.LocalMediaId)}.remote()
							var extra []string
							if item.EpisodeLabel.Set {
								extra = append(extra, item.EpisodeLabel.Value)
							}
							if item.SourceName != "" {
								extra = append(extra, item.SourceName)
							}
							a.catalogPoster(m, strings.Join(extra, " · "))
						}
					})
				})
			}
		})
	})
}
