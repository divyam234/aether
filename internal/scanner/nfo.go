package scanner

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
)

// NFOCredit represents an actor, director, or writer parsed from a Kodi/Jellyfin .nfo file.
type NFOCredit struct {
	Name          string
	Role          string // "actor" | "director" | "writer"
	CharacterName string
	ProfileURL    string
	Order         int
}

// NFOMetadata holds structured metadata parsed from Kodi/Jellyfin/Plex .nfo sidecar files
// for seamless zero-friction migration from Jellyfin.
type NFOMetadata struct {
	Title         string
	OriginalTitle string
	Overview      string
	Tagline       string
	Year          int
	Rating        float64
	ContentRating string
	Genres        []string
	Studios       []string
	ExternalIDs   map[string]string
	Credits       []NFOCredit
}

type nfoUniqueID struct {
	Type  string `xml:"type,attr"`
	Value string `xml:",chardata"`
}

type nfoActor struct {
	Name  string `xml:"name"`
	Role  string `xml:"role"`
	Order int    `xml:"order"`
}

type nfoDocument struct {
	Title         string        `xml:"title"`
	OriginalTitle string        `xml:"originaltitle"`
	Plot          string        `xml:"plot"`
	Tagline       string        `xml:"tagline"`
	Year          int           `xml:"year"`
	Rating        float64       `xml:"rating"`
	MPAA          string        `xml:"mpaa"`
	Genres        []string      `xml:"genre"`
	Studios       []string      `xml:"studio"`
	IMDbID        string        `xml:"imdbid"`
	TMDBID        string        `xml:"tmdbid"`
	TVDBID        string        `xml:"tvdbid"`
	UniqueIDs     []nfoUniqueID `xml:"uniqueid"`
	Actors        []nfoActor    `xml:"actor"`
	Directors     []string      `xml:"director"`
	Writers       []string      `xml:"credits"`
}

// DiscoverAndParseNFO checks for Kodi/Jellyfin sidecar .nfo files next to mediaPath
// (<basename>.nfo, movie.nfo, tvshow.nfo) and returns parsed metadata if present.
func DiscoverAndParseNFO(mediaPath string) (*NFOMetadata, error) {
	dir := filepath.Dir(mediaPath)
	base := strings.TrimSuffix(filepath.Base(mediaPath), filepath.Ext(mediaPath))
	candidates := []string{
		filepath.Join(dir, base+".nfo"),
		filepath.Join(dir, "movie.nfo"),
		filepath.Join(dir, "tvshow.nfo"),
		filepath.Join(filepath.Dir(dir), "tvshow.nfo"),
	}
	for _, p := range candidates {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		meta, err := ParseNFO(raw)
		if err == nil && meta != nil {
			return meta, nil
		}
	}
	return nil, nil
}

// ParseNFO parses a Kodi/Jellyfin XML .nfo document into NFOMetadata.
func ParseNFO(raw []byte) (*NFOMetadata, error) {
	var doc nfoDocument
	if err := xml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	extIDs := make(map[string]string)
	if v := strings.TrimSpace(doc.IMDbID); v != "" {
		extIDs["imdb"] = v
	}
	if v := strings.TrimSpace(doc.TMDBID); v != "" {
		extIDs["tmdb"] = v
	}
	if v := strings.TrimSpace(doc.TVDBID); v != "" {
		extIDs["tvdb"] = v
	}
	for _, u := range doc.UniqueIDs {
		k := strings.ToLower(strings.TrimSpace(u.Type))
		v := strings.TrimSpace(u.Value)
		if k != "" && v != "" {
			extIDs[k] = v
		}
	}

	var genres []string
	for _, g := range doc.Genres {
		if g = strings.TrimSpace(g); g != "" {
			genres = append(genres, g)
		}
	}
	var studios []string
	for _, s := range doc.Studios {
		if s = strings.TrimSpace(s); s != "" {
			studios = append(studios, s)
		}
	}

	var credits []NFOCredit
	order := 0
	for _, d := range doc.Directors {
		if d = strings.TrimSpace(d); d != "" {
			credits = append(credits, NFOCredit{Name: d, Role: "director", Order: order})
			order++
		}
	}
	for _, w := range doc.Writers {
		if w = strings.TrimSpace(w); w != "" {
			credits = append(credits, NFOCredit{Name: w, Role: "writer", Order: order})
			order++
		}
	}
	for i, a := range doc.Actors {
		name := strings.TrimSpace(a.Name)
		if name == "" {
			continue
		}
		ord := a.Order
		if ord == 0 {
			ord = order + i
		}
		credits = append(credits, NFOCredit{
			Name:          name,
			Role:          "actor",
			CharacterName: strings.TrimSpace(a.Role),
			Order:         ord,
		})
	}

	mpaa := normalizeContentRating(doc.MPAA)
	return &NFOMetadata{
		Title:         strings.TrimSpace(doc.Title),
		OriginalTitle: strings.TrimSpace(doc.OriginalTitle),
		Overview:      strings.TrimSpace(doc.Plot),
		Tagline:       strings.TrimSpace(doc.Tagline),
		Year:          doc.Year,
		Rating:        doc.Rating,
		ContentRating: mpaa,
		Genres:        genres,
		Studios:       studios,
		ExternalIDs:   extIDs,
		Credits:       credits,
	}, nil
}

func normalizeContentRating(raw string) string {
	s := strings.TrimSpace(strings.ToUpper(raw))
	s = strings.TrimPrefix(s, "RATED ")
	s = strings.TrimPrefix(s, "US:")
	return strings.TrimSpace(s)
}

// ContentRatingRank maps MPAA / TV parental ratings to a comparable integer rank for fast SQL filtering.
// Unrestricted profiles use MaxUnrestrictedRatingRank (100).
const MaxUnrestrictedRatingRank int16 = 100

func ContentRatingRank(rating string) int16 {
	switch normalizeContentRating(rating) {
	case "", "UNRATED", "NR", "G", "TV-Y", "TV-Y7", "TV-G", "U":
		return 0
	case "PG", "TV-PG":
		return 10
	case "PG-13", "TV-14", "12", "12A":
		return 20
	case "15", "16":
		return 30
	case "R", "TV-MA", "18":
		return 40
	case "NC-17", "X":
		return 50
	default:
		return 20
	}
}
