package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) managementRoute(r *ui.Route) bool {
	switch r.Path() {
	case "/profiles":
		r.KeepAlive(false)
		a.managementProfiles()
	case "/settings":
		r.KeepAlive(false)
		a.managementSettings(false)
	case "/server":
		r.KeepAlive(false)
		a.managementSettings(true)
	case "/sources":
		r.KeepAlive(false)
		a.managementSources(false)
	case "/library-mgmt":
		r.KeepAlive(false)
		a.managementSources(true)
	default:
		return false
	}
	return true
}

// Each action belongs to a mounted page or dialog. Closing it cancels any
// outstanding work and prevents a late completion from changing the next page.
type managementAction struct {
	a    *app
	view *ui.Context
	ctx  context.Context
	busy *ui.Signal[bool]
	err  *ui.Signal[string]
}

func (a *app) newManagementAction() *managementAction {
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	return &managementAction{a: a, view: ui.Current(), ctx: ctx, busy: ui.NewSignal(false), err: ui.NewSignal("")}
}

func managementRun[T any](m *managementAction, fetch func(context.Context) (T, error), done func(T)) {
	if m.busy.Get() {
		return
	}
	m.busy.Set(true)
	m.err.Set("")
	go func() {
		value, err := fetch(m.ctx)
		if err == nil {
			m.a.invalidate()
		}
		m.view.Post(func() {
			if m.ctx.Err() != nil {
				return
			}
			m.busy.Set(false)
			if err != nil {
				m.err.Set(err.Error())
				return
			}
			done(value)
		})
	}()
}

func managementMutation[T any](m *managementAction, fetch func(context.Context) (T, error), message string, refresh func()) {
	managementRun(m, fetch, func(T) {
		m.view.Toast(message)
		if refresh != nil {
			refresh()
		}
	})
}

func (m *managementAction) status() {
	ui.Show(m.busy, func() { managementMuted("Working…") })
	ui.Show(func() bool { return m.err.Get() != "" }, func() {
		ui.Text(m.err).Style(style.FontSize(12), style.TextColor(colDanger))
	})
}

func managementConfirm(label, title, detail string, disabled *ui.Signal[bool], fn func()) {
	open := ui.NewSignal(false)
	aetherButton(btnDanger, label, nil, func() {
		if disabled != nil && disabled.Get() {
			return
		}
		open.Set(true)
	})
	ui.Dialog(open, func(panel ui.Element) {
		panel.Label(title).Style(
			style.Radius(20), style.Background(surface), style.BorderWidth(1), style.BorderColor(lineStrong),
		).Children(func() {
			ui.Column().Style(style.Width(400), style.Gap(12), style.Padding(24)).Children(func() {
				ui.Text(title).Style(style.FontSize(18), style.FontWeight(style.Bold), style.TextColor(ink))
				managementMuted(detail)
				managementRow(func() {
					aetherButton(btnGhost, "Cancel", nil, func() { open.Set(false) })
					aetherButton(btnDanger, label, nil, func() { open.Set(false); fn() })
				})
			})
		})
	})
}

func (a *app) managementForm(label, title string, form func(*managementAction, func())) {
	open := ui.NewSignal(false)
	aetherButton(btnSurface, label, nil, func() { open.Set(true) })
	ui.Dialog(open, func(panel ui.Element) {
		size := ui.Current().Size()
		panel.Label(title).Style(
			style.Radius(20), style.Background(surface), style.BorderWidth(1), style.BorderColor(lineStrong),
		).Children(func() {
			ui.ScrollView().ScrollbarAxes(false, true).Style(style.MaxHeight(func() float32 { return max(120, min(570, size.Get().Height-64)) })).Children(func() {
				ui.Column().Style(style.Width(420), style.Gap(12), style.Padding(24)).Children(func() {
					m := a.newManagementAction()
					ui.Text(title).Style(style.FontSize(19), style.FontWeight(style.Bold), style.TextColor(ink))
					m.status()
					form(m, func() { open.Set(false) })
				})
			})
		})
	})
}

