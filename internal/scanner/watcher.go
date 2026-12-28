package scanner

import (
	"context"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/google/uuid"
)

type ScanTriggerFunc func(ctx context.Context, libraryID uuid.UUID) error

// Watcher monitors configured library directories via fsnotify and triggers debounced scans.
type Watcher struct {
	watcher *fsnotify.Watcher
	trigger ScanTriggerFunc
	logger  *slog.Logger

	mu       sync.Mutex
	pathLibs map[string]uuid.UUID
	timers   map[uuid.UUID]*time.Timer
}

func NewWatcher(trigger ScanTriggerFunc, logger *slog.Logger) (*Watcher, error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Watcher{
		watcher:  w,
		trigger:  trigger,
		logger:   logger,
		pathLibs: make(map[string]uuid.UUID),
		timers:   make(map[uuid.UUID]*time.Timer),
	}, nil
}

func (w *Watcher) WatchLibrary(libraryID uuid.UUID, roots []string) error {
	for _, root := range roots {
		if _, err := os.Stat(root); err != nil {
			continue
		}
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return nil
			}
			if addErr := w.watcher.Add(p); addErr == nil {
				w.mu.Lock()
				w.pathLibs[p] = libraryID
				w.mu.Unlock()
			}
			return nil
		})
	}
	return nil
}

// UnwatchLibrary removes all fsnotify watches and pending debounce timers for a deleted or updated library.
func (w *Watcher) UnwatchLibrary(libraryID uuid.UUID) {
	w.mu.Lock()
	var toRemove []string
	for p, libID := range w.pathLibs {
		if libID == libraryID {
			toRemove = append(toRemove, p)
			delete(w.pathLibs, p)
		}
	}
	if t, ok := w.timers[libraryID]; ok {
		t.Stop()
		delete(w.timers, libraryID)
	}
	w.mu.Unlock()

	for _, p := range toRemove {
		_ = w.watcher.Remove(p)
	}
}

func (w *Watcher) stopAllTimers() {
	w.mu.Lock()
	for id, t := range w.timers {
		t.Stop()
		delete(w.timers, id)
	}
	w.mu.Unlock()
}

func (w *Watcher) Run(ctx context.Context) {
	defer w.watcher.Close()
	for {
		select {
		case <-ctx.Done():
			w.stopAllTimers()
			return
		case ev, ok := <-w.watcher.Events:
			if !ok {
				return
			}
			if ev.Op&(fsnotify.Create|fsnotify.Write|fsnotify.Remove|fsnotify.Rename) == 0 {
				continue
			}
			dir := filepath.Dir(ev.Name)
			w.mu.Lock()
			libID, found := w.pathLibs[dir]
			if !found {
				libID, found = w.pathLibs[ev.Name]
			}
			w.mu.Unlock()
			if !found {
				continue
			}
			if ev.Op&fsnotify.Create != 0 {
				if st, err := os.Stat(ev.Name); err == nil && st.IsDir() {
					_ = w.WatchLibrary(libID, []string{ev.Name})
				}
			}
			w.scheduleScan(ctx, libID)
		case err, ok := <-w.watcher.Errors:
			if !ok {
				return
			}
			w.logger.Warn("fsnotify watcher error", "err", err)
		}
	}
}

func (w *Watcher) scheduleScan(ctx context.Context, libraryID uuid.UUID) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if t, ok := w.timers[libraryID]; ok {
		t.Reset(1500 * time.Millisecond)
		return
	}
	w.timers[libraryID] = time.AfterFunc(1500*time.Millisecond, func() {
		w.mu.Lock()
		delete(w.timers, libraryID)
		w.mu.Unlock()
		if w.trigger != nil {
			if err := w.trigger(ctx, libraryID); err != nil {
				w.logger.Warn("debounced library scan failed", "library_id", libraryID, "err", err)
			}
		}
	})
}
