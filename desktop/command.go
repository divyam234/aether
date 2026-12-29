package main

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/divyam234/aether/gen/oas"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"
	"github.com/google/uuid"
)

func (a *app) commandPalette() func() {
	pal := command.NewState()
	pal.Label = "Command palette"
	pal.Placeholder = "Search movies, series, or jump to any screen…"
	pal.EmptyText = "No matches"
	results := ui.NewAsync(func() string {
		if !pal.Open.Get() {
			return ""
		}
		return strings.TrimSpace(pal.Query.Get())
	}, func(ctx context.Context, q string) ([]oas.CatalogItem, error) {
		if len([]rune(q)) < 2 {
			return nil, nil
		}
		timer := time.NewTimer(180 * time.Millisecond)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
		}
		res, err := catalogQuery(ctx, a, q)
		if err != nil {
			return nil, nil
		}
		return res.Items, nil
	})
	items := func() []command.Item {
		out := []command.Item{
			{ID: "/", Title: "Home"}, {ID: "/discover", Title: "Discover"}, {ID: "/library", Title: "Library"},
			{ID: "/calendar", Title: "Calendar"}, {ID: "/search", Title: "Search"},
			{ID: "/sources", Title: "Add-ons & Sources"}, {ID: "/settings", Title: "Settings"},
		}
		q := strings.TrimSpace(pal.Query.Get())
		if len([]rune(q)) < 2 {
			return out
		}
		out = append(out, command.Item{ID: "/search?q=" + url.QueryEscape(q), Title: "Search for “" + q + "”", Keywords: q}, command.Item{ID: "/search?mode=vibe&q=" + url.QueryEscape(q), Title: "Search by Vibe AI", Keywords: q})
		if ui.IsPending(func() { results.Get() }) {
			return out
		}
		seen := map[string]bool{}
		for _, row := range results.Peek() {
			kind := "movie"
			if row.Kind == oas.MediaKindSeries {
				kind = "series"
			}
			var id string
			if local, ok := row.LocalMediaId.Get(); ok {
				id = uuid.UUID(local).String()
			}
			if tmdb, ok := row.ExternalIds.Tmdb.Get(); id == "" && ok {
				id = "tmdb:" + kind + ":" + tmdb
			}
			if id == "" {
				continue
			}
			target := "/" + kind + "/" + url.PathEscape(id)
			if !seen[target] {
				out = append(out, command.Item{ID: target, Title: row.Title, Detail: row.SourceAddonName, Keywords: q})
				seen[target] = true
			}
			if len(seen) == 5 {
				break
			}
		}
		return out
	}
	command.Palette(pal, items, func(id string) {
		if a.router.Location() != id {
			a.router.Push(id)
		}
	})
	return func() { pal.Open.Set(true) }
}
