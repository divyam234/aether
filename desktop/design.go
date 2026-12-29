package main

import (
	"math"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Exact OKLCH / alpha design tokens mirrored from web/src/styles/tokens.css.
var (
	canvas          = s.Oklch(0, 0, 0)
	surface         = s.Oklch(0.141, 0.005, 285.823)
	surfaceElevated = s.Oklch(0.165, 0.007, 285.8)
	surfaceGlass    = surfaceElevated.Alpha(0.85)
	surfaceRail     = surface.Alpha(0.92)
	surfaceHover    = s.RGBA(255, 255, 255, 0.06)
	activeSurface   = s.RGBA(255, 255, 255, 0.10)
	surfaceSubtle   = s.RGBA(255, 255, 255, 0.03)
	hoverSurface    = surfaceHover

	ink          = s.Oklch(1, 0, 0)
	inkSecondary = s.RGBA(255, 255, 255, 0.78)
	muted        = s.RGBA(255, 255, 255, 0.56)
	inkSubtle    = s.RGBA(255, 255, 255, 0.44)
	inkFaint     = s.RGBA(255, 255, 255, 0.32)
	onAccent     = s.Oklch(0, 0, 0)

	lineSubtle = s.RGBA(255, 255, 255, 0.06)
	line       = s.RGBA(255, 255, 255, 0.09)
	lineStrong = s.RGBA(255, 255, 255, 0.15)
	lineHover  = s.RGBA(255, 255, 255, 0.28)

	colSuccess       = s.Oklch(0.765, 0.177, 163.223)
	colSuccessSolid  = s.Oklch(0.696, 0.17, 162.48)
	colSuccessSoft   = colSuccessSolid.Alpha(0.15)
	colSuccessBorder = colSuccess.Alpha(0.30)

	colWarning       = s.Oklch(0.879, 0.169, 91.605)
	colWarningSolid  = s.Oklch(0.769, 0.188, 70.08)
	colWarningSoft   = colWarningSolid.Alpha(0.14)
	colWarningBorder = s.Oklch(0.828, 0.189, 84.429).Alpha(0.30)

	colDanger       = s.Oklch(0.81, 0.117, 11.638)
	colDangerSolid  = s.Oklch(0.645, 0.246, 16.439)
	colDangerSoft   = colDangerSolid.Alpha(0.15)
	colDangerHover  = colDangerSolid.Alpha(0.24)
	colDangerBorder = colDangerSolid.Alpha(0.32)

	colInfo       = s.Oklch(0.746, 0.16, 232.661)
	colInfoSolid  = s.Oklch(0.685, 0.169, 237.323)
	colInfoSoft   = colInfoSolid.Alpha(0.15)
	colInfoBorder = colInfo.Alpha(0.30)

	shadowSpecular = s.BoxShadow{
		Y: 1, Blur: 0, Color: s.RGBA(255, 255, 255, 0.07), Inset: true,
	}
	shadowSpecularStrong = s.BoxShadow{
		Y: 1, Blur: 0, Color: s.RGBA(255, 255, 255, 0.14), Inset: true,
	}
	shadowRail = s.BoxShadow{
		Y: 20, Blur: 50, Color: s.RGBA(0, 0, 0, 0.90),
	}
	shadowModal = s.BoxShadow{
		Y: 24, Blur: 80, Color: s.RGBA(0, 0, 0, 0.95),
	}
	shadowElevated = s.BoxShadow{
		Y: 20, Blur: 50, Color: s.RGBA(0, 0, 0, 0.85),
	}
	shadowAccentGlow = s.BoxShadow{
		Y: 0, Blur: 24, Color: s.RGBA(255, 255, 255, 0.16),
	}
	shadowAccentGlowHover = s.BoxShadow{
		Y: 0, Blur: 28, Color: s.RGBA(255, 255, 255, 0.24),
	}
	shadowCard = s.BoxShadow{
		Y: 12, Blur: 32, Color: s.RGBA(0, 0, 0, 0.65),
	}

	// Exact --ease-silky and duration tokens from web/src/styles/tokens.css
	easeSilky = ui.CubicBezier(.22, 1, .36, 1)
	animPress = ui.Animate(&ui.Transition{
		Colors: true, Opacity: true, Shadow: true, Pose: true,
		Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: easeSilky},
	})
	animUI = ui.Animate(&ui.Transition{
		Colors: true, Opacity: true, Radius: true, Shadow: true, Pose: true,
		Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: easeSilky},
	})
	animModal = ui.Animate(&ui.Transition{
		Opacity: true, Pose: true,
		Animation:    ui.Animation{Duration: 220 * time.Millisecond, Ease: easeSilky},
		ExitDuration: 160 * time.Millisecond, ExitEase: easeSilky,
	})
	animRail = ui.Animate(&ui.Transition{
		Width: true, Colors: true, Shadow: true,
		Animation: ui.Animation{Duration: 280 * time.Millisecond, Ease: easeSilky},
	})
)

