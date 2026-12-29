package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo/ui"
)

type preferences struct {
	RailPinned, SpatialFocus                   bool
	Accent                                     string
	SubtitleSize, SubtitleBackdrop, PosterGlow float64
}

func settingsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "aether-desktop", "preferences.json")
}

func loadPreferences(path string) preferences {
	p := preferences{SubtitleSize: 18, SubtitleBackdrop: 60, PosterGlow: 50}
	if path == "" {
		return p
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return p
	}
	next := p
	if json.Unmarshal(b, &next) != nil {
		return p
	}
	next.SubtitleSize = min(32, max(12, next.SubtitleSize))
	next.SubtitleBackdrop = min(100, max(0, next.SubtitleBackdrop))
	next.PosterGlow = min(100, max(0, next.PosterGlow))
	return next
}

func savePreferences(path string, p preferences) error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "preferences-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.Write(b)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func (a *app) bindPreferences() {
	if a.preferencePath == "" {
		return
	}
	c := ui.Current()
	read := func() preferences {
		return preferences{a.railPinned.Get(), a.spatialFocus.Get(), a.appearanceAccent.Get(), a.subtitleSize.Get(), a.subtitleBackdrop.Get(), a.posterGlow.Get()}
	}
	last := ui.Untrack(read)
	var cancel func()
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	ui.Effect(func() {
		p := read()
		if p == last {
			return
		}
		last = p
		if cancel != nil {
			cancel()
		}
		cancel = c.After(200*time.Millisecond, func() {
			if err := savePreferences(a.preferencePath, p); err != nil {
				log.Printf("saving desktop preferences: %v", err)
			}
		})
	})
}
