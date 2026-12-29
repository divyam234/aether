package main

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/divyam234/aether/gen/oas"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
	"github.com/google/uuid"
)

func (a *app) catalogRoute(r *ui.Route) bool {
	switch {
	case r.Match("/"):
		r.Title("Home")
		r.KeepAlive(false)
		a.catalogHome()
	case r.Match("/search"):
		r.Title("Search")
		ui.DynamicOn(r.Location, func(string) { a.catalogSearch(r.Query("q"), r.Query("mode")) })
	case r.Match("/movies"):
		r.Title("Movies")
		a.catalogBrowse("Movies", "movie", false)
	case r.Match("/tv"):
		r.Title("TV & Anime")
		a.catalogBrowse("TV & Anime", "series", false)
	case r.Match("/movie/{mediaId}"), r.Match("/series/{mediaId}"):
		r.KeepAlive(false)
		r.Title("Title details")
		a.catalogDetail(r.Param("mediaId"))
	case r.Match("/discover"):
		r.Title("Discover")
		a.catalogDiscover()
	case r.Match("/calendar"):
		r.KeepAlive(false)
		r.Title("Release Calendar")
		a.catalogCalendar()
	case r.Match("/shelf/{shelfId}"):
		r.Title("Discovery Shelf")
		a.catalogShelf(r.Param("shelfId"), r)
	case r.Match("/library"):
		r.KeepAlive(false)
		r.Title("Library")
		a.catalogLibrary()
	case r.Match("/continue"):
		r.KeepAlive(false)
		r.Title("Continue Watching")
		a.catalogContinue()
	case r.Match("/watchlist"):
		r.KeepAlive(false)
		r.Title("Watchlist & Collections")
		a.catalogWatchlist(false)
	default:
		return false
	}
	return true
}

type catalogMedia struct {
	ID, Kind, Title, OriginalTitle, Overview, Tagline, ContentRating string
	PosterURL, BackdropURL, LocalMediaID, AccentColor, Reason, TMDB  string
	ReleaseYear, RuntimeSeconds                                      int32
	Rating                                                           float64
	Genres, Studios                                                  []string
}

func (m catalogMedia) ref() string {
	if m.TMDB != "" && (m.Kind == "movie" || m.Kind == "series") {
		return "tmdb:" + m.Kind + ":" + m.TMDB
	}
	return ""
}

func (m catalogMedia) mediaID() string {
	if m.LocalMediaID != "" {
		return m.LocalMediaID
	}
	if ref := m.ref(); ref != "" {
		// MediaItem envelopes use a deterministic UUID for read-only catalog titles.
		if m.ID == uuid.NewSHA1(uuid.NameSpaceURL, []byte(ref)).String() {
			return ref
		}
	}
	return m.ID
}

func (m catalogMedia) remote() catalogMedia {
	m.ID = m.ref()
	return m
}

func (m catalogMedia) detailPath() string {
	id := m.mediaID()
	if id == "" {
		return ""
	}
	kind := "movie"
	if m.Kind == "series" {
		kind = "series"
	}
	return "/" + kind + "/" + url.PathEscape(id)
}

type catalogWatching struct {
	Media    oas.MediaItem
	Episode  oas.OptEpisode
	Progress oas.PlaybackProgress
}

func catalogFromMedia(m oas.MediaItem) catalogMedia {
	return catalogMedia{ID: uuid.UUID(m.ID).String(), Kind: string(m.Kind), Title: m.Title,
		OriginalTitle: m.OriginalTitle.Value, Overview: m.Overview.Value, Tagline: m.Tagline.Value,
		ContentRating: m.ContentRating.Value, PosterURL: m.PosterUrl.Value, BackdropURL: m.BackdropUrl.Value,
		AccentColor: m.AccentColor, ReleaseYear: m.ReleaseYear.Value, RuntimeSeconds: m.RuntimeSeconds.Value,
		Rating: m.Rating.Value, Genres: m.Genres, Studios: m.Studios, TMDB: m.ExternalIds.Tmdb.Value}
}

