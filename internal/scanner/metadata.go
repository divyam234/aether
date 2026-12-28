package scanner

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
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

type TMDBProvider struct {
	apiKey     string
	baseURL    string
	imageBase  string
	httpClient *http.Client
}

func NewTMDBProvider(apiKey string) *TMDBProvider {
	return &TMDBProvider{
		apiKey:    apiKey,
		baseURL:   "https://api.themoviedb.org/3",
		imageBase: "https://image.tmdb.org/t/p/w780",
		httpClient: &http.Client{
			Timeout: 6 * time.Second,
		},
	}
}

func (p *TMDBProvider) Match(ctx context.Context, kind, title string, year int) (*MetadataMatch, error) {
	if p.apiKey == "" {
		// Deterministic offline fallback so self-hosted servers work with zero external keys.
		return &MetadataMatch{
			Title:       title,
			ReleaseYear: year,
			Genres:      []string{},
			ExternalIDs: map[string]string{},
		}, nil
	}

	endpoint := "/search/movie"
	if kind == "series" {
		endpoint = "/search/tv"
	}

	q := url.Values{}
	q.Set("api_key", p.apiKey)
	q.Set("query", title)
	if year > 0 {
		if kind == "series" {
			q.Set("first_air_date_year", strconv.Itoa(year))
		} else {
			q.Set("year", strconv.Itoa(year))
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.baseURL+endpoint+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tmdb search status %d", resp.StatusCode)
	}

	var payload struct {
		Results []struct {
			ID            int     `json:"id"`
			Title         string  `json:"title"`
			Name          string  `json:"name"`
			OriginalTitle string  `json:"original_title"`
			OriginalName  string  `json:"original_name"`
			Overview      string  `json:"overview"`
			ReleaseDate   string  `json:"release_date"`
			FirstAirDate  string  `json:"first_air_date"`
			VoteAverage   float64 `json:"vote_average"`
			PosterPath    string  `json:"poster_path"`
			BackdropPath  string  `json:"backdrop_path"`
		} `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	if len(payload.Results) == 0 {
		return &MetadataMatch{
			Title:       title,
			ReleaseYear: year,
			Genres:      []string{},
			ExternalIDs: map[string]string{},
		}, nil
	}

	top := payload.Results[0]
	matchedTitle := top.Title
	if matchedTitle == "" {
		matchedTitle = top.Name
	}
	origTitle := top.OriginalTitle
	if origTitle == "" {
		origTitle = top.OriginalName
	}
	matchedYear := year
	dateStr := top.ReleaseDate
	if dateStr == "" {
		dateStr = top.FirstAirDate
	}
	if len(dateStr) >= 4 {
		if y, err := strconv.Atoi(dateStr[:4]); err == nil {
			matchedYear = y
		}
	}

	match := &MetadataMatch{
		Title:         matchedTitle,
		OriginalTitle: origTitle,
		Overview:      top.Overview,
		ReleaseYear:   matchedYear,
		Rating:        top.VoteAverage,
		Genres:        []string{},
		ExternalIDs: map[string]string{
			"tmdb": strconv.Itoa(top.ID),
		},
	}
	if top.PosterPath != "" {
		match.PosterURL = p.imageBase + top.PosterPath
	}
	if top.BackdropPath != "" {
		match.BackdropURL = p.imageBase + top.BackdropPath
	}
	if detailed, err := p.FetchByTMDBID(ctx, kind, strconv.Itoa(top.ID)); err == nil && detailed != nil {
		return detailed, nil
	}
	return match, nil
}

// FetchByTMDBID fetches full movie/series details including IMDb external ID, genres,
// runtime, tagline, studios, US content rating, and top cast/directors.
func (p *TMDBProvider) FetchByTMDBID(ctx context.Context, kind, tmdbID string) (*MetadataMatch, error) {
	if p.apiKey == "" || tmdbID == "" {
		return nil, fmt.Errorf("tmdb api key and id required")
	}
	endpoint := fmt.Sprintf("/movie/%s", url.PathEscape(tmdbID))
	appendParam := "external_ids,credits,release_dates"
	if kind == "series" {
		endpoint = fmt.Sprintf("/tv/%s", url.PathEscape(tmdbID))
		appendParam = "external_ids,credits,content_ratings"
	}

	q := url.Values{}
	q.Set("api_key", p.apiKey)
	q.Set("append_to_response", appendParam)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.baseURL+endpoint+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tmdb detail status %d", resp.StatusCode)
	}

	var detail struct {
		ID                  int     `json:"id"`
		Title               string  `json:"title"`
		Name                string  `json:"name"`
		OriginalTitle       string  `json:"original_title"`
		OriginalName        string  `json:"original_name"`
		Overview            string  `json:"overview"`
		Tagline             string  `json:"tagline"`
		ReleaseDate         string  `json:"release_date"`
		FirstAirDate        string  `json:"first_air_date"`
		VoteAverage         float64 `json:"vote_average"`
		Runtime             int     `json:"runtime"`
		EpisodeRunTime      []int   `json:"episode_run_time"`
		PosterPath          string  `json:"poster_path"`
		BackdropPath        string  `json:"backdrop_path"`
		Genres              []struct {
			Name string `json:"name"`
		} `json:"genres"`
		ProductionCompanies []struct {
			Name string `json:"name"`
		} `json:"production_companies"`
		ExternalIDs struct {
			IMDbID string `json:"imdb_id"`
			TVDBID int    `json:"tvdb_id"`
		} `json:"external_ids"`
		Credits struct {
			Cast []struct {
				Name      string `json:"name"`
				Character string `json:"character"`
			} `json:"cast"`
			Crew []struct {
				Name string `json:"name"`
				Job  string `json:"job"`
			} `json:"crew"`
		} `json:"credits"`
		ReleaseDates struct {
			Results []struct {
				ISO31661     string `json:"iso_3166_1"`
				ReleaseDates []struct {
					Certification string `json:"certification"`
				} `json:"release_dates"`
			} `json:"results"`
		} `json:"release_dates"`
		ContentRatings struct {
			Results []struct {
				ISO31661 string `json:"iso_3166_1"`
				Rating   string `json:"rating"`
			} `json:"results"`
		} `json:"content_ratings"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&detail); err != nil {
		return nil, err
	}

	matchedTitle := detail.Title
	if matchedTitle == "" {
		matchedTitle = detail.Name
	}
	origTitle := detail.OriginalTitle
	if origTitle == "" {
		origTitle = detail.OriginalName
	}
	var matchedYear int
	dateStr := detail.ReleaseDate
	if dateStr == "" {
		dateStr = detail.FirstAirDate
	}
	if len(dateStr) >= 4 {
		if y, err := strconv.Atoi(dateStr[:4]); err == nil {
			matchedYear = y
		}
	}
	runtimeSecs := detail.Runtime * 60
	if runtimeSecs == 0 && len(detail.EpisodeRunTime) > 0 {
		runtimeSecs = detail.EpisodeRunTime[0] * 60
	}

	genres := make([]string, 0, len(detail.Genres))
	for _, g := range detail.Genres {
		if g.Name != "" {
			genres = append(genres, g.Name)
		}
	}
	studios := make([]string, 0, len(detail.ProductionCompanies))
	for _, s := range detail.ProductionCompanies {
		if s.Name != "" {
			studios = append(studios, s.Name)
		}
	}

	extIDs := map[string]string{
		"tmdb": strconv.Itoa(detail.ID),
	}
	if detail.ExternalIDs.IMDbID != "" {
		extIDs["imdb"] = detail.ExternalIDs.IMDbID
	}
	if detail.ExternalIDs.TVDBID > 0 {
		extIDs["tvdb"] = strconv.Itoa(detail.ExternalIDs.TVDBID)
	}

	var contentRating string
	for _, r := range detail.ReleaseDates.Results {
		if r.ISO31661 == "US" {
			for _, rd := range r.ReleaseDates {
				if rd.Certification != "" {
					contentRating = rd.Certification
					break
				}
			}
		}
		if contentRating != "" {
			break
		}
	}
	if contentRating == "" {
		for _, r := range detail.ContentRatings.Results {
			if r.ISO31661 == "US" && r.Rating != "" {
				contentRating = r.Rating
				break
			}
		}
	}

	credits := make([]NFOCredit, 0, 16)
	for i, c := range detail.Credits.Cast {
		if i >= 12 {
			break
		}
		if c.Name != "" {
			credits = append(credits, NFOCredit{
				Name:      c.Name,
				Role:      "actor",
				CharacterName: c.Character,
				Order:         i,
			})
		}
	}
	crewOrder := 100
	for _, c := range detail.Credits.Crew {
		if c.Name == "" {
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

	match := &MetadataMatch{
		Title:         matchedTitle,
		OriginalTitle: origTitle,
		Overview:      detail.Overview,
		Tagline:       detail.Tagline,
		ContentRating: contentRating,
		ReleaseYear:   matchedYear,
		Rating:        detail.VoteAverage,
		RuntimeSecs:   runtimeSecs,
		Genres:        genres,
		Studios:       studios,
		Credits:       credits,
		ExternalIDs:   extIDs,
	}
	if detail.PosterPath != "" {
		match.PosterURL = p.imageBase + detail.PosterPath
	}
	if detail.BackdropPath != "" {
		match.BackdropURL = p.imageBase + detail.BackdropPath
	}
	return match, nil
}
