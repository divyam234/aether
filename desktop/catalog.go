package main

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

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
	ui.Text(text).Style(style.TextColor(muted), style.Padding(0, 0, 8, 0))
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
	ui.SelectNamed(value, values, func(v string) string { return labels[v] }).Label(label).Style(style.MinWidth(120), style.MaxWidth(250))
}

var catalogKinds = []catalogOption{{"", "All titles"}, {"movie", "Movies"}, {"series", "Series"}}
var catalogRatings = []catalogOption{{"", "Any rating"}, {"7", "★ 7.0+"}, {"8", "★ 8.0+"}}
var catalogSorts = []catalogOption{{"newest", "Recently added"}, {"rating", "Highest rated"}, {"year", "Release year"}, {"title", "Title A–Z"}}

func (m catalogMedia) meta() string {
	var parts []string
	if m.Kind == "movie" {
		parts = append(parts, "Movie")
	} else if m.Kind == "series" {
		parts = append(parts, "Series")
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
	if uri := a.assetURL(src); uri != "" {
		netimage.Image(uri, netimage.Options{Fit: ui.Cover, MaxSide: int(max(width, height) * 2), Placeholder: surface}).
			Label(title).Style(style.Width(width), style.Height(height), style.Radius(8), style.NoShrink(true))
		return
	}
	ui.Column().Style(style.Width(width), style.Height(height), style.NoShrink(true), style.Radius(8), style.Padding(12), style.Align(style.Center), style.Justify(style.Center), style.Background(surface)).Children(func() {
		ui.Text(title).Style(style.TextColor(muted), style.TextAlign(style.Center), style.MaxLines(3), style.Ellipsis("…"))
	})
}

func (a *app) catalogPoster(m catalogMedia, extra string) {
	const width = 138
	ui.Column().Style(style.Width(width), style.NoShrink(true), style.Gap(5)).Children(func() {
		content := func() {
			glow := style.Palette.Accent
			if color, err := style.ParseHex(m.AccentColor); err == nil {
				glow = color
			}
			ui.Box().Style(style.Width(width), style.Height(204), style.Radius(8), style.Dynamic(func() style.Attr {
				strength := float32(a.posterGlow.Get() / 100)
				return style.Shadow(style.BoxShadow{Y: 6, Blur: 16 * strength, Color: glow.Alpha(0.55 * strength)})
			})).Children(func() { a.catalogArt(m.PosterURL, m.Title, width, 204) })
			ui.Text(m.Title).Style(style.Width(style.Fill), style.FontWeight(style.Semibold), style.MaxLines(2), style.Ellipsis("…"))
		}
		if target := m.detailPath(); target != "" {
			ui.Button("").Label(m.Title).OnClick(func() { a.router.Push(target) }).Style(style.Direction(style.Vertical), style.Align(style.Start), style.Padding(0), style.Gap(5), style.BorderWidth(0), style.Width(width)).Children(content)
		} else {
			content()
		}
		ui.Text(m.meta()).Style(style.FontSize(11), style.TextColor(muted), style.MaxLines(1), style.Ellipsis("…"))
		if extra != "" {
			ui.Text(extra).Style(style.FontSize(11), style.TextColor(muted), style.MaxLines(2), style.Ellipsis("…"))
		}
		if m.detailPath() != "" {
			a.catalogQuickPlay(m)
		}
	})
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

func (a *app) catalogRail(title, subtitle, link string, draw func()) {
	scroll := ui.NewScrollState()
	ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(10)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(8)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
				ui.Text(title).Style(style.FontSize(20), style.FontWeight(style.Bold))
				if subtitle != "" {
					ui.Text(subtitle).Style(style.FontSize(12), style.TextColor(muted))
				}
			})
			if link != "" {
				ui.Button("See all").OnClick(func() { a.router.Push(link) })
			}
			ui.Button("‹").Label("Scroll left").Disabled(func() bool { return scroll.X() <= 0 }).OnClick(func() { scroll.ScrollTo(max(0, scroll.X()-450), 0) })
			ui.Button("›").Label("Scroll right").Disabled(func() bool { return scroll.X() >= scroll.MaxX() }).OnClick(func() { scroll.ScrollTo(min(scroll.MaxX(), scroll.X()+450), 0) })
		})
		ui.Row().TrackScroll(scroll).Style(style.Width(style.Fill), style.MinWidth(0), style.Overflow(style.ScrollX), style.Align(style.Start), style.Gap(14), style.Padding(0, 0, 12, 0)).Children(draw)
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

func (a *app) catalogHero(m catalogMedia, kicker string, showPoster bool, controls func()) {
	ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.MinHeight(330), style.Radius(16), style.Overflow(style.Clip), style.Background(surface), style.Justify(style.End)).Children(func() {
		if uri := a.assetURL(firstCatalogText(m.BackdropURL, m.PosterURL)); uri != "" {
			netimage.Image(uri, netimage.Options{Fit: ui.Cover, MaxSide: 1920, Placeholder: surface}).Style(style.Position(style.Absolute), style.Insets(0), style.Width(style.Fill), style.Height(style.Fill))
		}
		ui.Box().Style(style.Position(style.Absolute), style.Insets(0), style.Width(style.Fill), style.Height(style.Fill),
			ui.GradientFill(ui.LinearGradient{Angle: 90, From: style.RGBA(5, 6, 9, 0.95), To: style.RGBA(5, 6, 9, 0.24)}))
		ui.Box().Style(style.Position(style.Absolute), style.Insets(0), style.Width(style.Fill), style.Height(style.Fill),
			ui.GradientFill(ui.LinearGradient{Angle: 180, From: style.RGBA(5, 6, 9, 0.05), To: style.RGBA(5, 6, 9, 0.89)}))
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.End), style.Padding(24), style.Gap(20)).Children(func() {
			if showPoster && m.PosterURL != "" {
				a.catalogArt(m.PosterURL, m.Title, 126, 189)
			}
			ui.Column().Style(style.Grow(1), style.MinWidth(180), style.MaxWidth(660), style.Gap(10)).Children(func() {
				white := style.RGB(247, 247, 251)
				ui.Text(kicker).Style(style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(white))
				ui.Text(m.Title).Style(style.FontSize(34), style.FontWeight(style.Bold), style.TextColor(white))
				ui.Text(m.meta()).Style(style.TextColor(white))
				if m.Overview != "" {
					ui.Text(m.Overview).Style(style.TextColor(white), style.MaxLines(4), style.Ellipsis("…"))
				}
				catalogRow(controls)
			})
		})
	})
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
	ui.Show(func() bool { return notice.Get() != "" }, func() { ui.Text(notice).Style(style.TextColor(muted)) })
}