func catalogFromDiscovery(m oas.DiscoveryItem) catalogMedia {
	return catalogMedia{Kind: string(m.Kind), Title: m.Title, Overview: m.Overview.Value, Rating: m.Rating.Value,
		PosterURL: m.PosterUrl.Value, BackdropURL: m.BackdropUrl.Value, ReleaseYear: m.ReleaseYear.Value,
		Genres: m.Genres, TMDB: m.ExternalIds.Tmdb.Value, LocalMediaID: catalogUUID(m.LocalMediaId), Reason: m.Reason.Value}.remote()
}

func catalogMap[S, T any](items []S, project func(S) T) []T {
	out := make([]T, len(items))
	for i, item := range items {
		out[i] = project(item)
	}
	return out
}

func catalogUUID(value oas.OptUUID) string {
	if value.Set {
		return uuid.UUID(value.Value).String()
	}
	return ""
}

func catalogOptionalID(value string) oas.OptUUID {
	if parsed, err := uuid.Parse(value); err == nil {
		return oas.NewOptUUID(oas.UUID(parsed))
	}
	return oas.OptUUID{}
}

func catalogString(value string) oas.OptString {
	if value != "" {
		return oas.NewOptString(value)
	}
	return oas.OptString{}
}

func catalogKind(value string) oas.OptMediaKind {
	if value == "movie" || value == "series" {
		return oas.NewOptMediaKind(oas.MediaKind(value))
	}
	return oas.OptMediaKind{}
}

func catalogPathID(id string) string { return url.PathEscape(id) }

func catalogURL(path string, pairs ...string) string {
	q := url.Values{}
	for i := 0; i < len(pairs); i += 2 {
		if pairs[i+1] != "" {
			q.Set(pairs[i], pairs[i+1])
		}
	}
	if len(q) == 0 {
		return path
	}
	return path + "?" + q.Encode()
}

// A fresh query owner per key gives filter and page changes cancellation and an
// honest loading state. Independent sections can still succeed on partial failure.
func catalogLoad[K comparable, T any](key func() K, fetch func(context.Context, K) (T, error), show func(T)) {
	ui.DynamicOn(key, func(k K) {
		queryPanel(func() {
			data := ui.NewAsync(nil, func(ctx context.Context, _ K) (T, error) { return fetch(ctx, k) })
			ui.Dynamic(func() { show(data.Get()) })
		})
	})
}

func catalogRenderAsync[T any](data *ui.Async[T], show func(T)) {
	queryPanel(func() { ui.Dynamic(func() { show(data.Get()) }) })
}

func catalogViewQuery[K comparable, T any](a *app, name string, key func() K, fetch func(context.Context, K) (T, error), show func(T)) {
	catalogLoad(key, func(ctx context.Context, k K) (T, error) {
		var zero K
		cacheKey := name
		if k != zero {
			cacheKey = fmt.Sprintf("%s:%#v", name, k)
		}
		return cached(ctx, a, cacheKey, func(ctx context.Context) (T, error) { return fetch(ctx, k) })
	}, show)
}

func catalogCall[T any, K comparable, R any](call func(context.Context, K) (R, error)) func(context.Context, K) (T, error) {
	return func(ctx context.Context, params K) (T, error) { return expect[T](call(ctx, params)) }
}

func catalogStatic[T any, R any](a *app, name string, call func(context.Context) (R, error), show func(T)) {
	catalogViewQuery(a, name, func() struct{} { return struct{}{} }, func(ctx context.Context, _ struct{}) (T, error) {
		return expect[T](call(ctx))
	}, show)
}

func catalogMessage(text string) {
	ui.Text(text).Style(style.FontSize(13), style.TextColor(muted), style.Padding(4, 0, 8, 0))
}

func catalogRow(content func()) {
	ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Wrap(true), style.Gap(8)).Children(content)
}

type catalogOption struct{ value, label string }

func catalogSelect(value *ui.Signal[string], label string, options []catalogOption) {
	values := make([]string, len(options))
	labels := make(map[string]string, len(options))
	for i, option := range options {
		values[i], labels[option.value] = option.value, option.label
	}
	ui.SelectNamed(value, values, func(v string) string { return labels[v] }).Label(label).Style(
		style.MinWidth(130), style.MaxWidth(240),
		style.Radius(999), style.Background(surface),
		style.BorderWidth(1), style.BorderColor(line),
		style.TextColor(ink), style.FontSize(12),
	)
}