func managementSubmit(m *managementAction, close func(), label string, valid func() bool, save func()) {
	managementRow(func() {
		aetherButton(btnGhost, "Cancel", nil, close)
		aetherButton(btnAccent, label, nil, func() {
			if m.busy.Get() || !valid() {
				return
			}
			save()
		})
	})
}

func managementRow(fn func()) {
	ui.Row().Style(style.Gap(8), style.Wrap(true), style.Align(style.Center)).Children(fn)
}

func managementCard(title string, body func()) {
	ui.Column().Style(
		style.Width(style.Fill), style.Padding(18, 20), style.Gap(10), style.Align(style.Stretch),
		style.Background(surface), style.Radius(18), style.BorderWidth(1), style.BorderColor(line),
	).Children(func() {
		if title != "" {
			ui.Text(title).Style(style.FontSize(15), style.FontWeight(style.Bold), style.TextColor(ink))
		}
		body()
	})
}

func managementMuted(text string) {
	ui.Text(text).Style(style.FontSize(12), style.TextColor(muted))
}

func managementInput(label, initial string, secret bool) *ui.Signal[string] {
	value := ui.NewSignal(initial)
	ui.Column().Style(style.Width(style.Fill), style.Gap(5)).Children(func() {
		ui.Text(label).Style(style.FontSize(11), style.FontWeight(style.Semibold), style.TextColor(muted))
		ui.TextInput(value).Password(secret).Label(label).Style(
			style.Width(style.Fill), style.Height(38), style.Radius(12), style.Padding(0, 12),
			style.Background(canvas), style.BorderWidth(1), style.BorderColor(line),
			style.TextColor(ink), style.FontSize(13),
		)
	})
	return value
}

func managementChoice(label, initial string, options []string) *ui.Signal[string] {
	value := ui.NewSignal(initial)
	ui.Column().Style(style.Width(style.Fill), style.Gap(5)).Children(func() {
		ui.Text(label).Style(style.FontSize(11), style.FontWeight(style.Semibold), style.TextColor(muted))
		ui.Select(value, options).Label(label).Style(
			style.Width(style.Fill), style.Radius(12),
			style.Background(canvas), style.BorderWidth(1), style.BorderColor(line),
			style.TextColor(ink), style.FontSize(13),
		)
	})
	return value
}

func managementQuery[T any](fetch func(context.Context) (T, error)) *ui.Async[T] {
	return ui.NewAsync[int](nil, func(ctx context.Context, _ int) (T, error) { return fetch(ctx) })
}

func managementCached[T any](a *app, key string, fetch func(context.Context) (T, error)) *ui.Async[T] {
	return managementQuery(func(ctx context.Context) (T, error) {
		return cached(ctx, a, key, fetch)
	})
}

func managementLive[T any](interval time.Duration, fetch func(context.Context) (T, error)) *ui.Async[T] {
	data := managementQuery(fetch)
	view := ui.Current()
	var tick func()
	var cancel func()
	tick = func() {
		ui.RefreshCoalesced(data)
		cancel = view.After(interval, tick)
	}
	cancel = view.After(interval, tick)
	ui.OnCleanup(func() { cancel() })
	return data
}

func managementState(on bool) string {
	if on {
		return "Enabled"
	}
	return "Disabled"
}

func managementToggleLabel(on bool) string {
	if on {
		return "Disable"
	}
	return "Enable"
}

func managementDate(at time.Time) string {
	if at.IsZero() {
		return "Never"
	}
	return at.Local().Format("Jan 2, 2006 15:04")
}

func managementBytes(bytes int64) string {
	units := []string{"B", "KiB", "MiB", "GiB", "TiB"}
	value, i := float64(bytes), 0
	for value >= 1024 && i < len(units)-1 {
		value /= 1024
		i++
	}
	return fmt.Sprintf("%.1f %s", value, units[i])
}

func managementTrim(value *ui.Signal[string]) string { return strings.TrimSpace(value.Get()) }
