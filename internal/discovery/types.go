package discovery

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	ProviderCatalog = "catalog"
	ProviderAniList = "anilist"
	ProviderMDBList = "mdblist"
	ProviderTrakt   = "trakt"
)

func IsValidProvider(p string) bool {
	switch p {
	case ProviderAniList, ProviderMDBList, ProviderTrakt:
		return true
	default:
		return false
	}
}

func ProviderRequiresKey(p string) bool {
	return p != ProviderAniList
}

type Item struct {
	ID             string
	Kind           string
	Title          string
	Overview       string
	ReleaseYear    int32
	Rating         float64
	Genres         []string
	PosterURL      string
	BackdropURL    string
	ExternalIDs    map[string]string
	SourceProvider string
	SourceName     string
	LocalMediaID   *uuid.UUID
	HasLocalFile   bool
	Reason         string
}

type Shelf struct {
	ID       string
	Title    string
	Subtitle string
	Provider string
	Kind     string
	Items    []Item
}

type CalendarEntry struct {
	ID             string
	Kind           string
	Title          string
	EpisodeLabel   string
	AirDate        string
	AirTimestamp   *time.Time
	Overview       string
	Rating         float64
	PosterURL      string
	BackdropURL    string
	ExternalIDs    map[string]string
	SourceProvider string
	SourceName     string
	InLibrary      bool
	LocalMediaID   *uuid.UUID
	HasLocalFile   bool
}

type ProviderConfig struct {
	Provider    string
	Configured  bool
	Enabled     bool
	RequiresKey bool
	KeyPreview  string
	FromEnv     bool
	UpdatedAt   *time.Time
}

type TestResult struct {
	Ok      bool
	Status  string
	Message string
}

type ExploreOptions struct {
	Kind       string
	Provider   string
	Genre      string
	YearMin    int32
	YearMax    int32
	MinRating  float64
	Season     string
	SeasonYear int32
	Sort       string
}

type ResolvedCredit struct {
	Name          string
	Role          string
	CharacterName string
	Order         int32
}

type ResolvedSeason struct {
	SeasonNumber int32
	Title        string
	Overview     string
	PosterURL    string
	EpisodeCount int32
}

type ResolvedEpisode struct {
	Season   int32
	Episode  int32
	Title    string
	Overview string
	StillURL string
}

type ResolvedMetadata struct {
	Title         string
	OriginalTitle string
	Overview      string
	Tagline       string
	ContentRating string
	ReleaseYear   int32
	Rating        float64
	RuntimeSecs   int32
	Genres        []string
	Studios       []string
	Credits       []ResolvedCredit
	Seasons       []ResolvedSeason
	PosterURL     string
	BackdropURL   string
	ExternalIDs   map[string]string
	Episodes      []ResolvedEpisode
}

func canonicalItemKey(kind string, ext map[string]string, fallbackID string) string {
	if ext != nil {
		if id := strings.TrimSpace(ext["imdb"]); id != "" {
			return "imdb:" + id
		}
		if id := strings.TrimSpace(ext["tmdb"]); id != "" {
			return "tmdb:" + kind + ":" + id
		}
		if id := strings.TrimSpace(ext["anilist"]); id != "" {
			return "anilist:" + id
		}
	}
	return fallbackID
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