var catalogKinds = []catalogOption{{"", "All titles"}, {"movie", "Movies"}, {"series", "Series"}}
var catalogRatings = []catalogOption{{"", "Any rating"}, {"7", "★ 7.0+"}, {"8", "★ 8.0+"}}
var catalogSorts = []catalogOption{{"newest", "Recently added"}, {"rating", "Highest rated"}, {"year", "Release year"}, {"title", "Title A–Z"}}

func (m catalogMedia) kindLabel() string {
	if m.Kind == "series" {
		return "Series"
	}
	if m.Kind == "movie" {
		return "Movie"
	}
	return ""
}

func (m catalogMedia) subtitleLine() string {
	var parts []string
	if m.ReleaseYear > 0 {
		parts = append(parts, strconv.Itoa(int(m.ReleaseYear)))
	}
	if k := m.kindLabel(); k != "" {
		parts = append(parts, k)
	}
	return strings.Join(parts, " · ")
}

func (m catalogMedia) meta() string {
	var parts []string
	if k := m.kindLabel(); k != "" {
		parts = append(parts, k)
	}
	if m.ReleaseYear > 0 {
		parts = append(parts, strconv.Itoa(int(m.ReleaseYear)))
	}
	if m.ContentRating != "" {
		parts = append(parts, m.ContentRating)
	}
	if m.Rating > 0 {
		parts = append(parts, fmt.Sprintf("★ %.1f", m.Rating))
	}
	return strings.Join(parts, " · ")
}

func (a *app) catalogArt(src, title string, width, height float32) {
	a.catalogArtRounded(src, title, width, height, 12)
}

func (a *app) catalogArtRounded(src, title string, width, height, radius float32) {
	if uri := a.assetURL(src); uri != "" {
		netimage.Image(uri, netimage.Options{Fit: ui.Cover, MaxSide: int(max(width, height) * 2), Placeholder: surface}).
			Label(title).Style(style.Width(width), style.Height(height), style.Radius(radius), style.NoShrink(true))
		return
	}
	ui.Column().Style(
		style.Width(width), style.Height(height), style.NoShrink(true),
		style.Radius(radius), style.Padding(12), style.Align(style.Center), style.Justify(style.Center),
		style.Background(surface),
	).Children(func() {
		ui.Icon(iconFilm).Style(style.Width(22), style.Height(22), style.TextColor(inkFaint))
		ui.Text(title).Style(style.FontSize(11), style.TextColor(inkSubtle), style.TextAlign(style.Center), style.MaxLines(2), style.Ellipsis("…"), style.Padding(6, 0, 0, 0))
	})
}

// catalogPoster matches web/src/components/media/DiscoveryPosterCard.tsx:
// Clean 168x252 (2:3) rounded-2xl poster frame with subtle border, top-right
// rating pill, bottom-left "On Server" pill when locally available, and crisp
// 1-line title + Year · Kind + optional accent reason underneath.
func (a *app) catalogPoster(m catalogMedia, extra string) {
	a.catalogPosterCard(m, extra, false)
}

// catalogPosterHoverGlow matches web/src/components/media/PosterCard.tsx:
// identical resting frame with accent underglow revealed only on hover.
func (a *app) catalogPosterHoverGlow(m catalogMedia, extra string) {
	a.catalogPosterCard(m, extra, true)
}

