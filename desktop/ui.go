package main

import (
	"context"
	"strings"
	"time"

	"github.com/divyam234/aether/gen/oas"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	canvas        = s.RGB(0, 0, 0)
	surface       = s.RGB(8, 8, 11)
	ink           = s.RGB(255, 255, 255)
	muted         = s.RGB(143, 143, 143)
	line          = s.RGB(30, 30, 31)
	hoverSurface  = s.RGB(22, 22, 25)
	activeSurface = s.RGB(33, 33, 37)
)

func (a *app) theme() *ui.Theme {
	t := ui.DarkTheme()
	t.Background, t.Surface, t.SurfaceHover, t.SurfacePressed = canvas, surface, hoverSurface, activeSurface
	t.Border, t.Text, t.TextMuted, t.FontSize, t.Radius = line, ink, muted, 14, 12
	accent := a.appearanceAccent.Get()
	if p, ok := a.user.Get().ActiveProfile.Get(); ok && p.AccentColor != "" {
		accent = p.AccentColor
	}
	col, err := s.ParseHex(managementNativeAccent(accent))
	if err != nil {
		col = ink
	}
	t.Accent, t.AccentHover, t.AccentPressed, t.AccentText, t.Focus = col, col, col, canvas, col
	return t
}

func page(title, subtitle string, content func()) {
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(28), s.Gap(24), s.Align(s.Stretch)).Children(func() {
			if title != "" || subtitle != "" {
				ui.Column().Style(s.Gap(5)).Children(func() {
					if title != "" {
						ui.Text(title).Style(s.FontSize(32), s.FontWeight(s.Bold))
					}
					if subtitle != "" {
						ui.Text(subtitle).Style(s.TextColor(muted))
					}
				})
			}
			content()
		})
	})
}

func section(title string, content func()) {
	ui.Column().Style(s.Width(s.Fill), s.Align(s.Stretch), s.Gap(12)).Children(func() {
		if title != "" {
			ui.Text(title).Style(s.FontSize(20), s.FontWeight(s.Bold))
		}
		content()
	})
}

func queryPanel(content func()) {
	ui.Errored(func(err error, retry func()) {
		ui.Column().Style(s.Gap(10), s.Padding(16), s.Background(surface), s.Radius(12)).Children(func() {
			ui.Text(err.Error()).Style(s.TextColor(s.Palette.Danger))
			ui.Button("Try again").OnClick(retry)
		})
	}, func() { ui.Loading(func() { ui.Text("Loading…").Style(s.TextColor(muted)) }, content) })
}

type railLink struct {
	path, label, icon string
	preload           []string
}

var mainRail = []railLink{
	{"/", "Home", "⌂", []string{"/home", "/discover/explore"}},
	{"/discover", "Discover", "✧", []string{"/genres", "/discover/explore"}}, {"/library", "Library", "▦", nil},
	{"/calendar", "Calendar", "▤", []string{"/discover/calendar"}},
}
var secondaryRail = []railLink{{"/sources", "Add-ons & Sources", "▣", nil}, {"/settings", "Settings", "⚙", nil}}

