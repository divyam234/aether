package discovery

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type AniListClient struct {
	endpoint   string
	httpClient *http.Client
}

func NewAniListClient(httpClient *http.Client) *AniListClient {
	return &AniListClient{
		endpoint:   "https://graphql.anilist.co",
		httpClient: httpClient,
	}
}

var htmlTagRe = regexp.MustCompile(`<[^>]*>`)

func stripHTML(raw string) string {
	cleaned := htmlTagRe.ReplaceAllString(raw, "")
	cleaned = strings.ReplaceAll(cleaned, "&amp;", "&")
	cleaned = strings.ReplaceAll(cleaned, "&quot;", "\"")
	cleaned = strings.ReplaceAll(cleaned, "&#039;", "'")
	cleaned = strings.ReplaceAll(cleaned, "&lt;", "<")
	cleaned = strings.ReplaceAll(cleaned, "&gt;", ">")
	return strings.TrimSpace(cleaned)
}

func CurrentAnimeSeason(now time.Time) (season string, year int) {
	m := now.UTC().Month()
	year = now.UTC().Year()
	switch {
	case m >= time.January && m <= time.March:
		return "WINTER", year
	case m >= time.April && m <= time.June:
		return "SPRING", year
	case m >= time.July && m <= time.September:
		return "SUMMER", year
	default:
		return "FALL", year
	}
}

type anilistMedia struct {
	ID    int `json:"id"`
	Title struct {
		English string `json:"english"`
		Romaji  string `json:"romaji"`
	} `json:"title"`
	Description  string   `json:"description"`
	SeasonYear   int32    `json:"seasonYear"`
	AverageScore int      `json:"averageScore"`
	Genres       []string `json:"genres"`
	CoverImage   struct {
		Large string `json:"large"`
	} `json:"coverImage"`
	BannerImage string `json:"bannerImage"`
	Episodes    int    `json:"episodes"`
	Duration    int    `json:"duration"`
	Format      string `json:"format"`
}

func (m anilistMedia) toItem() Item {
	kind := "series"
	if strings.EqualFold(m.Format, "MOVIE") {
		kind = "movie"
	}
	idStr := strconv.Itoa(m.ID)
	genres := m.Genres
	if genres == nil {
		genres = []string{}
	}
	return Item{
		ID:             "anilist:" + idStr,
		Kind:           kind,
		Title:          firstNonEmpty(m.Title.English, m.Title.Romaji),
		Overview:       stripHTML(m.Description),
		ReleaseYear:    m.SeasonYear,
		Rating:         float64(m.AverageScore) / 10.0,
		Genres:         genres,
		PosterURL:      m.CoverImage.Large,
		BackdropURL:    m.BannerImage,
		ExternalIDs:    map[string]string{"anilist": idStr},
		SourceProvider: ProviderAniList,
		SourceName:     "AniList",
	}
}

