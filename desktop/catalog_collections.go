package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/divyam234/aether/gen/oas"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/google/uuid"
)

func (a *app) catalogLibrary() {
	page("", "", func() {
		tab := ui.NewSignal("watchlist")
		aetherPageHeader("Library", "Your saved watchlist and local media files", func() {
			aetherSegmentedTabs([]segTab{
				{key: "watchlist", label: "Watchlist", icon: iconBookmark},
				{key: "local", label: "Local Files", icon: iconLibrary},
			}, tab, false, surface)
		})
		ui.DynamicOn(tab.Get, func(tab string) {
			if tab == "local" {
				a.catalogMediaBrowser("", true)
			} else {
				a.catalogWatchlist(true)
			}
		})
	})
}

func catalogCollectionPath(id oas.UUID) string { return uuid.UUID(id).String() }

func (a *app) catalogWatchlist(onlyWatchlist bool) {
	body := func() {
		selected := ui.NewSignal("")
		revision := ui.NewSignal(0)
		changed := func() { revision.Set(revision.Get() + 1) }
		if !onlyWatchlist {
			a.catalogCreateCollection(func(id oas.UUID) { selected.Set(catalogCollectionPath(id)); changed() })
		}
		ui.DynamicOn(revision.Get, func(int) {
			catalogStatic(a, "collections", a.client.ListCollections, func(data *oas.CollectionListResponse) {
				var available []oas.Collection
				for _, c := range data.Items {
					if !onlyWatchlist || c.Kind == oas.CollectionKindWatchlist {
						available = append(available, c)
					}
				}
				if len(available) == 0 {
					if onlyWatchlist {
						catalogMessage("Your watchlist is empty. Add a title from its details page.")
					} else {
						catalogMessage("No collections yet. Create one or add a title to your watchlist from its details page.")
					}
					return
				}
				choice := func() oas.UUID {
					id := selected.Get()
					for _, c := range available {
						if catalogCollectionPath(c.ID) == id {
							return c.ID
						}
					}
					return available[0].ID
				}
				if !onlyWatchlist && len(available) > 1 {
					selection := ui.NewSignal(catalogCollectionPath(choice()))
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(8)).Children(func() {
						for _, col := range available {
							c := col
							key := catalogCollectionPath(c.ID)
							aetherFilterPill(fmt.Sprintf("%s (%d)", c.Name, c.ItemCount),
								func() bool { return selection.Get() == key },
								func() { selection.Set(key) })
						}
					})
					ui.DynamicOn(selection.Get, func(raw string) {
						if id, err := uuid.Parse(raw); err == nil {
							a.catalogCollection(oas.UUID(id), false, func() { selected.Set(raw); changed() })
						}
					})
				} else {
					a.catalogCollection(choice(), onlyWatchlist, changed)
				}
			})
		})
	}
	if onlyWatchlist {
		body()
		return
	}
	page("Watchlist & Collections", "Saved titles and smart collections for this profile", body)
}

func (a *app) catalogCollection(id oas.UUID, onlyWatchlist bool, changed func()) {
	catalogViewQuery(a, "collection", func() oas.GetCollectionParams { return oas.GetCollectionParams{CollectionId: id} }, catalogCall[*oas.CollectionDetailResponse](a.client.GetCollection), func(data *oas.CollectionDetailResponse) {
		c := data.Collection
		section(c.Name, func() {
			if c.Description.Set {
				catalogMessage(c.Description.Value)
			}
			if !onlyWatchlist && c.Kind != oas.CollectionKindWatchlist {
				a.catalogDeleteCollection(c, changed)
			}
			if len(data.Items) == 0 {
				catalogMessage("No titles in this collection.")
				return
			}
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Start), style.Gap(18)).Children(func() {
				for _, item := range data.Items {
					m := catalogFromMedia(item)
					ui.Column().Style(style.Width(168), style.NoShrink(true), style.Gap(6)).Children(func() {
						a.catalogPoster(m, "")
						if c.Kind != oas.CollectionKindSmart {
							busy, notice, run := catalogAction()
							ui.ButtonBase().Label("Remove " + m.Title + " from " + c.Name).Disabled(busy).Style(
								style.AlignSelf(style.Start), style.Padding(4, 10), style.Radius(999),
								style.Background(surfaceSubtle), style.BorderWidth(1), style.BorderColor(line),
								style.Cursor(style.CursorPointer), style.Hover(style.BorderColor(colDangerBorder)),
							).OnClick(func() {
								run(func(ctx context.Context) error { return a.catalogRemove(ctx, c.ID, m.mediaID()) }, changed)
							}).Children(func() {
								ui.Text("Remove").Style(style.FontSize(11), style.FontWeight(style.Medium), style.TextColor(muted))
							})
							catalogNotice(notice)
						}
					})
				}
			})
		})
	})
}

