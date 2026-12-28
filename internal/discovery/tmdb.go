package discovery

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type TMDBClient struct {
	baseURL    string
	imageBase  string
	httpClient *http.Client
}

func NewTMDBClient(httpClient *http.Client) *TMDBClient {
	return &TMDBClient{
		baseURL:    "https://api.themoviedb.org/3",
		imageBase:  "https://image.tmdb.org/t/p/w780",
		httpClient: httpClient,
	}
}

var tmdbMovieGenres = map[int]string{
	28:    "Action",
	12:    "Adventure",
	16:    "Animation",
	35:    "Comedy",
	80:    "Crime",
	99:    "Documentary",
	18:    "Drama",
	10751: "Family",
	14:    "Fantasy",
	36:    "History",
	27:    "Horror",
	10402: "Music",
	9648:  "Mystery",
	10749: "Romance",
	878:   "Sci-Fi",
	53:    "Thriller",
	10752: "War",
	37:    "Western",
}

var tmdbTVGenres = map[int]string{
	10759: "Action",
	16:    "Animation",
	35:    "Comedy",
	80:    "Crime",
	99:    "Documentary",
	18:    "Drama",
	10751: "Family",
	9648:  "Mystery",
	10765: "Sci-Fi",
	37:    "Western",
}

func tmdbGenreIDForName(kind, name string) (int, bool) {
	norm := strings.ToLower(strings.TrimSpace(name))
	if norm == "science fiction" {
		norm = "sci-fi"
	}
	if kind == "series" {
		for id, g := range tmdbTVGenres {
			if strings.ToLower(g) == norm {
				return id, true
			}
		}
		if norm == "adventure" || norm == "action" {
			return 10759, true
		}
		if norm == "fantasy" {
			return 10765, true
		}
		return 0, false
	}
	for id, g := range tmdbMovieGenres {
		if strings.ToLower(g) == norm {
			return id, true
		}
	}
	return 0, false
}

func mapTMDBGenreIDs(kind string, ids []int) []string {
	src := tmdbMovieGenres
	if kind == "series" {
		src = tmdbTVGenres
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if name, ok := src[id]; ok {
			out = append(out, name)
		} else if name, ok := tmdbMovieGenres[id]; ok {
			out = append(out, name)
		}
	}
	return out
}

func applyTMDBAuth(req *http.Request, apiKey string) {
	trimmed := strings.TrimSpace(apiKey)
	if len(trimmed) > 60 || strings.HasPrefix(trimmed, "eyJ") {
		req.Header.Set("Authorization", "Bearer "+trimmed)
		return
	}
	q := req.URL.Query()
	q.Set("api_key", trimmed)
	req.URL.RawQuery = q.Encode()
}

type tmdbMediaResult struct {
	ID           int     `json:"id"`
	Title        string  `json:"title"`
	Name         string  `json:"name"`
	Overview     string  `json:"overview"`
	ReleaseDate  string  `json:"release_date"`
	FirstAirDate string  `json:"first_air_date"`
	VoteAverage  float64 `json:"vote_average"`
	GenreIDs     []int   `json:"genre_ids"`
	PosterPath   string  `json:"poster_path"`
	BackdropPath string  `json:"backdrop_path"`
	MediaType    string  `json:"media_type"`
}

