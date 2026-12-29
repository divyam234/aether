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
	page("Home", "Pick up where you left off or find something new", func() {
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
		ui.Loading(func() {}, func() {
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
	paused, hovered := ui.NewSignal(false), ui.NewSignal(false)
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
			selected.Get() // A manual step restarts the timer.
			if !paused.Get() && !hovered.Get() && !c.Preferences().ReduceMotion {
				cancel = c.After(7*time.Second, func() { step(1) })
			}
		})
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(8)).OnHover(hovered.Set).Children(func() {
		ui.DynamicOn(selected.Get, func(i int) {
			m := slides[i]
			a.catalogHero(m, "Featured · "+m.Kind, false, func() {
				ui.PrimaryButton("Details").OnClick(func() { a.router.Push(m.detailPath()) })
				a.catalogQuickPlay(m)
			})
		})
		if len(slides) > 1 {
			catalogRow(func() {
				ui.Button("‹").Label("Previous featured title").OnClick(func() { step(-1) })
				ui.Text(func() string { return fmt.Sprintf("%d / %d", selected.Get()+1, len(slides)) }).Style(style.TextColor(muted))
				ui.Button("›").Label("Next featured title").OnClick(func() { step(1) })
				ui.Show(func() bool { return !c.Preferences().ReduceMotion }, func() {
					ui.Button(func() string {
						if paused.Get() {
							return "Resume carousel"
						}
						return "Pause carousel"
					}).OnClick(func() { paused.Set(!paused.Get()) })
				})
			})
		}
	})
}

func (a *app) catalogHomeLibrary(home *oas.HomeHubResponse) {
	a.catalogWatchingRail("Continue Watching", "/continue", catalogMap(home.ContinueWatching, catalogFromContinue), true, nil)
	a.catalogWatchingRail("Next Up", "/continue", catalogMap(home.NextUp, catalogFromNext), false, nil)
	a.catalogPosterRail("Recently Added Movies", "", "/movies", catalogMap(home.RecentlyAddedMovies, catalogFromMedia))
	a.catalogPosterRail("Recently Added Series", "", "/tv", catalogMap(home.RecentlyAddedSeries, catalogFromMedia))
	a.catalogPosterRail("Top Rated", "", "", catalogMap(home.TopRated, catalogFromMedia))
	if !home.Hero.Set && len(home.ContinueWatching)+len(home.NextUp)+len(home.RecentlyAddedMovies)+len(home.RecentlyAddedSeries)+len(home.TopRated) == 0 {
		catalogMessage("Your library is empty. Add a media folder or browse available titles.")
		catalogRow(func() {
			ui.Button("Manage libraries").OnClick(func() { a.router.Push("/library-mgmt") })
			ui.Button("Explore Discover").OnClick(func() { a.router.Push("/discover") })
			ui.Button("Configure sources").OnClick(func() { a.router.Push("/sources") })
		})
	}
}