type btnVariant uint8

const (
	btnAccent btnVariant = iota
	btnGlass
	btnSurface
	btnGhost
	btnDanger
	btnPill
)

func (a *app) activeAccentColor() s.Color {
	accent := a.appearanceAccent.Get()
	if p, ok := a.user.Get().ActiveProfile.Get(); ok && p.AccentColor != "" {
		accent = p.AccentColor
	}
	col, err := s.ParseHex(managementNativeAccent(accent))
	if err != nil {
		return ink
	}
	return col
}

// aetherButton renders a styled button matching web/src/components/ui/variants.ts buttonVariants.
func aetherButton(variant btnVariant, label string, icon *ui.SVG, onClick func(), extra ...s.Attr) ui.Element {
	var base []s.Attr
	var textCol s.Color
	switch variant {
	case btnAccent:
		textCol = onAccent
		base = []s.Attr{
			s.Radius(999), s.Padding(11, 24), s.Gap(8),
			s.Background(s.Palette.Accent), s.TextColor(onAccent),
			s.Shadow(shadowAccentGlow),
			s.Hover(s.Shadow(shadowAccentGlowHover), s.Opacity(0.95)),
			s.Pressed(s.Scale(0.97)),
			s.Cursor(s.CursorPointer), animPress,
		}
	case btnGlass:
		textCol = ink
		base = []s.Attr{
			s.Radius(999), s.Padding(11, 24), s.Gap(8),
			s.Background(surfaceGlass), s.BorderWidth(1), s.BorderColor(lineStrong),
			s.Shadow(shadowSpecular), s.TextColor(ink),
			s.Hover(s.BorderColor(lineHover), s.Background(surfaceElevated)),
			s.Pressed(s.Scale(0.97)),
			s.Cursor(s.CursorPointer), animPress,
		}
	case btnPill:
		textCol = inkSecondary
		base = []s.Attr{
			s.Radius(999), s.Padding(7, 14), s.Gap(6),
			s.Background(surface), s.BorderWidth(1), s.BorderColor(line),
			s.TextColor(inkSecondary),
			s.Hover(s.BorderColor(lineHover), s.TextColor(ink)),
			s.Pressed(s.Scale(0.97)),
			s.Cursor(s.CursorPointer), animPress,
		}
	case btnGhost:
		textCol = muted
		base = []s.Attr{
			s.Radius(12), s.Padding(8, 12), s.Gap(6),
			s.Background(s.Transparent), s.TextColor(muted),
			s.Hover(s.Background(surfaceHover), s.TextColor(ink)),
			s.Pressed(s.Scale(0.97)),
			s.Cursor(s.CursorPointer), animPress,
		}
	case btnDanger:
		textCol = colDanger
		base = []s.Attr{
			s.Radius(12), s.Padding(9, 16), s.Gap(6),
			s.Background(colDangerSoft), s.BorderWidth(1), s.BorderColor(colDangerBorder),
			s.TextColor(colDanger),
			s.Hover(s.Background(colDangerHover)),
			s.Pressed(s.Scale(0.97)),
			s.Cursor(s.CursorPointer), animPress,
		}
	default: // btnSurface
		textCol = inkSecondary
		base = []s.Attr{
			s.Radius(12), s.Padding(9, 16), s.Gap(6),
			s.Background(canvas), s.BorderWidth(1), s.BorderColor(lineStrong),
			s.TextColor(inkSecondary),
			s.Hover(s.BorderColor(lineHover), s.TextColor(ink)),
			s.Pressed(s.Scale(0.97)),
			s.Cursor(s.CursorPointer), animPress,
		}
	}
	base = append(base, extra...)
	return ui.ButtonBase().Label(label).Style(base...).OnClick(onClick).Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(s.Width(14), s.Height(14), s.TextColor(textCol))
		}
		if label != "" {
			weight := s.Semibold
			if variant == btnAccent {
				weight = s.Bold
			}
			ui.Text(label).Style(s.FontSize(12), s.FontWeight(weight), s.TextColor(textCol))
		}
	})
}