func (a *app) catalogPosterCard(m catalogMedia, extra string, hoverGlow bool) {
	const width float32 = 168
	const height float32 = 252
	cardBody := func() {
		glow := colInfo
		if color, err := style.ParseHex(m.AccentColor); err == nil {
			glow = color
		}
		frameStyles := []style.Attr{
			style.Width(width), style.Height(height),
			style.Radius(16), style.Overflow(style.Clip),
			style.Background(surface),
			style.BorderWidth(1), style.BorderColor(line),
			animUI,
		}
		if hoverGlow {
			frameStyles = append(frameStyles, style.Dynamic(func() style.Attr {
				strength := float32(a.posterGlow.Get() / 100)
				if strength <= 0.01 {
					return style.Hover(style.BorderColor(lineHover), style.Y(-2))
				}
				return style.Hover(
					style.BorderColor(lineHover),
					style.Y(-2),
					style.Shadow(style.BoxShadow{
						Y:     12,
						Blur:  28 * strength,
						Color: glow.Alpha(0.45 * strength),
					}),
				)
			}))
		} else {
			frameStyles = append(frameStyles, style.Hover(style.BorderColor(lineHover), style.Y(-2)))
		}
		ui.Box().Style(
			frameStyles...,
		).Children(func() {
			a.catalogArtRounded(m.PosterURL, m.Title, width, height, 16)
			if m.Rating > 0 {
				ui.Row().Style(
					style.Position(style.Absolute), style.Top(10), style.Right(10),
					style.Padding(2, 8), style.Radius(999),
					style.Background(canvas.Alpha(0.85)),
					style.BorderWidth(1), style.BorderColor(line),
					style.Align(style.Center), style.Gap(3),
				).Children(func() {
					ui.Text(fmt.Sprintf("★ %.1f", m.Rating)).Style(style.FontSize(10), style.FontWeight(style.Semibold), style.TextColor(colWarning), style.SingleLine(true))
				})
			}
			if m.LocalMediaID != "" {
				ui.Row().Style(
					style.Position(style.Absolute), style.Bottom(10), style.Left(10),
					style.Padding(2, 8), style.Radius(6),
					style.Background(colSuccessSoft),
					style.BorderWidth(1), style.BorderColor(colSuccessBorder),
					style.Align(style.Center),
				).Children(func() {
					ui.Text("ON SERVER").Style(style.FontSize(9), style.FontWeight(style.Semibold), style.TextColor(colSuccess), style.SingleLine(true))
				})
			}
		})

		ui.Column().Style(style.Width(style.Fill), style.Padding(8, 2, 0, 2), style.Gap(2)).Children(func() {
			ui.Text(m.Title).Style(style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(ink), style.SingleLine(true), style.Ellipsis("…"))
			if sub := m.subtitleLine(); sub != "" {
				ui.Text(sub).Style(style.FontSize(10), style.TextColor(inkSubtle), style.SingleLine(true), style.Ellipsis("…"))
			}
			if extra != "" {
				ui.Text(extra).Style(style.FontSize(10), style.FontWeight(style.Medium), style.TextColor(style.Palette.Accent), style.SingleLine(true), style.Ellipsis("…"))
			}
		})
	}

	if target := m.detailPath(); target != "" {
		ui.ButtonBase().Label(m.Title).Style(
			style.Width(width), style.NoShrink(true),
			style.Direction(style.Vertical), style.Align(style.Start),
			style.Background(style.Transparent), style.Padding(0),
			style.Cursor(style.CursorPointer),
			style.Hover(style.Scale(1.02)), style.Pressed(style.Scale(0.985)), animUI,
		).OnClick(func() { a.router.Push(target) }).Children(cardBody)
	} else {
		ui.Column().Style(style.Width(width), style.NoShrink(true), style.Align(style.Start)).Children(cardBody)
	}
}

func (a *app) catalogGrid(items []catalogMedia, empty string) {
	if len(items) == 0 {
		catalogMessage(empty)
		return
	}
	ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Wrap(true), style.Align(style.Start), style.Gap(18)).Children(func() {
		for _, m := range items {
			a.catalogPoster(m, m.Reason)
		}
	})
}