func (a *app) rail(openPalette func()) {
	hovered := ui.NewSignal(false)
	expanded := func() bool { return a.railPinned.Get() || hovered.Get() }
	railMotion := ui.Animate(&ui.Transition{Width: true, Animation: ui.Animation{Duration: 320 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)}})
	ui.Column().Style(s.Width(func() float32 {
		if expanded() {
			return 232
		}
		return 68
	}), s.Shrink(0), s.Gap(10), s.Align(s.Stretch), s.Padding(10), s.Background(surface), s.Radius(22), s.BorderWidth(1), s.BorderColor(line), s.Overflow(s.Clip), s.Justify(s.SpaceBetween), railMotion).OnHover(hovered.Set).Children(func() {
		ui.Column().Style(s.Align(s.Stretch), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				a.railButton(railLink{"/", "A E T H E R", "A", nil}, expanded)
				ui.Show(expanded, func() {
					ui.Button(func() string {
						if a.railPinned.Get() {
							return "Unpin"
						}
						return "Pin"
					}).OnClick(func() { a.railPinned.Set(!a.railPinned.Peek()) })
				})
			})
			ui.Button(func() string {
				if expanded() {
					return "⌕    Search"
				}
				return "⌕"
			}).Label("Search").Tooltip("Search").OnClick(openPalette)
			for _, item := range mainRail {
				a.railButton(item, expanded)
			}
			ui.Row().Style(s.Height(1), s.Background(line))
			for _, item := range secondaryRail {
				a.railButton(item, expanded)
			}
		})
		ui.Column().Style(s.Align(s.Stretch), s.Gap(8)).Children(func() {
			a.railButton(railLink{"/server", "Server status", "●", []string{"/server/telemetry"}}, expanded)
			a.railButton(railLink{"/profiles", "Switch profile", "◉", []string{"/profiles"}}, expanded)
		})
	})
}

func (a *app) preload(ctx context.Context, keys []string) {
	for _, key := range keys {
		switch key {
		case "/home":
			_, _ = cached(ctx, a, key, func(ctx context.Context) (*oas.HomeHubResponse, error) {
				return expect[*oas.HomeHubResponse](a.client.GetHomeHub(ctx))
			})
		case "/genres":
			_, _ = cached(ctx, a, key, func(ctx context.Context) (*oas.GenreListResponse, error) {
				return expect[*oas.GenreListResponse](a.client.ListGenres(ctx))
			})
		case "/discover/explore":
			_, _ = cached(ctx, a, key, func(ctx context.Context) (*oas.DiscoveryExploreResponse, error) {
				return expect[*oas.DiscoveryExploreResponse](a.client.ExploreDiscovery(ctx, oas.ExploreDiscoveryParams{}))
			})
		case "/discover/calendar":
			_, _ = cached(ctx, a, key, func(ctx context.Context) (*oas.ReleaseCalendarResponse, error) {
				return expect[*oas.ReleaseCalendarResponse](a.client.GetReleaseCalendar(ctx, oas.GetReleaseCalendarParams{}))
			})
		case "/server/telemetry":
			_, _ = cached(ctx, a, key, func(ctx context.Context) (*oas.ServerTelemetry, error) {
				return expect[*oas.ServerTelemetry](a.client.GetServerTelemetry(ctx))
			})
		case "/profiles":
			_, _ = cached(ctx, a, key, func(ctx context.Context) (*oas.ProfileListResponse, error) {
				return expect[*oas.ProfileListResponse](a.client.ListProfiles(ctx))
			})
		}
	}
}

func (a *app) railButton(item railLink, expanded func() bool) {
	active := func() s.Color {
		p := a.router.Path()
		if p == item.path || (item.path != "/" && strings.HasPrefix(p, item.path+"/")) {
			return activeSurface
		}
		return surface
	}
	var cancel context.CancelFunc
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	ui.ButtonBase().Label(item.label).Tooltip(item.label).Style(s.Height(40), s.MinWidth(44), s.Radius(10), s.Background(active), s.Hover(s.Background(hoverSurface)), s.Pressed(s.Background(activeSurface))).OnClick(func() {
		if a.router.Path() != item.path {
			a.router.Push(item.path)
		}
	}).OnHover(func(in bool) {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		if !in || len(item.preload) == 0 {
			return
		}
		ctx, stop := context.WithTimeout(context.Background(), 4*time.Second)
		cancel = stop
		go a.preload(ctx, item.preload)
	}).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Width(44), s.Align(s.Center)).Children(func() { ui.Text(item.icon).Style(s.FontWeight(s.Bold), s.FontSize(17)) })
			ui.Show(expanded, func() { ui.Text(item.label).Style(s.FontSize(13)) })
		})
	})
}
