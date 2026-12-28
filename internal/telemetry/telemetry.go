package telemetry

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/mem"
)

type Event struct {
	Type      string    `json:"type"`
	Payload   any       `json:"payload"`
	Timestamp time.Time `json:"timestamp"`
}

type ActiveStream struct {
	StreamID     string    `json:"streamId"`
	MediaFileID  uuid.UUID `json:"mediaFileId"`
	Title        string    `json:"title"`
	ClientIP     string    `json:"clientIp"`
	PlaybackMode string    `json:"playbackMode"`
	BytesServed  int64     `json:"bytesServed"`
	StartedAt    time.Time `json:"startedAt"`
}

type Snapshot struct {
	CPUPercent       float64        `json:"cpuPercent"`
	MemoryUsedBytes  int64          `json:"memoryUsedBytes"`
	MemoryTotalBytes int64          `json:"memoryTotalBytes"`
	MemoryPercent    float64        `json:"memoryPercent"`
	Goroutines       int32          `json:"goroutines"`
	ActiveStreams    []ActiveStream `json:"activeStreams"`
	UptimeSeconds    int64          `json:"uptimeSeconds"`
	Timestamp        time.Time      `json:"timestamp"`
}

type activeStreamEntry struct {
	meta        ActiveStream
	bytesServed atomic.Int64
	cancel      context.CancelFunc
}

type Hub struct {
	startedAt time.Time

	mu          sync.RWMutex
	subscribers map[chan Event]struct{}

	streamMu sync.RWMutex
	streams  map[string]*activeStreamEntry
}

func NewHub() *Hub {
	return &Hub{
		startedAt:   time.Now().UTC(),
		subscribers: make(map[chan Event]struct{}),
		streams:     make(map[string]*activeStreamEntry),
	}
}

func (h *Hub) UptimeSeconds() int64 {
	return int64(time.Since(h.startedAt).Seconds())
}

func (h *Hub) Subscribe() (<-chan Event, func()) {
	ch := make(chan Event, 32)
	h.mu.Lock()
	h.subscribers[ch] = struct{}{}
	h.mu.Unlock()

	cancel := func() {
		h.mu.Lock()
		if _, ok := h.subscribers[ch]; ok {
			delete(h.subscribers, ch)
			close(ch)
		}
		h.mu.Unlock()
	}
	return ch, cancel
}

func (h *Hub) Publish(eventType string, payload any) {
	ev := Event{
		Type:      eventType,
		Payload:   payload,
		Timestamp: time.Now().UTC(),
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for ch := range h.subscribers {
		select {
		case ch <- ev:
		default:
			// Drop slow subscriber event instead of blocking publishers.
		}
	}
}

// Close terminates all active SSE subscribers and cancels active streams during graceful shutdown.
func (h *Hub) Close() {
	h.mu.Lock()
	for ch := range h.subscribers {
		delete(h.subscribers, ch)
		close(ch)
	}
	h.mu.Unlock()

	h.streamMu.Lock()
	cancels := make([]context.CancelFunc, 0, len(h.streams))
	for id, entry := range h.streams {
		if entry.cancel != nil {
			cancels = append(cancels, entry.cancel)
		}
		delete(h.streams, id)
	}
	h.streamMu.Unlock()

	for _, cancel := range cancels {
		cancel()
	}
}

func (h *Hub) RegisterStream(streamID string, mediaFileID uuid.UUID, title, clientIP, mode string) func(bytes int64) {
	return h.RegisterStreamWithCancel(streamID, mediaFileID, title, clientIP, mode, nil)
}

func (h *Hub) RegisterStreamWithCancel(streamID string, mediaFileID uuid.UUID, title, clientIP, mode string, cancel context.CancelFunc) func(bytes int64) {
	entry := &activeStreamEntry{
		meta: ActiveStream{
			StreamID:     streamID,
			MediaFileID:  mediaFileID,
			Title:        title,
			ClientIP:     clientIP,
			PlaybackMode: mode,
			StartedAt:    time.Now().UTC(),
		},
		cancel: cancel,
	}
	h.streamMu.Lock()
	h.streams[streamID] = entry
	h.streamMu.Unlock()

	return func(bytes int64) {
		if bytes > 0 {
			entry.bytesServed.Add(bytes)
		}
	}
}

func (h *Hub) StopStream(streamID string) bool {
	h.streamMu.Lock()
	entry, ok := h.streams[streamID]
	if ok {
		delete(h.streams, streamID)
	}
	h.streamMu.Unlock()
	if !ok {
		return false
	}
	if entry.cancel != nil {
		entry.cancel()
	}
	h.Publish("server.stream_stopped", map[string]string{"streamId": streamID})
	return true
}

func (h *Hub) UnregisterStream(streamID string) {
	h.streamMu.Lock()
	delete(h.streams, streamID)
	h.streamMu.Unlock()
}

func (h *Hub) ActiveStreams() []ActiveStream {
	h.streamMu.RLock()
	defer h.streamMu.RUnlock()
	out := make([]ActiveStream, 0, len(h.streams))
	for _, s := range h.streams {
		cp := s.meta
		cp.BytesServed = s.bytesServed.Load()
		out = append(out, cp)
	}
	return out
}

func (h *Hub) Collect(ctx context.Context) Snapshot {
	var cpuPct float64
	if pcts, err := cpu.PercentWithContext(ctx, 0, false); err == nil && len(pcts) > 0 {
		cpuPct = pcts[0]
	}
	var memUsed, memTotal int64
	var memPct float64
	if vm, err := mem.VirtualMemoryWithContext(ctx); err == nil && vm != nil {
		memUsed = int64(vm.Used)
		memTotal = int64(vm.Total)
		memPct = vm.UsedPercent
	}
	return Snapshot{
		CPUPercent:       cpuPct,
		MemoryUsedBytes:  memUsed,
		MemoryTotalBytes: memTotal,
		MemoryPercent:    memPct,
		Goroutines:       int32(runtime.NumGoroutine()),
		ActiveStreams:    h.ActiveStreams(),
		UptimeSeconds:    h.UptimeSeconds(),
		Timestamp:        time.Now().UTC(),
	}
}

// StartTelemetryLoop publishes live server telemetry snapshots on the configured interval.
func (h *Hub) StartTelemetryLoop(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 3 * time.Second
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				h.Publish("server.telemetry", h.Collect(ctx))
			}
		}
	}()
}

// ServeSSE serves a Server-Sent Events stream for real-time scan progress, library updates, and telemetry.
func (h *Hub) ServeSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	ch, cancel := h.Subscribe()
	defer cancel()

	// Send initial telemetry snapshot immediately upon connection.
	writeSSE(w, Event{
		Type:      "server.telemetry",
		Payload:   h.Collect(r.Context()),
		Timestamp: time.Now().UTC(),
	})
	flusher.Flush()

	keepalive := time.NewTicker(20 * time.Second)
	defer keepalive.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case ev, ok := <-ch:
			if !ok {
				return
			}
			writeSSE(w, ev)
			flusher.Flush()
		case <-keepalive.C:
			_, _ = fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

func writeSSE(w http.ResponseWriter, ev Event) {
	data, err := json.Marshal(ev)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Type, data)
}