// catalogRail matches web/src/components/media/HorizontalShelf.tsx:
// Clickable bold shelf title with subtle chevron, optional subtitle, and
// right-aligned pair of 32x32 circular chevron scroll buttons.
func (a *app) catalogRail(title, subtitle, link string, draw func()) {
	scroll := ui.NewScrollState()
	ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(12)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(12)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				if link != "" {
					ui.ButtonBase().Label(title).Style(
						style.AlignSelf(style.Start), style.Padding(0), style.Background(style.Transparent),
						style.Align(style.Center), style.Gap(6), style.Cursor(style.CursorPointer),
						style.Hover(style.Opacity(0.85)), animPress,
					).OnClick(func() { a.router.Push(link) }).Children(func() {
						ui.Text(title).Style(style.FontSize(18), style.FontWeight(style.Bold), style.TextColor(ink), style.LetterSpacing(-0.2))
						ui.Icon(iconChevronRight).Style(style.Width(16), style.Height(16), style.TextColor(inkSubtle))
					})
				} else {
					ui.Text(title).Style(style.FontSize(18), style.FontWeight(style.Bold), style.TextColor(ink), style.LetterSpacing(-0.2))
				}
				if subtitle != "" {
					ui.Text(subtitle).Style(style.FontSize(12), style.TextColor(muted))
				}
			})
			ui.Row().Style(style.Align(style.Center), style.Gap(6)).Children(func() {
				scrollAnim := ui.Animation{Duration: 280 * time.Millisecond, Ease: easeSilky}
				aetherCircleIconButton(iconChevronLeft, "Scroll left",
					func() bool { return scroll.X() <= 0 },
					func() { scroll.ScrollTo(max(0, scroll.X()-680), 0, scrollAnim) })
				aetherCircleIconButton(iconChevronRight, "Scroll right",
					func() bool { return scroll.X() >= scroll.MaxX() },
					func() { scroll.ScrollTo(min(scroll.MaxX(), scroll.X()+680), 0, scrollAnim) })
			})
		})
		ui.Row().TrackScroll(scroll).Scrollbars(false).Style(
			style.Width(style.Fill), style.MinWidth(0), style.Overflow(style.ScrollX),
			style.Align(style.Start), style.Gap(14), style.Padding(6, 0, 8, 0),
		).Children(draw)
	})
}

func (a *app) catalogPosterRail(title, subtitle, link string, items []catalogMedia) {
	if len(items) == 0 {
		return
	}
	a.catalogRail(title, subtitle, link, func() {
		for _, m := range items {
			a.catalogPoster(m, m.Reason)
		}
	})
}