// aetherCircleIconButton renders the 32x32 circular arrow / glass icon button used on shelves and hero carousels.
func aetherCircleIconButton(icon *ui.SVG, label string, disabled func() bool, onClick func()) ui.Element {
	bg := surface
	border := line
	if disabled == nil {
		bg = surfaceElevated.Alpha(0.82)
		border = lineStrong
	}
	attrs := []s.Attr{
		s.Width(32), s.Height(32), s.Radius(999),
		s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
		s.TextColor(ink), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(surfaceHover), s.BorderColor(lineHover)),
		s.Pressed(s.Scale(0.95)), animPress,
	}
	if disabled != nil {
		attrs = append(attrs, s.When(disabled, s.Opacity(0.35), s.Cursor(s.CursorDefault)))
	}
	btn := ui.ButtonBase().Label(label).Tooltip(label).Style(attrs...).OnClick(onClick)
	if disabled != nil {
		btn.Disabled(disabled)
	}
	return btn.Children(func() {
		ui.Icon(icon).Style(s.Width(14), s.Height(14), s.TextColor(ink))
	})
}

type badgeTone uint8

const (
	badgeNeutral badgeTone = iota
	badgeGlass
	badgeCanvas
	badgeAccent
	badgeSuccess
	badgeWarning
	badgeDanger
)

func aetherBadge(text string, tone badgeTone, extra ...s.Attr) {
	var bg, border, fg s.Color
	switch tone {
	case badgeGlass:
		bg, border, fg = activeSurface, lineStrong, ink
	case badgeCanvas:
		bg, border, fg = canvas.Alpha(0.85), line, inkSecondary
	case badgeAccent:
		bg, border, fg = s.Palette.Accent, s.Transparent, onAccent
	case badgeSuccess:
		bg, border, fg = colSuccessSoft, colSuccessBorder, colSuccess
	case badgeWarning:
		bg, border, fg = colWarningSoft, colWarningBorder, colWarning
	case badgeDanger:
		bg, border, fg = colDangerSoft, colDangerBorder, colDanger
	default:
		bg, border, fg = surfaceHover, line, inkSecondary
	}
	rad := float32(999)
	padX := float32(10)
	attrs := []s.Attr{
		s.Padding(3, padX), s.Radius(rad),
		s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
		s.Align(s.Center), s.Shrink(0),
	}
	attrs = append(attrs, extra...)
	ui.Row().Style(attrs...).Children(func() {
		ui.Text(text).Style(s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(fg), s.SingleLine(true))
	})
}

func aetherFilterPill(label string, active func() bool, onClick func()) {
	ui.ButtonBase().Label(label).Style(
		s.Radius(999), s.Padding(6, 14), s.BorderWidth(1), s.Shrink(0),
		s.Cursor(s.CursorPointer), s.Pressed(s.Scale(0.97)),
		s.Background(func() s.Color {
			if active() {
				return s.Palette.Accent
			}
			return surface
		}),
		s.BorderColor(func() s.Color {
			if active() {
				return s.Transparent
			}
			return line
		}),
		s.Hover(s.BorderColor(lineHover)), animPress,
	).OnClick(onClick).Children(func() {
		ui.Text(label).Style(
			s.FontSize(12), s.FontWeight(s.Semibold), s.SingleLine(true),
			s.TextColor(func() s.Color {
				if active() {
					return onAccent
				}
				return muted
			}),
		)
	})
}

type segTab struct {
	key   string
	label string
	icon  *ui.SVG
}