func (a *app) catalogCreateCollection(done func(oas.UUID)) {
	open := ui.NewSignal(false)
	aetherButton(btnAccent, "New Collection", iconFolderPlus, func() { open.Set(true) })
	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(
			style.Width(490), style.MaxWidth(style.Fill), style.Gap(12), style.Padding(24),
			style.Radius(20), style.Background(surface), style.BorderWidth(1), style.BorderColor(lineStrong),
		).Children(func() {
			name, description, kind := ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal("custom")
			mediaKind, rating, genre, sort := ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal("newest")
			unwatched := ui.NewSignal(false)
			busy, notice, run := catalogAction()
			ui.Text("New Collection").Style(style.FontSize(20), style.FontWeight(style.Bold), style.TextColor(ink))
			ui.TextInput(name).Placeholder("Name").Label("Collection name").Style(style.Background(canvas), style.Radius(12), style.BorderWidth(1), style.BorderColor(line))
			ui.TextInput(description).Placeholder("Description (optional)").Label("Collection description").Style(style.Background(canvas), style.Radius(12), style.BorderWidth(1), style.BorderColor(line))
			aetherSegmentedTabs([]segTab{
				{key: "custom", label: "Custom"},
				{key: "smart", label: "Smart"},
			}, kind, true, canvas)
			ui.Show(func() bool { return kind.Get() == "smart" }, func() {
				catalogRow(func() {
					catalogSelect(mediaKind, "Media kind", catalogKinds)
					catalogSelect(rating, "Minimum rating", catalogRatings)
				})
				catalogRow(func() { a.catalogGenres(genre); catalogSelect(sort, "Sort smart collection", catalogSorts) })
				ui.Checkbox(unwatched, "Unwatched only")
			})
			catalogNotice(notice)
			catalogRow(func() {
				aetherButton(btnGhost, "Cancel", nil, func() { open.Set(false) })
				aetherButton(btnAccent, "Create", nil, func() {
					if busy.Get() || strings.TrimSpace(name.Get()) == "" {
						return
					}
					req := oas.CreateCollectionRequest{Name: strings.TrimSpace(name.Get()), Description: catalogString(strings.TrimSpace(description.Get())), Kind: oas.CollectionKind(kind.Get())}
					if req.Kind == oas.CollectionKindSmart {
						rules := oas.SmartCollectionRules{MediaKind: catalogKind(mediaKind.Get()), SortBy: catalogString(sort.Get()), UnwatchedOnly: oas.NewOptBool(unwatched.Get())}
						if g := genre.Get(); g != "" {
							rules.Genres = []string{g}
						}
						if r, err := strconv.ParseFloat(rating.Get(), 64); err == nil {
							rules.MinRating = oas.NewOptFloat64(r)
						}
						req.Rules = oas.NewOptSmartCollectionRules(rules)
					}
					var result *oas.Collection
					run(func(ctx context.Context) error {
						var err error
						result, err = expect[*oas.Collection](a.client.CreateCollection(ctx, &req))
						if err == nil {
							a.invalidate()
						}
						return err
					}, func() { open.Set(false); done(result.ID) })
				})
			})
		})
	})
}

func (a *app) catalogDeleteCollection(c oas.Collection, changed func()) {
	open := ui.NewSignal(false)
	aetherButton(btnDanger, "Delete Collection", iconTrash, func() { open.Set(true) })
	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(
			style.Width(420), style.MaxWidth(style.Fill), style.Gap(12), style.Padding(24),
			style.Radius(20), style.Background(surface), style.BorderWidth(1), style.BorderColor(lineStrong),
		).Children(func() {
			busy, notice, run := catalogAction()
			ui.Text("Delete "+c.Name+"?").Style(style.FontSize(18), style.FontWeight(style.Bold), style.TextColor(ink))
			catalogMessage("This removes the collection, not the titles in it.")
			catalogNotice(notice)
			catalogRow(func() {
				aetherButton(btnGhost, "Cancel", nil, func() { open.Set(false) })
				aetherButton(btnDanger, "Delete Collection", iconTrash, func() {
					if busy.Get() {
						return
					}
					run(func(ctx context.Context) error {
						_, err := expect[*oas.DeleteCollectionNoContent](a.client.DeleteCollection(ctx, oas.DeleteCollectionParams{CollectionId: c.ID}))
						if err == nil {
							a.invalidate()
						}
						return err
					}, func() { open.Set(false); changed() })
				})
			})
		})
	})
}

func (a *app) catalogRemove(ctx context.Context, id oas.UUID, mediaID string) error {
	_, err := expect[*oas.RemoveCollectionItemNoContent](a.client.RemoveCollectionItem(ctx, oas.RemoveCollectionItemParams{CollectionId: id, MediaItemId: mediaID}))
	if err == nil {
		a.invalidate()
	}
	return err
}