func (a *app) catalogSearch(initial, initialMode string) {
	page("Search", "Find a title or describe what you want to watch", func() {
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
		catalogRow(func() {
			ui.TextInput(query).Placeholder("Title, ID, or a description").OnSubmit(change).Style(style.Grow(1), style.MinWidth(150))
			catalogSelect(mode, "Search mode", []catalogOption{{"keyword", "Keyword"}, {"vibe", "Vibe search"}})
			ui.PrimaryButton("Search").OnClick(change)
		})
		catalogRow(func() {
			catalogSelect(kind, "Media kind", catalogKinds)
			catalogSelect(rating, "Minimum rating", catalogRatings)
		})
		ui.DynamicOn(submitted.Get, func(key searchKey) {
			show := func(items []catalogMedia, empty string) {
				ui.Dynamic(func() { a.catalogGrid(catalogFilter(items, "", rating.Get()), empty) })
			}
			if key.mode == "vibe" {
				if len([]rune(key.text)) < 2 {
					catalogMessage("Describe what you’re in the mood for to search by vibe.")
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
				section("Recently added", func() {
					catalogViewQuery(a, "media", func() oas.ListMediaParams {
						return oas.ListMediaParams{Kind: catalogKind(kind.Get()), Sort: catalogString("newest"), Limit: oas.NewOptInt32(24)}
					}, catalogCall[*oas.MediaListResponse](a.client.ListMedia), func(data *oas.MediaListResponse) {
						show(catalogMap(data.Items, catalogFromMedia), "No recent library titles.")
					})
				})
				return
			}
			section("Library results", func() {
				catalogViewQuery(a, "search", func() oas.SearchMediaParams {
					return oas.SearchMediaParams{Q: key.text, Kind: catalogKind(kind.Get()), Limit: oas.NewOptInt32(48)}
				}, catalogCall[*oas.SearchResponse](a.client.SearchMedia), func(data *oas.SearchResponse) {
					show(catalogMap(data.Items, catalogFromMedia), "No matching library titles.")
				})
			})
			if len([]rune(key.text)) >= 2 {
				section("Catalog results", func() {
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
	list := ui.NewSignal(false)
	catalogRow(func() {
		if fixedKind == "" {
			catalogSelect(kind, "Media kind", catalogKinds)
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
			ui.Checkbox(list, "List view")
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
					ui.Button("Previous page").Disabled(start == 0).OnClick(func() { offset.Set(max(0, start-limit)) })
					ui.Text(fmt.Sprintf("%d–%d of %d", start+1, int(start)+len(data.Items), data.Total)).Style(style.TextColor(muted))
					ui.Button("Next page").Disabled(int64(start)+limit >= data.Total).OnClick(func() { offset.Set(start + limit) })
				})
			} else if data.Total > 0 {
				catalogMessage(fmt.Sprintf("%d titles", data.Total))
			}
			items := catalogMap(data.Items, catalogFromMedia)
			ui.Dynamic(func() {
				if !list.Get() || len(items) == 0 {
					a.catalogGrid(items, "No titles match these filters.")
					return
				}
				ui.Column().Style(style.Gap(8), style.Width(style.Fill)).Children(func() {
					for _, m := range items {
						catalogRow(func() {
							a.catalogArt(m.PosterURL, m.Title, 46, 68)
							ui.Column().Style(style.Grow(1), style.MinWidth(120)).Children(func() { ui.Text(m.Title).Style(style.FontWeight(style.Bold)); catalogMessage(m.meta()) })
							ui.Button("Details").Label("Details: " + m.Title).OnClick(func() { a.router.Push(m.detailPath()) })
							a.catalogQuickPlay(m)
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
	page("Discover", "Explore recommendations, catalogs, and your library", func() {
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
		catalogRow(func() {
			catalogSelect(provider, "Discovery source", []catalogOption{{"", "Explore all"}, {"catalog", "Catalog"}, {"anilist", "AniList"}, {"local", "Library"}, {"addons", "Add-on catalogs"}})
			catalogSelect(kind, "Media kind", catalogKinds)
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
			section("From your library", func() {
				catalogViewQuery(a, "media", func() oas.ListMediaParams {
					return oas.ListMediaParams{Kind: catalogKind(kind.Get()), Genre: catalogString(genre.Get()), Sort: catalogString(firstCatalogText(sort.Get(), "rating")), Limit: oas.NewOptInt32(48)}
				}, catalogCall[*oas.MediaListResponse](a.client.ListMedia), func(data *oas.MediaListResponse) {
					items := catalogMap(data.Items, catalogFromMedia)
					ui.Dynamic(func() { a.catalogGrid(catalogFilter(items, "", rating.Get()), "No matching library titles.") })
				})
			})
		})
		ui.Show(func() bool { return provider.Get() == "" }, func() {
			section("Add-on catalogs", func() { a.catalogAddonGrid(oas.CatalogSourceSummary{}, filters) })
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
	page("Discovery Shelf", "Browse every title on this shelf", func() {
		catalogViewQuery(a, "/discover/explore", func() oas.ExploreDiscoveryParams {
			_, query, _ := strings.Cut(r.Location(), "?")
			q, _ := url.ParseQuery(query)
			return (discoverFilters{q.Get("provider"), q.Get("kind"), q.Get("genre"), q.Get("minRating"), q.Get("sort"), q.Get("season")}).params()
		}, catalogCall[*oas.DiscoveryExploreResponse](a.client.ExploreDiscovery), func(explore *oas.DiscoveryExploreResponse) {
			for _, shelf := range explore.Shelves {
				if shelf.ID != id {
					continue
				}
				section(shelf.Title, func() {
					if shelf.Subtitle.Set {
						catalogMessage(shelf.Subtitle.Value)
					}
					a.catalogGrid(catalogMap(shelf.Items, catalogFromDiscovery), "This shelf is empty.")
				})
				return
			}
			catalogMessage("This shelf is no longer available.")
			ui.Button("Back to Discover").OnClick(func() { a.router.Push("/discover") })
		})
	})
}

func (a *app) catalogCalendar() {
	page("Release Calendar", "Upcoming movies, series episodes, and anime broadcasts", func() {
		days, kind, tracked := ui.NewSignal("14"), ui.NewSignal(""), ui.NewSignal(false)
		catalogRow(func() {
			catalogSelect(days, "Calendar window", []catalogOption{{"7", "7 days"}, {"14", "14 days"}, {"30", "30 days"}})
			catalogSelect(kind, "Media kind", catalogKinds)
			ui.Checkbox(tracked, "Tracked only")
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
