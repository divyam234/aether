package main

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The event stream is a separate streaming endpoint, not part of the JSON API.
type managementEvent struct {
	Type      string
	Timestamp time.Time
	Payload   json.RawMessage
}

type managementMetric struct {
	CPU, Memory float64
	Streams     int
}

func (a *app) managementEvents() {
	view := ui.Current()
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	connected := ui.NewSignal(false)
	history := ui.NewSignal([60]managementMetric{})
	sampleCount := ui.NewSignal(0)
	logs := ui.NewSignal([12]string{})
	onEvent := func(event managementEvent) {
		if event.Type == "server.telemetry" {
			var sample struct {
				CPUPercent, MemoryPercent float64
				ActiveStreams             []json.RawMessage
			}
			if json.Unmarshal(event.Payload, &sample) != nil {
				return
			}
			series := history.Peek()
			copy(series[:], series[1:])
			series[len(series)-1] = managementMetric{sample.CPUPercent, sample.MemoryPercent, len(sample.ActiveStreams)}
			history.Set(series)
			sampleCount.Set(min(sampleCount.Peek()+1, len(series)))
			return
		}
		var fields struct{ Title, Message, Status, StreamID string }
		_ = json.Unmarshal(event.Payload, &fields)
		var label string
		switch event.Type {
		case "library.item_ready":
			label = "Library item ready: " + fields.Title
		case "library.scan_progress":
			label = "Library scan: " + fields.Message
			if fields.Message == "" {
				label = "Library scan: " + fields.Status
			}
		case "catalog.synced":
			label = "Discovery catalog synchronized"
		case "server.stream_stopped":
			label = "Playback session stopped: " + fields.StreamID
		default:
			return
		}
		recent := logs.Peek()
		copy(recent[1:], recent[:len(recent)-1])
		recent[0] = event.Timestamp.Local().Format("15:04:05") + " · " + label
		logs.Set(recent)
	}
	go func() {
		post := func(fn func()) {
			view.Post(func() {
				if ctx.Err() == nil {
					fn()
				}
			})
		}
		client := *a.http
		client.Timeout = 0 // The route context owns the long-lived response body.
		for ctx.Err() == nil {
			a.managementReadEvents(ctx, &client, func() { post(func() { connected.Set(true) }) }, func(event managementEvent) {
				post(func() { onEvent(event) })
			})
			post(func() { connected.Set(false) })
			timer := time.NewTimer(3 * time.Second)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
	}()
	section("Live Server Events", func() {
		ui.Text(func() string {
			if connected.Get() {
				return "SSE live"
			}
			return "Connecting to event stream…"
		}).Style(style.TextColor(muted))
		ui.Show(func() bool { return sampleCount.Get() > 0 }, func() {
			managementSparkline("CPU usage history", history, sampleCount, style.Hex("#22bce3"), func(p managementMetric) float64 { return p.CPU }, 100)
			managementSparkline("Memory usage history", history, sampleCount, style.Hex("#18b27b"), func(p managementMetric) float64 { return p.Memory }, 100)
			managementSparkline("Active stream count history", history, sampleCount, style.Hex("#dfa028"), func(p managementMetric) float64 { return float64(p.Streams) }, 4)
		})
		ui.Dynamic(func() {
			recent := logs.Get()
			if recent[0] == "" {
				managementMuted("No library, catalog, or playback events received yet.")
			}
			for _, entry := range recent {
				if entry != "" {
					ui.Text(entry)
				}
			}
		})
	})
}

func (a *app) managementReadEvents(ctx context.Context, client *http.Client, connected func(), receive func(managementEvent)) {
	// Reopen periodically to pick up refreshed credentials even if the server
	// keeps the previous authenticated connection alive.
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	creds, _ := a.credentials()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.assetURL("/stream/events"), nil)
	if err != nil {
		return
	}
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", "Bearer "+creds.AccessToken)
	connectTimeout := time.AfterFunc(15*time.Second, cancel)
	res, err := client.Do(req)
	connectTimeout.Stop()
	if err != nil {
		return
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		return
	}
	connected()
	scanner := bufio.NewScanner(res.Body)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) < 6 || string(line[:6]) != "data: " {
			continue
		}
		var event managementEvent
		if json.Unmarshal(line[6:], &event) == nil {
			receive(event)
		}
	}
}

func managementSparkline(label string, history *ui.Signal[[60]managementMetric], count *ui.Signal[int], color style.Color, value func(managementMetric) float64, floor float64) {
	managementMuted(label)
	graph := ui.Box().Style(style.Height(36), style.Width(style.Fill), style.Background(surface), style.Radius(6)).Label(label)
	graph.Draw(func(p *ui.Painter, r ui.Rect) {
		all, n := history.Peek(), count.Peek()
		if n < 2 {
			return
		}
		values := all[len(all)-n:]
		ceiling := floor
		for _, sample := range values {
			ceiling = max(ceiling, value(sample))
		}
		dx := max(r.W-8, 0) / float32(n-1)
		y := func(sample managementMetric) float32 {
			return r.Y + 4 + max(r.H-8, 0)*(1-float32(max(0, value(sample))/ceiling))
		}
		for i := 1; i < n; i++ {
			x := r.X + 4 + float32(i)*dx
			p.Line(x-dx, y(values[i-1]), x, y(values[i]), 1.5, color)
		}
	})
	ui.Effect(func() { history.Get(); count.Get(); graph.Repaint() })
}