func (a *app) catalogAdd(ctx context.Context, id oas.UUID, mediaID string) error {
	_, err := expect[*oas.AddCollectionItemNoContent](a.client.AddCollectionItem(ctx, &oas.AddCollectionItemRequest{MediaItemId: mediaID}, oas.AddCollectionItemParams{CollectionId: id}))
	if err == nil {
		a.invalidate()
	}
	return err
}

func (a *app) catalogMembership(mediaID string, media catalogMedia) {
	revision := ui.NewSignal(0)
	changed := func() { revision.Set(revision.Get() + 1) }
	ui.DynamicOn(revision.Get, func(int) {
		catalogStatic(a, "collections", a.client.ListCollections, func(data *oas.CollectionListResponse) {
			var watchlist oas.Collection
			var custom []oas.Collection
			for _, c := range data.Items {
				switch c.Kind {
				case oas.CollectionKindWatchlist:
					watchlist = c
				case oas.CollectionKindCustom:
					custom = append(custom, c)
				}
			}
			ui.Row().Style(style.Align(style.Center), style.Wrap(true), style.Gap(8)).Children(func() {
				if watchlist.Kind == oas.CollectionKindWatchlist {
					catalogViewQuery(a, "collection", func() oas.GetCollectionParams { return oas.GetCollectionParams{CollectionId: watchlist.ID} }, catalogCall[*oas.CollectionDetailResponse](a.client.GetCollection), func(data *oas.CollectionDetailResponse) {
						existing := catalogMembershipID(data.Items, mediaID, media)
						a.catalogWatchlistButton(watchlist, mediaID, existing, changed)
					})
				} else {
					a.catalogWatchlistButton(watchlist, mediaID, "", changed)
				}
				if len(custom) > 0 {
					a.catalogAddToCustom(mediaID, media, custom)
				}
			})
		})
	})
}

func catalogMembershipID(items []oas.MediaItem, mediaID string, media catalogMedia) string {
	for _, item := range items {
		m := catalogFromMedia(item)
		// Use the member's route ID for deletion, not the viewed title's
		// ID: either may be the catalog copy of the other.
		if m.mediaID() == mediaID || (m.ref() != "" && m.ref() == media.ref()) {
			return m.mediaID()
		}
	}
	return ""
}

func (a *app) catalogWatchlistButton(collection oas.Collection, mediaID, existing string, changed func()) {
	busy, notice, run := catalogAction()
	label := "Watchlist"
	ic := iconBookmark
	if existing != "" {
		label = "In Watchlist"
		ic = iconBookmarkFill
	}
	aetherButton(btnGlass, label, ic, func() {
		if busy.Get() {
			return
		}
		run(func(ctx context.Context) error {
			id := collection.ID
			if collection.Kind != oas.CollectionKindWatchlist {
				created, err := expect[*oas.Collection](a.client.CreateCollection(ctx, &oas.CreateCollectionRequest{Name: "Watchlist", Kind: oas.CollectionKindWatchlist}))
				if err != nil {
					return err
				}
				id = created.ID
				a.invalidate()
			}
			if existing != "" {
				return a.catalogRemove(ctx, id, existing)
			}
			return a.catalogAdd(ctx, id, mediaID)
		}, changed)
	})
	catalogNotice(notice)
}

func (a *app) catalogAddToCustom(mediaID string, m catalogMedia, collections []oas.Collection) {
	open := ui.NewSignal(false)
	aetherButton(btnGlass, "Collection", iconFolderPlus, func() { open.Set(true) })
	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(
			style.Width(430), style.MaxWidth(style.Fill), style.Gap(12), style.Padding(24),
			style.Radius(20), style.Background(surface), style.BorderWidth(1), style.BorderColor(lineStrong),
		).Children(func() {
			ui.Text("Add to Collection").Style(style.FontSize(18), style.FontWeight(style.Bold), style.TextColor(ink))
			ui.Text(m.Title).Style(style.FontSize(13), style.TextColor(muted))
			busy, notice, run := catalogAction()
			options := make([]catalogOption, 0, len(collections))
			for _, c := range collections {
				options = append(options, catalogOption{catalogCollectionPath(c.ID), c.Name})
			}
			choice := ui.NewSignal(options[0].value)
			catalogSelect(choice, "Select collection", options)
			catalogNotice(notice)
			catalogRow(func() {
				aetherButton(btnGhost, "Cancel", nil, func() { open.Set(false) })
				aetherButton(btnAccent, "Add", nil, func() {
					if busy.Get() {
						return
					}
					id := catalogOptionalID(choice.Get()).Value
					run(func(ctx context.Context) error { return a.catalogAdd(ctx, id, mediaID) }, func() { open.Set(false) })
				})
			})
		})
	})
}