func (c *TMDBClient) doJSON(ctx context.Context, apiKey, path string, query url.Values, out any) error {
	base := strings.TrimRight(c.baseURL, "/")
	rawURL := base + path
	if len(query) > 0 {
		rawURL += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	applyTMDBAuth(req, apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("tmdb status %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (c *TMDBClient) toItem(r tmdbMediaResult, fallbackKind string) Item {
	kind := fallbackKind
	if r.MediaType == "movie" {
		kind = "movie"
	} else if r.MediaType == "tv" {
		kind = "series"
	}
	if kind == "" {
		kind = "movie"
	}
	title := firstNonEmpty(r.Title, r.Name)
	dateStr := firstNonEmpty(r.ReleaseDate, r.FirstAirDate)
	var year int32
	if len(dateStr) >= 4 {
		if y, err := strconv.Atoi(dateStr[:4]); err == nil {
			year = int32(y)
		}
	}
	idStr := strconv.Itoa(r.ID)
	it := Item{
		ID:             "tmdb:" + kind + ":" + idStr,
		Kind:           kind,
		Title:          title,
		Overview:       r.Overview,
		ReleaseYear:    year,
		Rating:         r.VoteAverage,
		Genres:         mapTMDBGenreIDs(kind, r.GenreIDs),
		ExternalIDs:    map[string]string{"tmdb": idStr},
		SourceProvider: ProviderTMDB,
		SourceName:     "TMDB",
	}
	if r.PosterPath != "" {
		it.PosterURL = c.imageBase + r.PosterPath
	}
	if r.BackdropPath != "" {
		it.BackdropURL = c.imageBase + r.BackdropPath
	}
	return it
}

func (c *TMDBClient) Trending(ctx context.Context, apiKey, kind string) ([]Item, error) {
	mediaPath := "movie"
	if kind == "series" {
		mediaPath = "tv"
	}
	var payload struct {
		Results []tmdbMediaResult `json:"results"`
	}
	if err := c.doJSON(ctx, apiKey, "/trending/"+mediaPath+"/week", nil, &payload); err != nil {
		return nil, err
	}
	items := make([]Item, 0, len(payload.Results))
	for _, r := range payload.Results {
		if firstNonEmpty(r.Title, r.Name) == "" {
			continue
		}
		items = append(items, c.toItem(r, kind))
	}
	return items, nil
}

func (c *TMDBClient) Discover(ctx context.Context, apiKey string, opts ExploreOptions) ([]Item, error) {
	kind := opts.Kind
	if kind != "series" {
		kind = "movie"
	}
	endpoint := "/discover/movie"
	if kind == "series" {
		endpoint = "/discover/tv"
	}
	q := url.Values{}
	q.Set("include_adult", "false")
	switch strings.ToLower(opts.Sort) {
	case "rating":
		q.Set("sort_by", "vote_average.desc")
		q.Set("vote_count.gte", "150")
	case "newest", "year":
		if kind == "series" {
			q.Set("sort_by", "first_air_date.desc")
		} else {
			q.Set("sort_by", "primary_release_date.desc")
		}
	default:
		q.Set("sort_by", "popularity.desc")
	}
	if opts.Genre != "" {
		if gid, ok := tmdbGenreIDForName(kind, opts.Genre); ok {
			q.Set("with_genres", strconv.Itoa(gid))
		}
	}
	if opts.YearMin > 0 {
		if kind == "series" {
			q.Set("first_air_date.gte", fmt.Sprintf("%04d-01-01", opts.YearMin))
		} else {
			q.Set("primary_release_date.gte", fmt.Sprintf("%04d-01-01", opts.YearMin))
		}
	}
	if opts.YearMax > 0 {
		if kind == "series" {
			q.Set("first_air_date.lte", fmt.Sprintf("%04d-12-31", opts.YearMax))
		} else {
			q.Set("primary_release_date.lte", fmt.Sprintf("%04d-12-31", opts.YearMax))
		}
	}
	if opts.MinRating > 0 {
		q.Set("vote_average.gte", fmt.Sprintf("%.1f", opts.MinRating))
		q.Set("vote_count.gte", "50")
	}

	var payload struct {
		Results []tmdbMediaResult `json:"results"`
	}
	if err := c.doJSON(ctx, apiKey, endpoint, q, &payload); err != nil {
		return nil, err
	}
	items := make([]Item, 0, len(payload.Results))
	for _, r := range payload.Results {
		if firstNonEmpty(r.Title, r.Name) == "" {
			continue
		}
		items = append(items, c.toItem(r, kind))
	}
	return items, nil
}

func (c *TMDBClient) Recommendations(ctx context.Context, apiKey, kind, tmdbID string) ([]Item, error) {
	segment := "movie"
	if kind == "series" {
		segment = "tv"
	}
	var payload struct {
		Results []tmdbMediaResult `json:"results"`
	}
	if err := c.doJSON(ctx, apiKey, fmt.Sprintf("/%s/%s/recommendations", segment, url.PathEscape(tmdbID)), nil, &payload); err != nil {
		return nil, err
	}
	items := make([]Item, 0, len(payload.Results))
	for _, r := range payload.Results {
		if firstNonEmpty(r.Title, r.Name) == "" {
			continue
		}
		items = append(items, c.toItem(r, kind))
		if len(items) >= 12 {
			break
		}
	}
	return items, nil
}

func (c *TMDBClient) UpcomingCalendar(ctx context.Context, apiKey string, now time.Time, days int) ([]CalendarEntry, error) {
	start := time.Date(now.UTC().Year(), now.UTC().Month(), now.UTC().Day(), 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, days)

	entries := make([]CalendarEntry, 0, 24)

	var moviePayload struct {
		Results []tmdbMediaResult `json:"results"`
	}
	if err := c.doJSON(ctx, apiKey, "/movie/upcoming", nil, &moviePayload); err == nil {
		for _, r := range moviePayload.Results {
			if r.ReleaseDate == "" || r.Title == "" {
				continue
			}
			dt, err := time.Parse("2006-01-02", r.ReleaseDate)
			if err != nil || dt.Before(start) || dt.After(end) {
				continue
			}
			t := dt.UTC()
			it := c.toItem(r, "movie")
			entries = append(entries, CalendarEntry{
				ID:             "cal:" + it.ID + ":" + r.ReleaseDate,
				Kind:           "movie",
				Title:          it.Title,
				AirDate:        r.ReleaseDate,
				AirTimestamp:   &t,
				Overview:       it.Overview,
				Rating:         it.Rating,
				PosterURL:      it.PosterURL,
				BackdropURL:    it.BackdropURL,
				ExternalIDs:    it.ExternalIDs,
				SourceProvider: ProviderTMDB,
				SourceName:     "TMDB",
			})
		}
	}

	var tvPayload struct {
		Results []tmdbMediaResult `json:"results"`
	}
	if err := c.doJSON(ctx, apiKey, "/tv/on_the_air", nil, &tvPayload); err == nil {
		for _, r := range tvPayload.Results {
			dateStr := r.FirstAirDate
			if dateStr == "" || r.Name == "" {
				continue
			}
			dt, err := time.Parse("2006-01-02", dateStr)
			if err != nil || dt.Before(start) || dt.After(end) {
				continue
			}
			t := dt.UTC()
			it := c.toItem(r, "series")
			entries = append(entries, CalendarEntry{
				ID:             "cal:" + it.ID + ":" + dateStr,
				Kind:           "series",
				Title:          it.Title,
				AirDate:        dateStr,
				AirTimestamp:   &t,
				Overview:       it.Overview,
				Rating:         it.Rating,
				PosterURL:      it.PosterURL,
				BackdropURL:    it.BackdropURL,
				ExternalIDs:    it.ExternalIDs,
				SourceProvider: ProviderTMDB,
				SourceName:     "TMDB",
			})
		}
	}

	return entries, nil
}

func (c *TMDBClient) FetchDetail(ctx context.Context, apiKey, kind, tmdbID string) (*ResolvedMetadata, error) {
	segment := "movie"
	if kind == "series" {
		segment = "tv"
	}
	q := url.Values{}
	q.Set("append_to_response", "external_ids")
	var detail struct {
		ID             int     `json:"id"`
		Title          string  `json:"title"`
		Name           string  `json:"name"`
		Overview       string  `json:"overview"`
		ReleaseDate    string  `json:"release_date"`
		FirstAirDate   string  `json:"first_air_date"`
		VoteAverage    float64 `json:"vote_average"`
		Runtime        int     `json:"runtime"`
		EpisodeRunTime []int   `json:"episode_run_time"`
		PosterPath     string  `json:"poster_path"`
		BackdropPath   string  `json:"backdrop_path"`
		Genres         []struct {
			Name string `json:"name"`
		} `json:"genres"`
		ExternalIDs struct {
			IMDbID string `json:"imdb_id"`
			TVDBID int    `json:"tvdb_id"`
		} `json:"external_ids"`
	}
	if err := c.doJSON(ctx, apiKey, fmt.Sprintf("/%s/%s", segment, url.PathEscape(tmdbID)), q, &detail); err != nil {
		return nil, err
	}
	dateStr := firstNonEmpty(detail.ReleaseDate, detail.FirstAirDate)
	var year int32
	if len(dateStr) >= 4 {
		if y, err := strconv.Atoi(dateStr[:4]); err == nil {
			year = int32(y)
		}
	}
	runtime := detail.Runtime * 60
	if runtime == 0 && len(detail.EpisodeRunTime) > 0 {
		runtime = detail.EpisodeRunTime[0] * 60
	}
	genres := make([]string, 0, len(detail.Genres))
	for _, g := range detail.Genres {
		if g.Name != "" {
			genres = append(genres, g.Name)
		}
	}
	ext := map[string]string{"tmdb": strconv.Itoa(detail.ID)}
	if detail.ExternalIDs.IMDbID != "" {
		ext["imdb"] = detail.ExternalIDs.IMDbID
	}
	if detail.ExternalIDs.TVDBID > 0 {
		ext["tvdb"] = strconv.Itoa(detail.ExternalIDs.TVDBID)
	}
	meta := &ResolvedMetadata{
		Title:       firstNonEmpty(detail.Title, detail.Name),
		Overview:    detail.Overview,
		ReleaseYear: year,
		Rating:      detail.VoteAverage,
		RuntimeSecs: int32(runtime),
		Genres:      genres,
		ExternalIDs: ext,
	}
	if detail.PosterPath != "" {
		meta.PosterURL = c.imageBase + detail.PosterPath
	}
	if detail.BackdropPath != "" {
		meta.BackdropURL = c.imageBase + detail.BackdropPath
	}

	if kind == "series" {
		var seasonPayload struct {
			Episodes []struct {
				SeasonNumber  int32  `json:"season_number"`
				EpisodeNumber int32  `json:"episode_number"`
				Name          string `json:"name"`
				Overview      string `json:"overview"`
				StillPath     string `json:"still_path"`
			} `json:"episodes"`
		}
		if err := c.doJSON(ctx, apiKey, fmt.Sprintf("/tv/%s/season/1", url.PathEscape(tmdbID)), nil, &seasonPayload); err == nil {
			eps := make([]ResolvedEpisode, 0, len(seasonPayload.Episodes))
			for _, ep := range seasonPayload.Episodes {
				re := ResolvedEpisode{
					Season:   ep.SeasonNumber,
					Episode:  ep.EpisodeNumber,
					Title:    firstNonEmpty(ep.Name, fmt.Sprintf("Episode %d", ep.EpisodeNumber)),
					Overview: ep.Overview,
				}
				if re.Season == 0 {
					re.Season = 1
				}
				if ep.StillPath != "" {
					re.StillURL = c.imageBase + ep.StillPath
				}
				eps = append(eps, re)
			}
			meta.Episodes = eps
		}
	}
	return meta, nil
}

func (c *TMDBClient) Test(ctx context.Context, apiKey string) (*TestResult, error) {
	if strings.TrimSpace(apiKey) == "" {
		return &TestResult{Ok: false, Status: "missing_key", Message: "TMDB API key is required"}, nil
	}
	var cfg map[string]any
	if err := c.doJSON(ctx, apiKey, "/configuration", nil, &cfg); err != nil {
		return &TestResult{Ok: false, Status: "error", Message: err.Error()}, nil
	}
	return &TestResult{Ok: true, Status: "active", Message: "TMDB API reachable"}, nil
}