func (c *AniListClient) query(ctx context.Context, gql string, variables map[string]any, out any) error {
	bodyBytes, err := json.Marshal(map[string]any{
		"query":     gql,
		"variables": variables,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("anilist status %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (c *AniListClient) Seasonal(ctx context.Context, season string, year int, genre string, minScore float64, sort string) ([]Item, error) {
	if season == "" || year <= 0 {
		season, year = CurrentAnimeSeason(time.Now())
	}
	gqlSort := "POPULARITY_DESC"
	switch strings.ToLower(sort) {
	case "rating":
		gqlSort = "SCORE_DESC"
	case "trending":
		gqlSort = "TRENDING_DESC"
	case "newest":
		gqlSort = "START_DATE_DESC"
	}
	vars := map[string]any{
		"season":     strings.ToUpper(season),
		"seasonYear": year,
		"sort":       []string{gqlSort},
	}
	extraFilter := ""
	varDefs := "$season: MediaSeason, $seasonYear: Int, $sort: [MediaSort]"
	if strings.TrimSpace(genre) != "" {
		varDefs += ", $genre: String"
		extraFilter += ", genre: $genre"
		vars["genre"] = strings.TrimSpace(genre)
	}
	if minScore > 0 {
		varDefs += ", $minScore: Int"
		extraFilter += ", averageScore_greater: $minScore"
		vars["minScore"] = int(minScore * 10)
	}

	gql := fmt.Sprintf(`query (%s) {
		Page(perPage: 20) {
			media(type: ANIME, season: $season, seasonYear: $seasonYear, sort: $sort%s) {
				id
				title { english romaji }
				description(asHtml: false)
				seasonYear
				averageScore
				genres
				coverImage { large }
				bannerImage
				episodes
				format
			}
		}
	}`, varDefs, extraFilter)

	var resp struct {
		Data struct {
			Page struct {
				Media []anilistMedia `json:"media"`
			} `json:"Page"`
		} `json:"data"`
	}
	if err := c.query(ctx, gql, vars, &resp); err != nil {
		return nil, err
	}
	items := make([]Item, 0, len(resp.Data.Page.Media))
	for _, m := range resp.Data.Page.Media {
		if firstNonEmpty(m.Title.English, m.Title.Romaji) == "" {
			continue
		}
		items = append(items, m.toItem())
	}
	return items, nil
}

func (c *AniListClient) Trending(ctx context.Context, genre string, minScore float64) ([]Item, error) {
	vars := map[string]any{}
	varDecls := []string{}
	filters := []string{"type: ANIME", "sort: [TRENDING_DESC]"}
	if strings.TrimSpace(genre) != "" {
		varDecls = append(varDecls, "$genre: String")
		filters = append(filters, "genre: $genre")
		vars["genre"] = strings.TrimSpace(genre)
	}
	if minScore > 0 {
		varDecls = append(varDecls, "$minScore: Int")
		filters = append(filters, "averageScore_greater: $minScore")
		vars["minScore"] = int(minScore * 10)
	}
	sig := ""
	if len(varDecls) > 0 {
		sig = "(" + strings.Join(varDecls, ", ") + ")"
	}
	gql := fmt.Sprintf(`query %s {
		Page(perPage: 20) {
			media(%s) {
				id
				title { english romaji }
				description(asHtml: false)
				seasonYear
				averageScore
				genres
				coverImage { large }
				bannerImage
				episodes
				format
			}
		}
	}`, sig, strings.Join(filters, ", "))

	var resp struct {
		Data struct {
			Page struct {
				Media []anilistMedia `json:"media"`
			} `json:"Page"`
		} `json:"data"`
	}
	if err := c.query(ctx, gql, vars, &resp); err != nil {
		return nil, err
	}
	items := make([]Item, 0, len(resp.Data.Page.Media))
	for _, m := range resp.Data.Page.Media {
		if firstNonEmpty(m.Title.English, m.Title.Romaji) == "" {
			continue
		}
		items = append(items, m.toItem())
	}
	return items, nil
}

func (c *AniListClient) AiringSchedule(ctx context.Context, now time.Time, days int) ([]CalendarEntry, error) {
	start := now.UTC().Unix()
	end := now.UTC().AddDate(0, 0, days).Unix()

	const gql = `query ($start: Int, $end: Int) {
		Page(perPage: 40) {
			airingSchedules(airingAt_greater: $start, airingAt_lesser: $end, sort: TIME) {
				id
				airingAt
				episode
				media {
					id
					title { english romaji }
					description(asHtml: false)
					averageScore
					coverImage { large }
					bannerImage
					format
				}
			}
		}
	}`
	var resp struct {
		Data struct {
			Page struct {
				AiringSchedules []struct {
					ID       int          `json:"id"`
					AiringAt int64        `json:"airingAt"`
					Episode  int          `json:"episode"`
					Media    anilistMedia `json:"media"`
				} `json:"airingSchedules"`
			} `json:"Page"`
		} `json:"data"`
	}
	if err := c.query(ctx, gql, map[string]any{"start": start, "end": end}, &resp); err != nil {
		return nil, err
	}
	entries := make([]CalendarEntry, 0, len(resp.Data.Page.AiringSchedules))
	for _, sc := range resp.Data.Page.AiringSchedules {
		it := sc.Media.toItem()
		if it.Title == "" {
			continue
		}
		ts := time.Unix(sc.AiringAt, 0).UTC()
		epLabel := fmt.Sprintf("EP %d", sc.Episode)
		entries = append(entries, CalendarEntry{
			ID:             fmt.Sprintf("anilist-air:%d", sc.ID),
			Kind:           it.Kind,
			Title:          it.Title,
			EpisodeLabel:   epLabel,
			AirDate:        ts.Format("2006-01-02"),
			AirTimestamp:   &ts,
			Overview:       it.Overview,
			Rating:         it.Rating,
			PosterURL:      it.PosterURL,
			BackdropURL:    it.BackdropURL,
			ExternalIDs:    it.ExternalIDs,
			SourceProvider: ProviderAniList,
			SourceName:     "AniList",
		})
	}
	return entries, nil
}

func (c *AniListClient) Recommendations(ctx context.Context, anilistID string) ([]Item, error) {
	idNum, err := strconv.Atoi(strings.TrimSpace(anilistID))
	if err != nil {
		return nil, fmt.Errorf("invalid anilist id %q", anilistID)
	}
	const gql = `query ($id: Int) {
		Media(id: $id, type: ANIME) {
			recommendations(perPage: 10, sort: RATING_DESC) {
				nodes {
					mediaRecommendation {
						id
						title { english romaji }
						description(asHtml: false)
						seasonYear
						averageScore
						genres
						coverImage { large }
						bannerImage
						format
					}
				}
			}
		}
	}`
	var resp struct {
		Data struct {
			Media struct {
				Recommendations struct {
					Nodes []struct {
						MediaRecommendation *anilistMedia `json:"mediaRecommendation"`
					} `json:"nodes"`
				} `json:"recommendations"`
			} `json:"Media"`
		} `json:"data"`
	}
	if err := c.query(ctx, gql, map[string]any{"id": idNum}, &resp); err != nil {
		return nil, err
	}
	items := make([]Item, 0, len(resp.Data.Media.Recommendations.Nodes))
	for _, n := range resp.Data.Media.Recommendations.Nodes {
		if n.MediaRecommendation == nil {
			continue
		}
		it := n.MediaRecommendation.toItem()
		if it.Title != "" {
			items = append(items, it)
		}
	}
	return items, nil
}

func (c *AniListClient) FetchDetail(ctx context.Context, anilistID string) (*ResolvedMetadata, error) {
	idNum, err := strconv.Atoi(strings.TrimSpace(anilistID))
	if err != nil {
		return nil, fmt.Errorf("invalid anilist id %q", anilistID)
	}
	const gql = `query ($id: Int) {
		Media(id: $id, type: ANIME) {
			id
			title { english romaji }
			description(asHtml: false)
			seasonYear
			averageScore
			genres
			coverImage { large }
			bannerImage
			episodes
			duration
			format
		}
	}`
	var resp struct {
		Data struct {
			Media *anilistMedia `json:"Media"`
		} `json:"data"`
	}
	if err := c.query(ctx, gql, map[string]any{"id": idNum}, &resp); err != nil {
		return nil, err
	}
	if resp.Data.Media == nil {
		return nil, fmt.Errorf("anilist media %s not found", anilistID)
	}
	m := resp.Data.Media
	it := m.toItem()
	meta := &ResolvedMetadata{
		Title:       it.Title,
		Overview:    it.Overview,
		ReleaseYear: it.ReleaseYear,
		Rating:      it.Rating,
		RuntimeSecs: int32(m.Duration * 60),
		Genres:      it.Genres,
		PosterURL:   it.PosterURL,
		BackdropURL: it.BackdropURL,
		ExternalIDs: it.ExternalIDs,
	}
	if m.Episodes > 0 {
		capEps := m.Episodes
		if capEps > 50 {
			capEps = 50
		}
		eps := make([]ResolvedEpisode, 0, capEps)
		for ep := 1; ep <= capEps; ep++ {
			eps = append(eps, ResolvedEpisode{
				Season:   1,
				Episode:  int32(ep),
				Title:    fmt.Sprintf("Episode %d", ep),
				StillURL: it.BackdropURL,
			})
		}
		meta.Episodes = eps
	}
	return meta, nil
}

func (c *AniListClient) Test(ctx context.Context) (*TestResult, error) {
	var resp struct {
		Data struct {
			Page struct {
				Media []struct {
					ID int `json:"id"`
				} `json:"media"`
			} `json:"Page"`
		} `json:"data"`
	}
	if err := c.query(ctx, `{ Page(perPage: 1) { media(type: ANIME, sort: TRENDING_DESC) { id } } }`, nil, &resp); err != nil {
		return &TestResult{Ok: false, Status: "error", Message: err.Error()}, nil
	}
	return &TestResult{Ok: true, Status: "active", Message: "AniList GraphQL reachable"}, nil
}
