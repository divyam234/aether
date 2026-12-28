package resolver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	gendb "github.com/divyam234/aether/gen/db"
	"github.com/divyam234/aether/internal/stream"
)

func TestNormalizeAndParseManifest(t *testing.T) {
	if got := NormalizeManifestURL("stremio://torrentio.strem.fun/manifest.json"); got != "https://torrentio.strem.fun/manifest.json" {
		t.Fatalf("unexpected normalize: %s", got)
	}
	if got := NormalizeManifestURL("https://torrentio.strem.fun/configure"); got != "https://torrentio.strem.fun/manifest.json" {
		t.Fatalf("unexpected configure normalize: %s", got)
	}
	raw := []byte(`{
		"id": "org.test.addon",
		"name": "Test Hub",
		"version": "2.0.0",
		"resources": ["catalog", {"name": "meta", "types": ["movie"]}, "stream", "subtitles"],
		"types": ["movie", "series"],
		"catalogs": [{"type": "movie", "id": "top", "name": "Top", "extra": [{"name": "genre", "options": ["Sci-Fi", "Drama"]}]}],
		"behaviorHints": {"configurable": true}
	}`)
	m, err := ParseManifest(raw, "stremio://example.test/manifest.json")
	if err != nil {
		t.Fatalf("ParseManifest: %v", err)
	}
	if !m.Configurable || m.ConfigureURL != "https://example.test/configure" {
		t.Fatalf("unexpected configure fields: %+v", m)
	}
	if len(m.Resources) != 4 || !manifestHasResource(m, "meta") || !manifestHasResource(m, "subtitles") {
		t.Fatalf("unexpected resources: %+v", m.Resources)
	}
	if len(m.Catalogs) != 1 || len(m.Catalogs[0].Genres) != 2 {
		t.Fatalf("unexpected catalogs: %+v", m.Catalogs)
	}
}

func TestCatalogMetaSubtitlesAndStreamProxy(t *testing.T) {
	manifestRaw := []byte(`{
		"id": "org.mock.stremio",
		"name": "Mock Stremio",
		"resources": ["catalog", "meta", "subtitles", "stream"],
		"types": ["movie", "series"],
		"catalogs": [{"type": "movie", "id": "top", "name": "Top Movies"}]
	}`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != "AETHER/1.0" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/manifest.json":
			_, _ = w.Write(manifestRaw)
		case strings.HasPrefix(r.URL.Path, "/catalog/movie/top"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"metas": []map[string]any{
					{"id": "tt0133093", "type": "movie", "name": "The Matrix", "releaseInfo": "1999", "imdbRating": "8.7", "genres": []string{"Sci-Fi"}},
				},
			})
		case r.URL.Path == "/meta/series/tt0903747.json":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"meta": map[string]any{
					"id": "tt0903747", "type": "series", "name": "Breaking Bad", "releaseInfo": "2008-2013", "imdbRating": "9.5",
					"videos": []map[string]any{
						{"id": "tt0903747:1:1", "title": "Pilot", "season": 1, "episode": 1},
					},
				},
			})
		case r.URL.Path == "/subtitles/movie/tt0133093.json":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"subtitles": []map[string]any{
					{"id": "s1", "url": "https://subs.example/en.srt", "lang": "eng"},
				},
			})
		case r.URL.Path == "/stream/movie/tt0133093.json":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"streams": []map[string]any{
					{
						"name":  "Addon 4K",
						"title": "Matrix 2160p HDR10.mkv",
						"url":   "https://cdn.example/matrix.mkv",
						"behaviorHints": map[string]any{
							"proxyHeaders": map[string]any{"request": map[string]string{"Referer": "https://ref.example"}},
						},
					},
					{
						"name":        "External",
						"title":       "Watch externally",
						"externalUrl": "https://ext.example/watch",
					},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	addon := gendb.Addon{
		ID:           uuid.New(),
		Name:         "Mock Stremio",
		ManifestUrl:  srv.URL + "/manifest.json",
		ManifestJson: manifestRaw,
		Priority:     10,
		Enabled:      true,
	}

	signer := stream.NewTokenSigner("secret")
	res := New(nil, 2*time.Second, 5*time.Minute).WithProxyAndDebrid(nil, signer)

	fetchedManifest, err := res.FetchManifest(context.Background(), srv.URL+"/manifest.json")
	if err != nil || fetchedManifest.ID != "org.mock.stremio" {
		t.Fatalf("FetchManifest: %+v %v", fetchedManifest, err)
	}

	catRes, err := res.BrowseAddonsCatalogs(context.Background(), []gendb.Addon{addon}, CatalogBrowseOptions{Kind: "movie"})
	if err != nil || len(catRes.Items) != 1 || catRes.Items[0].Title != "The Matrix" {
		t.Fatalf("BrowseAddonsCatalogs: %+v %v", catRes, err)
	}

	meta, err := res.FetchMetaFromAddons(context.Background(), []gendb.Addon{addon}, &addon.ID, "series", "tt0903747")
	if err != nil || meta.Title != "Breaking Bad" || len(meta.Videos) != 1 {
		t.Fatalf("FetchMetaFromAddons: %+v %v", meta, err)
	}

	subs := res.ResolveSubtitlesFromAddons(context.Background(), []gendb.Addon{addon}, "movie", "tt0133093")
	if len(subs) != 1 || !strings.HasPrefix(subs[0].URL, "/stream/sub-proxy/") {
		t.Fatalf("ResolveSubtitlesFromAddons: %+v", subs)
	}

	streams := res.QueryAddonsParallel(context.Background(), []gendb.Addon{addon}, "movie", "tt0133093")
	if len(streams) != 2 {
		t.Fatalf("expected 2 streams, got %+v", streams)
	}
	if !strings.HasPrefix(streams[0].URL, "/stream/proxy/") || streams[0].PlaybackMode != "direct_play" {
		t.Fatalf("expected signed proxy direct_play url, got %+v", streams[0])
	}
	if streams[1].PlaybackMode != "external" || streams[1].URL != "https://ext.example/watch" {
		t.Fatalf("expected external stream, got %+v", streams[1])
	}
}