func aetherSegmentedTabs(tabs []segTab, current *ui.Signal[string], fullWidth bool, bgColor s.Color) {
	rowAttrs := []s.Attr{
		s.Padding(4), s.Gap(4), s.Radius(14),
		s.Background(bgColor), s.BorderWidth(1), s.BorderColor(line),
		s.Align(s.Center),
	}
	if fullWidth {
		rowAttrs = append(rowAttrs, s.Width(s.Fill))
	}
	ui.Row().Style(rowAttrs...).Children(func() {
		for _, t := range tabs {
			tab := t
			btnAttrs := []s.Attr{
				s.Radius(10), s.Padding(7, 14), s.Gap(6),
				s.Cursor(s.CursorPointer), s.Pressed(s.Scale(0.98)),
				s.Background(func() s.Color {
					if current.Get() == tab.key {
						return s.Palette.Accent
					}
					return s.Transparent
				}),
				s.Hover(s.Opacity(0.9)),
			}
			if fullWidth {
				btnAttrs = append(btnAttrs, s.Grow(1))
			}
			ui.ButtonBase().Label(tab.label).Style(btnAttrs...).OnClick(func() {
				current.Set(tab.key)
			}).Children(func() {
				col := func() s.Color {
					if current.Get() == tab.key {
						return onAccent
					}
					return muted
				}
				if tab.icon != nil {
					ui.Icon(tab.icon).Style(s.Width(13), s.Height(13), s.TextColor(col))
				}
				if tab.label != "" {
					ui.Text(tab.label).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(col), s.SingleLine(true))
				}
			})
		}
	})
}

func aetherCard(content func(), extra ...s.Attr) {
	attrs := []s.Attr{
		s.Width(s.Fill), s.Background(surface),
		s.BorderWidth(1), s.BorderColor(line),
		s.Radius(18), s.Padding(20), s.Gap(14),
		s.Shadow(shadowSpecular),
		s.Align(s.Stretch), animUI,
	}
	attrs = append(attrs, extra...)
	ui.Column().Style(attrs...).Children(content)
}

func aetherPageHeader(title, subtitle string, actions func()) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(12)).Children(func() {
		ui.Column().Style(s.Gap(3), s.MinWidth(0)).Children(func() {
			ui.Text(title).Style(s.FontSize(24), s.FontWeight(s.Bold), s.TextColor(ink), s.LetterSpacing(-0.4))
			if subtitle != "" {
				ui.Text(subtitle).Style(s.FontSize(12), s.TextColor(inkSubtle))
			}
		})
		if actions != nil {
			ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(8)).Children(actions)
		}
	})
}

func aetherProfileAvatar(initials string, accentHex string, size float32) {
	bg := ink
	if c, err := s.ParseHex(managementNativeAccent(accentHex)); err == nil {
		bg = c
	}
	ui.Column().Style(
		s.Width(size), s.Height(size), s.Radius(999), s.Shrink(0),
		s.Background(bg), s.Align(s.Center), s.Justify(s.Center),
	).Children(func() {
		ui.Text(initials).Style(s.FontSize(size*0.38), s.FontWeight(s.Bold), s.TextColor(onAccent), s.SingleLine(true))
	})
}

func profileInitials(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "AE"
	}
	parts := strings.Fields(name)
	var b strings.Builder
	for _, p := range parts {
		for _, r := range p {
			b.WriteRune(r)
			break
		}
		if b.Len() >= 2 {
			break
		}
	}
	return strings.ToUpper(b.String())
}

// pageFullBleed renders a scrollable route container with zero outer padding so hero sections bleed edge-to-edge.
func pageFullBleed(content func()) {
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Background(canvas)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Stretch), s.Padding(0, 0, 72, 0)).Children(content)
	})
}

// aetherLiveDot mirrors CSS @keyframes aether-live-pulse (2.2s ease-in-out infinite).
func aetherLiveDot(color s.Color) {
	phase := ui.Loop(2200*time.Millisecond, ui.Linear)
	ui.Box().Style(
		s.Width(8), s.Height(8), s.Radius(999), s.Background(color), s.Shrink(0),
		s.Opacity(func() float32 {
			t := float64(phase.Get())
			return float32(0.725 + 0.275*math.Cos(t*2*math.Pi))
		}),
	)
}

// aetherSkeleton mirrors CSS .aether-skeleton (1.8s breathe animation).
func aetherSkeleton(width, height, radius float32) {
	phase := ui.Loop(1800*time.Millisecond, ui.Linear)
	ui.Box().Style(
		s.Width(width), s.Height(height), s.Radius(radius), s.Shrink(0),
		s.Background(func() s.Color {
			t := float64(phase.Get())
			alpha := float32(0.0525 - 0.0175*math.Cos(t*2*math.Pi))
			return s.RGBA(255, 255, 255, alpha)
		}),
	)
}
