package main

import (
	"testing"
	"time"

	"github.com/divyam234/aether/gen/oas"
	"github.com/google/uuid"
)

func TestCatalogWatchlistUsesStoredCatalogReference(t *testing.T) {
	const ref = "tmdb:movie:603"
	virtual := oas.MediaItem{
		ID:          oas.UUID(uuid.NewSHA1(uuid.NameSpaceURL, []byte(ref))),
		Kind:        oas.MediaKind("movie"),
		ExternalIds: oas.ExternalIds{Tmdb: oas.NewOptString("603")},
	}
	local := virtual
	local.ID = oas.UUID(uuid.MustParse("018f780b-d090-751b-8900-6c8fe816776c"))
	view := catalogFromMedia(local)
	if got := view.mediaID(); got != uuid.UUID(local.ID).String() {
		t.Fatalf("local title opened using %q instead of its library ID", got)
	}
	if got := catalogMembershipID([]oas.MediaItem{virtual}, view.mediaID(), view); got != ref {
		t.Fatalf("removing the catalog counterpart would use %q, want %q", got, ref)
	}
}

func TestCatalogHeroEpisodePrefersMostRecentlyResumedEpisode(t *testing.T) {
	older := time.Unix(100, 0).UTC()
	newer := older.Add(time.Minute)
	seasons := []oas.Season{
		{Episodes: []oas.Episode{{EpisodeNumber: 1, Title: "Earlier season", Progress: oas.NewOptPlaybackProgress(oas.PlaybackProgress{PositionSeconds: 30, UpdatedAt: newer})}}},
		{Episodes: []oas.Episode{{EpisodeNumber: 1, Title: "Completed", Progress: oas.NewOptPlaybackProgress(oas.PlaybackProgress{Completed: true})}, {EpisodeNumber: 2, Title: "Older resume", Progress: oas.NewOptPlaybackProgress(oas.PlaybackProgress{PositionSeconds: 45, UpdatedAt: older})}}},
	}
	if episode, ok := catalogHeroEpisode(seasons); !ok || episode.Title != "Earlier season" {
		t.Fatalf("quick play selected %q instead of the most recently resumed episode", episode.Title)
	}
	seasons[0].Episodes[0].Progress = oas.OptPlaybackProgress{}
	seasons[1].Episodes[1].Progress = oas.OptPlaybackProgress{}
	if episode, ok := catalogHeroEpisode(seasons); !ok || episode.Title != "Older resume" {
		t.Fatalf("quick play selected %q instead of the episode after the last completed one", episode.Title)
	}
}
