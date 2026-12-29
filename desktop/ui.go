package main

import (
	"context"
	"runtime"
	"strings"
	"time"

	"github.com/divyam234/aether/gen/oas"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) theme() *ui.Theme {
	t := ui.DarkTheme()
	t.Background, t.Surface, t.SurfaceHover, t.SurfacePressed = canvas, surface, surfaceHover, activeSurface
	t.Border, t.Text, t.TextMuted, t.FontSize, t.Radius = line, ink, muted, 13, 12
	col := a.activeAccentColor()
	t.Accent, t.AccentHover, t.AccentPressed, t.AccentText, t.Focus = col, col, col, onAccent, ink
	return t
}

func page(title, subtitle string, content func()) {
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Background(canvas)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(32, 40, 72, 40), s.Gap(24), s.Align(s.Stretch)).Children(func() {
			if title != "" || subtitle != "" {
				aetherPageHeader(title, subtitle, nil)
			}
			content()
		})
	})
}

func section(title string, content func()) {
	ui.Column().Style(s.Width(s.Fill), s.Align(s.Stretch), s.Gap(12)).Children(func() {
		if title != "" {
			ui.Text(title).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(ink), s.LetterSpacing(-0.2))
		}
		content()
	})
}

func queryPanel(content func()) {
	ui.Errored(func(err error, retry func()) {
		ui.Column().Style(
			s.Gap(12), s.Padding(20), s.Background(surface),
			s.BorderWidth(1), s.BorderColor(colDangerBorder), s.Radius(16), s.Align(s.Start),
		).Children(func() {
			ui.Text(err.Error()).Style(s.FontSize(12), s.TextColor(colDanger))
			aetherButton(btnSurface, "Try again", iconRefresh, retry)
		})
	}, func() {
		ui.Loading(func() {
			ui.Row().Style(s.Padding(16, 0), s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Width(8), s.Height(8), s.Radius(999), s.Background(inkSubtle))
				ui.Text("Loading…").Style(s.FontSize(12), s.TextColor(inkSubtle))
			})
		}, content)
	})
}

type railLink struct {
	path, label string
	icon        *ui.SVG
	preload     []string
}

var mainRail = []railLink{
	{"/", "Home", iconCompass, []string{"/home", "/discover/explore"}},
	{"/discover", "Discover", iconSparkles, []string{"/genres", "/discover/explore"}},
	{"/library", "Library", iconLibrary, nil},
	{"/calendar", "Calendar", iconCalendar, []string{"/discover/calendar"}},
}

var secondaryRail = []railLink{
	{"/sources", "Add-ons & Sources", iconServer, nil},
	{"/settings", "Settings", iconGear, nil},
}

