package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/divyam234/aether/gen/oas"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) managementLibraries() {
	managementMuted("Enter folders as seen by the server (for example, /media/movies), not folders on this desktop.")
	queryPanel(func() {
		libraries := managementLive(10*time.Second, func(ctx context.Context) (*oas.LibraryListResponse, error) {
			return expect[*oas.LibraryListResponse](a.client.ListLibraries(ctx))
		})
		m := a.newManagementAction()
		refresh := func() { ui.Refresh(libraries) }
		ui.Show(a.isAdmin, func() {
			a.managementLibraryForm(func() oas.Library { return oas.Library{Kind: "movies", AutoScan: true} }, refresh)
		}, func() { managementMuted("Only administrators can add, edit, or scan libraries.") })
		m.status()
		ui.Show(func() bool { return len(libraries.Get().Items) == 0 }, func() { managementMuted("No local libraries configured.") })
		ui.ForStore(func() []oas.Library { return libraries.Get().Items }, func(lib oas.Library) oas.UUID { return lib.ID }, func(row *ui.Store[oas.Library]) {
			managementCard("", func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(8)).Children(func() {
					ui.Text(func() string { return row.Get().Name }).Style(style.FontSize(16), style.FontWeight(style.Bold), style.TextColor(ink))
					aetherBadge(string(row.Peek().Kind), badgeNeutral)
				})
				ui.Text(func() string {
					lib := row.Get()
					return fmt.Sprintf("Auto scan: %s · Last scan: %s", managementState(lib.AutoScan), managementDate(lib.LastScannedAt.Value))
				}).Style(style.FontSize(12), style.TextColor(muted))
				ui.Text(func() string { return strings.Join(row.Get().Paths, "\n") }).Style(style.FontSize(12), style.TextColor(inkSecondary))
				ui.Show(a.isAdmin, func() {
					managementRow(func() {
						aetherButton(btnAccent, "Scan Now", iconRefresh, func() {
							if m.busy.Get() {
								return
							}
							id := row.Peek().ID
							managementEnqueue(m, func(ctx context.Context) (*oas.ScanTriggerResponse, error) {
								return expect[*oas.ScanTriggerResponse](a.client.TriggerLibraryScan(ctx, oas.TriggerLibraryScanParams{LibraryId: id}))
							}, "Library scan", refresh)
						})
						a.managementLibraryForm(row.Peek, refresh)
						managementConfirm("Delete Library", "Delete this library?", "Removes this library from Aether without deleting its media files.", m.busy, func() {
							id := row.Peek().ID
							managementMutation(m, func(ctx context.Context) (*oas.DeleteLibraryNoContent, error) {
								return expect[*oas.DeleteLibraryNoContent](a.client.DeleteLibrary(ctx, oas.DeleteLibraryParams{LibraryId: id}))
							}, "Library deleted", refresh)
						})
					})
				})
			})
		})
	})
}

func managementEnqueue(m *managementAction, fetch func(context.Context) (*oas.ScanTriggerResponse, error), label string, refresh func()) {
	managementRun(m, fetch, func(result *oas.ScanTriggerResponse) {
		m.view.Toast(fmt.Sprintf("%s: %s (job %d)", label, result.Status, result.JobId))
		refresh()
	})
}

func managementPaths(text string) []string {
	var paths []string
	for line := range strings.SplitSeq(text, "\n") {
		if path := strings.TrimSpace(line); path != "" {
			paths = append(paths, path)
		}
	}
	return paths
}

func (a *app) managementLibraryForm(current func() oas.Library, refresh func()) {
	label := "New Library"
	creating := current().ID == (oas.UUID{})
	if !creating {
		label = "Edit Library"
	}
	a.managementForm(label, label, func(m *managementAction, close func()) {
		lib := current()
		name := managementInput("Library name", lib.Name, false)
		var kind *ui.Signal[string]
		if creating {
			kind = managementChoice("Library kind", string(lib.Kind), []string{"movies", "series", "anime", "mixed"})
		} else {
			managementMuted("Library kind: " + string(lib.Kind))
		}
		paths := ui.NewSignal(strings.Join(lib.Paths, "\n"))
		ui.Column().Style(style.Width(style.Fill), style.Gap(5)).Children(func() {
			ui.Text("Server folders (one path per line)").Style(style.FontSize(11), style.FontWeight(style.Semibold), style.TextColor(muted))
			ui.TextArea(paths).Style(style.Height(90), style.Background(canvas), style.Radius(12), style.BorderWidth(1), style.BorderColor(line), style.TextColor(ink))
		})
		auto := ui.NewSignal(lib.AutoScan)
		ui.Checkbox(auto, "Auto-scan when folders change")
		managementSubmit(m, close, "Save Library", func() bool {
			return managementTrim(name) != "" && managementTrim(paths) != ""
		}, func() {
			value, folders, scan := managementTrim(name), managementPaths(paths.Get()), oas.NewOptBool(auto.Get())
			if creating {
				req := &oas.CreateLibraryRequest{Name: value, Kind: oas.LibraryKind(kind.Get()), Paths: folders, AutoScan: scan}
				managementMutation(m, func(ctx context.Context) (*oas.Library, error) {
					return expect[*oas.Library](a.client.CreateLibrary(ctx, req))
				}, "Library created", func() { close(); refresh() })
			} else {
				req := &oas.UpdateLibraryRequest{Name: oas.NewOptString(value), Paths: folders, AutoScan: scan}
				managementMutation(m, func(ctx context.Context) (*oas.Library, error) {
					return expect[*oas.Library](a.client.UpdateLibrary(ctx, req, oas.UpdateLibraryParams{LibraryId: lib.ID}))
				}, "Library saved", func() { close(); refresh() })
			}
		})
	})
}

