package scanner

import (
	"context"
	"strings"

	"github.com/divyam234/aether/internal/catalogsync"
)

type MetadataMatch struct {
	Title         string
	OriginalTitle string
	Overview      string
	ReleaseYear   int
	Rating        float64
	RuntimeSecs   int
	Genres        []string
	ExternalIDs   map[string]string
	PosterURL     string
	BackdropURL   string
	Tagline       string
	ContentRating string
	Studios       []string
	Credits       []NFOCredit
}

type MetadataProvider interface {
	Match(ctx context.Context, kind, title string, year int) (*MetadataMatch, error)
}

type MetadataByIDProvider interface {
	FetchByTMDBID(ctx context.Context, kind, tmdbID string) (*MetadataMatch, error)
}

// CatalogMetadataProvider resolves movie/series metadata locally from Postgres catalog_items
// synced via aether-catalog (zero external TMDB API calls).
type CatalogMetadataProvider struct {
	syncer *catalogsync.Syncer
}

func NewCatalogMetadataProvider(syncer *catalogsync.Syncer) *CatalogMetadataProvider {
	return &CatalogMetadataProvider{syncer: syncer}
}

func (p *CatalogMetadataProvider) Match(ctx context.Context, kind, title string, year int) (*MetadataMatch, error) {
	if p == nil || p.syncer == nil {
		return offlineFallback(title, year), nil
	}
	items, err := p.syncer.SearchItems(ctx, kind, title, year, 1)
	if err != nil || len(items) == 0 {
		return offlineFallback(title, year), nil
	}
	return catalogItemToMatch(items[0]), nil
}

func (p *CatalogMetadataProvider) FetchByTMDBID(ctx context.Context, kind, tmdbID string) (*MetadataMatch, error) {
	if p == nil || p.syncer == nil || strings.TrimSpace(tmdbID) == "" {
		return nil, nil
	}
	item, err := p.syncer.LookupByTMDBID(ctx, kind, tmdbID)
	if err != nil || item == nil {
		return nil, err
	}
	return catalogItemToMatch(*item), nil
}

func offlineFallback(title string, year int) *MetadataMatch {
	return &MetadataMatch{
		Title:       title,
		ReleaseYear: year,
		Genres:      []string{},
		ExternalIDs: map[string]string{},
	}
}

func catalogItemToMatch(it catalogsync.CatalogItem) *MetadataMatch {
	runtimeSecs := it.Runtime * 60
	if runtimeSecs == 0 && len(it.EpisodeRunTime) > 0 {
		runtimeSecs = it.EpisodeRunTime[0] * 60
	}

	var credits []NFOCredit
	if it.Credits != nil {
		for i, c := range it.Credits.Cast {
			if i >= 12 {
				break
			}
			if strings.TrimSpace(c.Name) == "" {
				continue
			}
			credits = append(credits, NFOCredit{
				Name:          c.Name,
				Role:          "actor",
				CharacterName: c.Character,
				Order:         i,
			})
		}
		crewOrder := 100
		for _, c := range it.Credits.Crew {
			if strings.TrimSpace(c.Name) == "" {
				continue
			}
			switch c.Job {
			case "Director":
				credits = append(credits, NFOCredit{Name: c.Name, Role: "director", Order: crewOrder})
				crewOrder++
			case "Writer", "Screenplay":
				credits = append(credits, NFOCredit{Name: c.Name, Role: "writer", Order: crewOrder})
				crewOrder++
			}
		}
	}

	return &MetadataMatch{
		Title:         it.Title,
		OriginalTitle: it.OriginalTitle,
		Overview:      it.Overview,
		Tagline:       it.Tagline,
		ContentRating: it.ContentRatingUS(),
		ReleaseYear:   int(it.ReleaseYear()),
		Rating:        it.VoteAverage,
		RuntimeSecs:   runtimeSecs,
		Genres:        it.GenreNames(),
		Studios:       it.StudioNames(),
		Credits:       credits,
		ExternalIDs:   it.ExternalIDsMap(),
		PosterURL:     it.PosterURL(),
		BackdropURL:   it.BackdropURL(),
	}
}