func (a *app) rail(openPalette func()) {
	hovered := ui.NewSignal(false)
	expanded := func() bool { return a.railPinned.Get() || hovered.Get() }
	railMotion := ui.Animate(&ui.Transition{
		Width:     true,
		Animation: ui.Animation{Duration: 280 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)},
	})
	shortcutHint := "Ctrl K"
	if runtime.GOOS == "darwin" {
		shortcutHint = "⌘K"
	}

	ui.Column().Style(
		s.Position(s.Absolute), s.Left(14), s.Top(14), s.Bottom(14), s.ZIndex(30),
		s.Width(func() float32 {
			if expanded() {
				return 232
			}
			return 68
		}),
		s.Shrink(0), s.Gap(12), s.Align(s.Stretch), s.Padding(10),
		s.Background(surfaceRail), s.Radius(22),
		s.BorderWidth(1), s.BorderColor(line), s.Shadow(shadowRail),
		s.Overflow(s.Clip), s.Justify(s.SpaceBetween), railMotion,
	).OnHover(hovered.Set).Children(func() {
		// Top section: Logo + Pin + Search + Primary/Secondary Nav
		ui.Column().Style(s.Align(s.Stretch), s.Gap(10)).Children(func() {
			// Brand row
			ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween), s.Padding(4, 6, 2, 6)).Children(func() {
				ui.ButtonBase().Label("AETHER Home").Style(
					s.Gap(12), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Pressed(s.Scale(0.97)),
				).OnClick(func() {
					if a.router.Path() != "/" {
						a.router.Push("/")
					}
				}).Children(func() {
					ui.Column().Style(
						s.Width(28), s.Height(28), s.Radius(10), s.Shrink(0),
						s.Background(s.Palette.Accent), s.Align(s.Center), s.Justify(s.Center),
					).Children(func() {
						ui.Text("A").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(onAccent), s.SingleLine(true))
					})
					ui.Show(expanded, func() {
						ui.Text("AETHER").Style(s.FontSize(12), s.FontWeight(s.Bold), s.LetterSpacing(2.4), s.TextColor(ink), s.SingleLine(true))
					})
				})

				ui.Show(expanded, func() {
					ui.ButtonBase().Label("Toggle rail pin").Tooltip(func() string {
						if a.railPinned.Get() {
							return "Unpin rail"
						}
						return "Pin rail expanded"
					}).Style(
						s.Width(26), s.Height(26), s.Radius(8), s.Align(s.Center), s.Justify(s.Center),
						s.TextColor(inkSubtle), s.Cursor(s.CursorPointer),
						s.Hover(s.Background(surfaceHover), s.TextColor(ink)),
						s.Pressed(s.Scale(0.95)),
					).OnClick(func() {
						a.railPinned.Set(!a.railPinned.Peek())
					}).Children(func() {
						ui.Icon(func() *ui.SVG {
							if a.railPinned.Get() {
								return iconPinSlash
							}
							return iconPin
						}).Style(s.Width(14), s.Height(14))
					})
				})
			})

			// ⌘K Search pill button
			ui.ButtonBase().Label("Search").Tooltip("Search ("+shortcutHint+")").Style(
				s.Width(s.Fill), s.Height(36), s.Padding(0, 12), s.Radius(12),
				s.Background(canvas.Alpha(0.70)), s.BorderWidth(1), s.BorderColor(line),
				s.Align(s.Center), s.Justify(s.SpaceBetween), s.Cursor(s.CursorPointer),
				s.Hover(s.BorderColor(lineHover)), s.Pressed(s.Scale(0.98)),
			).OnClick(openPalette).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
					ui.Icon(iconSearch).Style(s.Width(15), s.Height(15), s.TextColor(muted), s.Shrink(0))
					ui.Show(expanded, func() {
						ui.Text("Search").Style(s.FontSize(12), s.TextColor(muted), s.SingleLine(true))
					})
				})
				ui.Show(expanded, func() {
					ui.Text(shortcutHint).Style(s.FontSize(10), s.TextColor(inkFaint), s.SingleLine(true))
				})
			})

			// Primary Nav
			ui.Column().Style(s.Align(s.Stretch), s.Gap(3)).Children(func() {
				for _, item := range mainRail {
					a.railButton(item, expanded)
				}
			})

			// Divider
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(line), s.Margin(2, 4))

			// Secondary Nav
			ui.Column().Style(s.Align(s.Stretch), s.Gap(3)).Children(func() {
				for _, item := range secondaryRail {
					a.railButton(item, expanded)
				}
			})
		})

		// Bottom section: Server Status + Profile Switcher
		ui.Column().Style(s.Align(s.Stretch), s.Gap(8)).Children(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(line))

			// Server Online status pill
			ui.ButtonBase().Label("Server status").Tooltip("Server Dashboard").Style(
				s.Width(s.Fill), s.Height(34), s.Padding(0, 12), s.Radius(12),
				s.Background(colSuccessSoft), s.BorderWidth(1), s.BorderColor(colSuccessBorder),
				s.Align(s.Center), s.Justify(s.Start), s.Gap(10), s.Cursor(s.CursorPointer),
				s.Hover(s.Opacity(0.9)), s.Pressed(s.Scale(0.98)),
			).OnClick(func() {
				if a.router.Path() != "/server" {
					a.router.Push("/server")
				}
			}).Children(func() {
				ui.Box().Style(s.Width(8), s.Height(8), s.Radius(999), s.Background(colSuccess), s.Shrink(0))
				ui.Show(expanded, func() {
					ui.Text("Server Online").Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(colSuccess), s.SingleLine(true))
				})
			})

			// Profile Switcher button
			ui.ButtonBase().Label("Switch profile").Tooltip("Switch Profile").Style(
				s.Width(s.Fill), s.Padding(6, 8), s.Radius(12),
				s.Background(s.Transparent), s.Align(s.Center), s.Justify(s.Start), s.Gap(10),
				s.Cursor(s.CursorPointer), s.Hover(s.Background(surfaceHover)), s.Pressed(s.Scale(0.98)),
			).OnClick(func() {
				if a.router.Path() != "/profiles" {
					a.router.Push("/profiles")
				}
			}).Children(func() {
				ui.Dynamic(func() {
					sess := a.user.Get()
					name := sess.User.Username
					accent := ""
					if p, ok := sess.ActiveProfile.Get(); ok {
						if p.Name != "" {
							name = p.Name
						}
						accent = p.AccentColor
					}
					if name == "" {
						name = "Profile"
					}
					aetherProfileAvatar(profileInitials(name), accent, 28)
					ui.Show(expanded, func() {
						ui.Column().Style(s.Gap(1), s.MinWidth(0)).Children(func() {
							ui.Text(name).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(ink), s.SingleLine(true), s.Ellipsis("…"))
							ui.Text("Switch Profile").Style(s.FontSize(10), s.TextColor(inkSubtle), s.SingleLine(true))
						})
					})
				})
			})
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
	isActive := func() bool {
		p := a.router.Path()
		if item.path == "/" {
			return p == "/"
		}
		return p == item.path || strings.HasPrefix(p, item.path+"/")
	}
	var cancel context.CancelFunc
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	ui.ButtonBase().Label(item.label).Tooltip(item.label).Style(
		s.Width(s.Fill), s.Height(38), s.Padding(0, 12), s.Radius(12),
		s.Align(s.Center), s.Justify(s.Start), s.Cursor(s.CursorPointer),
		s.Background(func() s.Color {
			if isActive() {
				return s.Palette.Accent
			}
			return s.Transparent
		}),
		s.When(isActive, s.Shadow(shadowAccentGlow)),
		s.Hover(s.Opacity(0.9)),
		s.Pressed(s.Scale(0.98)),
	).OnClick(func() {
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
		fg := func() s.Color {
			if isActive() {
				return onAccent
			}
			return muted
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(13)).Children(func() {
			ui.Icon(item.icon).Style(s.Width(16), s.Height(16), s.TextColor(fg), s.Shrink(0))
			ui.Show(expanded, func() {
				ui.Text(item.label).Style(
					s.FontSize(12),
					s.FontWeight(func() s.Weight {
						if isActive() {
							return s.Semibold
						}
						return s.Medium
					}),
					s.TextColor(fg), s.SingleLine(true),
				)
			})
		})
	})
}