func (a *app) managementDashboard() {
	managementCard("Server Resources", func() {
		queryPanel(func() {
			telemetry := managementLive(5*time.Second, func(ctx context.Context) (*oas.ServerTelemetry, error) {
				return expect[*oas.ServerTelemetry](a.client.GetServerTelemetry(ctx))
			})
			m := a.newManagementAction()
			refresh := func() { ui.Refresh(telemetry) }
			aetherButton(btnSurface, "Refresh Telemetry", iconRefresh, refresh)
			m.status()

			// Metric tiles matching ServerDashboardPage
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(12)).Children(func() {
				metric := func(label string, val func() string) {
					ui.Column().Style(
						style.Grow(1), style.MinWidth(160), style.Padding(14, 16), style.Gap(4),
						style.Radius(14), style.Background(canvas), style.BorderWidth(1), style.BorderColor(lineSubtle),
					).Children(func() {
						ui.Text(label).Style(style.FontSize(10), style.FontWeight(style.Bold), style.TextColor(inkSubtle), style.LetterSpacing(0.8))
						ui.Text(val).Style(style.FontSize(18), style.FontWeight(style.Bold), style.TextColor(ink))
					})
				}
				metric("CPU", func() string { return fmt.Sprintf("%.1f%%", telemetry.Get().CpuPercent) })
				metric("MEMORY", func() string {
					t := telemetry.Get()
					return fmt.Sprintf("%.1f%% (%s)", t.MemoryPercent, managementBytes(t.MemoryUsedBytes))
				})
				metric("ACTIVE STREAMS", func() string { return fmt.Sprintf("%d", len(telemetry.Get().ActiveStreams)) })
				metric("UPTIME", func() string { return (time.Duration(telemetry.Get().UptimeSeconds) * time.Second).String() })
			})

			ui.Text(func() string {
				t := telemetry.Get()
				return fmt.Sprintf("%d goroutines · Total RAM %s · Updated %s", t.Goroutines, managementBytes(t.MemoryTotalBytes), managementDate(t.Timestamp))
			}).Style(style.FontSize(11), style.TextColor(inkSubtle))

			section("Active Playback Sessions", func() {
				ui.Show(func() bool { return len(telemetry.Get().ActiveStreams) == 0 }, func() {
					managementMuted("No active streams right now.")
				})
				ui.ForStore(func() []oas.ActiveStream { return telemetry.Get().ActiveStreams }, func(stream oas.ActiveStream) string { return stream.StreamId }, func(row *ui.Store[oas.ActiveStream]) {
					managementCard("", func() {
						ui.Text(func() string { return row.Get().Title }).Style(style.FontSize(14), style.FontWeight(style.Bold), style.TextColor(ink))
						ui.Text(func() string {
							stream := row.Get()
							return fmt.Sprintf("%s · %s · %s served · Started %s", stream.PlaybackMode, stream.ClientIp, managementBytes(stream.BytesServed), managementDate(stream.StartedAt))
						}).Style(style.FontSize(12), style.TextColor(muted))
						ui.Show(a.isAdmin, func() {
							managementConfirm("Stop Stream", "Stop this stream?", "This ends the active playback session.", m.busy, func() {
								id := row.Peek().StreamId
								managementMutation(m, func(ctx context.Context) (*oas.StopActiveStreamNoContent, error) {
									return expect[*oas.StopActiveStreamNoContent](a.client.StopActiveStream(ctx, oas.StopActiveStreamParams{StreamId: id}))
								}, "Stream stopped", refresh)
							})
						})
					})
				})
			})
		})
	})

	managementCard("Background Jobs", func() {
		ui.Show(a.isAdmin, func() {
			queryPanel(func() {
				jobs := managementLive(5*time.Second, func(ctx context.Context) (*oas.ServerJobListResponse, error) {
					return expect[*oas.ServerJobListResponse](a.client.ListServerJobs(ctx, oas.ListServerJobsParams{}))
				})
				ui.Dynamic(func() {
					data := jobs.Get()
					managementMuted(fmt.Sprintf("%d active · %d pending", data.ActiveCount, data.PendingCount))
					if len(data.Items) == 0 {
						managementMuted("The queue is idle.")
					}
					for _, job := range data.Items[:min(15, len(data.Items))] {
						ui.Text(fmt.Sprintf("#%d %s · %s · %s · Attempt %d", job.ID, job.Kind, job.Queue, job.State, job.Attempt)).Style(style.FontSize(12), style.TextColor(inkSecondary))
					}
				})
			})
		}, func() { managementMuted("Administrators can view the job queue.") })
	})
	a.managementEvents()
}