// catalogFullBleedHero matches HomePage.tsx & MovieDetailPage.tsx full-bleed
// hero banners with dual pitch-black canvas gradients, glass eyebrow pills,
// large display title, 2–3 line overview, pill actions, and optional top-left
// / bottom-right overlays.
func (a *app) catalogFullBleedHero(m catalogMedia, kicker string, height float32, showPoster bool, topLeft func(), controls func(), bottomRight func()) {
	ui.Box().Style(
		style.Width(style.Fill), style.MinWidth(0), style.Height(height),
		style.Overflow(style.Clip), style.Background(surface),
	).Children(func() {
		if uri := a.assetURL(firstCatalogText(m.BackdropURL, m.PosterURL)); uri != "" {
			netimage.Image(uri, netimage.Options{Fit: ui.Cover, MaxSide: 1920, Placeholder: surface}).
				Style(style.Position(style.Absolute), style.Insets(0), style.Width(style.Fill), style.Height(style.Fill))
		}
		// Left-to-right canvas gradient for headline readability
		ui.Box().Style(
			style.Position(style.Absolute), style.Insets(0), style.Width(style.Fill), style.Height(style.Fill),
			ui.GradientFill(ui.LinearGradient{Angle: 90, From: canvas, To: canvas.Alpha(0.08)}),
		)
		// Bottom-to-top canvas fade into pitch-black page background
		ui.Box().Style(
			style.Position(style.Absolute), style.Insets(0), style.Width(style.Fill), style.Height(style.Fill),
			ui.GradientFill(ui.LinearGradient{Angle: 180, From: canvas.Alpha(0.08), To: canvas}),
		)

		if topLeft != nil {
			ui.Row().Style(style.Position(style.Absolute), style.Top(24), style.Left(40), style.ZIndex(5)).Children(topLeft)
		}

		// Foreground hero content anchored to bottom-left
		ui.Row().Style(
			style.Position(style.Absolute), style.Left(40), style.Right(40), style.Bottom(36),
			style.Align(style.End), style.Gap(28), style.ZIndex(4),
		).Children(func() {
			if showPoster && m.PosterURL != "" {
				ui.Box().Style(
					style.Width(160), style.Height(240), style.NoShrink(true),
					style.Radius(16), style.Overflow(style.Clip),
					style.BorderWidth(1), style.BorderColor(lineStrong),
					style.Shadow(shadowElevated),
				).Children(func() {
					a.catalogArtRounded(m.PosterURL, m.Title, 160, 240, 16)
				})
			}
			ui.Column().Style(style.Grow(1), style.MinWidth(220), style.MaxWidth(640), style.Gap(10)).Children(func() {
				// Eyebrow row: glass pill kicker + rating + year + contentRating
				ui.Row().Style(style.Align(style.Center), style.Wrap(true), style.Gap(8)).Children(func() {
					if kicker != "" {
						aetherBadge(strings.ToUpper(kicker), badgeGlass)
					}
					if m.Rating > 0 {
						ui.Text(fmt.Sprintf("★ %.1f", m.Rating)).Style(style.FontSize(12), style.FontWeight(style.Semibold), style.TextColor(colWarning))
					}
					if m.ReleaseYear > 0 {
						ui.Text(strconv.Itoa(int(m.ReleaseYear))).Style(style.FontSize(12), style.FontWeight(style.Medium), style.TextColor(inkSecondary))
					}
					if m.ContentRating != "" {
						aetherBadge(m.ContentRating, badgeNeutral)
					}
					if m.RuntimeSeconds > 0 {
						mins := m.RuntimeSeconds / 60
						if mins >= 60 {
							ui.Text(fmt.Sprintf("%dh %dm", mins/60, mins%60)).Style(style.FontSize(12), style.TextColor(inkSecondary))
						} else if mins > 0 {
							ui.Text(fmt.Sprintf("%dm", mins)).Style(style.FontSize(12), style.TextColor(inkSecondary))
						}
					}
				})

				ui.Text(m.Title).Style(
					style.FontSize(42), style.FontWeight(style.Bold),
					style.TextColor(ink), style.LetterSpacing(-0.8),
					style.MaxLines(2), style.Ellipsis("…"),
				)

				if m.Tagline != "" && showPoster {
					ui.Text(m.Tagline).Style(style.FontSize(13), style.FontWeight(style.Medium), style.TextColor(inkSecondary), style.MaxLines(1), style.Ellipsis("…"))
				}

				if m.Overview != "" {
					maxLines := 2
					if showPoster {
						maxLines = 3
					}
					ui.Text(m.Overview).Style(style.FontSize(13), style.TextColor(inkSecondary), style.MaxLines(maxLines), style.Ellipsis("…"))
				}

				if showPoster && len(m.Genres) > 0 {
					ui.Row().Style(style.Wrap(true), style.Gap(6), style.Padding(2, 0, 0, 0)).Children(func() {
						for _, g := range m.Genres[:min(5, len(m.Genres))] {
							aetherBadge(g, badgeNeutral)
						}
					})
				}

				if controls != nil {
					ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(10), style.Padding(6, 0, 0, 0)).Children(controls)
				}
			})
		})

		if bottomRight != nil {
			ui.Row().Style(
				style.Position(style.Absolute), style.Right(40), style.Bottom(36),
				style.Align(style.Center), style.Gap(12), style.ZIndex(6),
			).Children(bottomRight)
		}
	})
}

func (a *app) catalogHero(m catalogMedia, kicker string, showPoster bool, controls func()) {
	a.catalogFullBleedHero(m, kicker, 460, showPoster, nil, controls, nil)
}

func firstCatalogText(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// A mutation belongs to the page/component that created its controls, so a
// response cannot rebuild a route the user already left.
func catalogAction() (busy *ui.Signal[bool], notice *ui.Signal[string], run func(func(context.Context) error, func())) {
	busy, notice = ui.NewSignal(false), ui.NewSignal("")
	owner := ui.Current()
	var cancel context.CancelFunc
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	run = func(work func(context.Context) error, success func()) {
		if busy.Get() {
			return
		}
		busy.Set(true)
		notice.Set("")
		ctx, stop := context.WithCancel(context.Background())
		cancel = stop
		go func() {
			err := work(ctx)
			owner.Post(func() {
				if ctx.Err() != nil {
					return
				}
				stop()
				cancel = nil
				busy.Set(false)
				if err != nil {
					notice.Set(err.Error())
					return
				}
				if success != nil {
					success()
				}
			})
		}()
	}
	return
}

func catalogNotice(notice *ui.Signal[string]) {
	ui.Show(func() bool { return notice.Get() != "" }, func() {
		ui.Text(notice).Style(style.FontSize(12), style.TextColor(colDanger))
	})
}
