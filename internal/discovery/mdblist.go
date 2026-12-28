package discovery

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type MDBListClient struct {
	baseURL    string
	httpClient *http.Client
}

func NewMDBListClient(httpClient *http.Client) *MDBListClient {
	return &MDBListClient{
		baseURL:    "https://api.mdblist.com",
		httpClient: httpClient,
	}
}

// ParseListRef accepts a numeric list ID ("12345"), "user/slug", or full mdblist.com URL.
func ParseMDBListRef(ref string) (path string, ok bool) {
	trimmed := strings.TrimSpace(ref)
	trimmed = strings.TrimSuffix(trimmed, "/")
	if trimmed == "" {
		return "", false
	}
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		if u, err := url.Parse(trimmed); err == nil {
			parts := strings.Split(strings.Trim(u.Path, "/"), "/")
			if len(parts) >= 3 && parts[0] == "lists" {
				return fmt.Sprintf("/lists/%s/%s/items", url.PathEscape(parts[1]), url.PathEscape(parts[2])), true
			}
			if len(parts) == 2 && parts[0] == "lists" {
				return fmt.Sprintf("/lists/%s/items", url.PathEscape(parts[1])), true
			}
		}
	}
	if _, err := strconv.Atoi(trimmed); err == nil {
		return "/lists/" + trimmed + "/items", true
	}
	parts := strings.Split(strings.Trim(trimmed, "/"), "/")
	if len(parts) == 2 && parts[0] != "" && parts[1] != "" {
		return fmt.Sprintf("/lists/%s/%s/items", url.PathEscape(parts[0]), url.PathEscape(parts[1])), true
	}
	return "", false
}

type mdblistEntry struct {
	ID          int      `json:"id"`
	TMDBID      int      `json:"tmdb_id"`
	IMDbID      string   `json:"imdb_id"`
	Title       string   `json:"title"`
	MediaType   string   `json:"mediatype"`
	Type        string   `json:"type"`
	ReleaseYear int32    `json:"release_year"`
	Year        int32    `json:"year"`
	Score       float64  `json:"score"`
	Poster      string   `json:"poster"`
	Backdrop    string   `json:"backdrop"`
	Genres      []string `json:"genre"`
}

func (e mdblistEntry) toItem(fallbackKind, listName string) Item {
	rawKind := firstNonEmpty(e.MediaType, e.Type, fallbackKind)
	kind := "movie"
	if strings.EqualFold(rawKind, "show") || strings.EqualFold(rawKind, "series") || strings.EqualFold(rawKind, "tv") {
		kind = "series"
	}
	ext := make(map[string]string)
	if e.IMDbID != "" {
		ext["imdb"] = e.IMDbID
	}
	tmdbID := e.TMDBID
	if tmdbID == 0 && e.ID > 0 {
		tmdbID = e.ID
	}
	if tmdbID > 0 {
		ext["tmdb"] = strconv.Itoa(tmdbID)
	}
	year := e.ReleaseYear
	if year == 0 {
		year = e.Year
	}
	rating := e.Score
	if rating > 10 {
		rating = rating / 10.0
	}
	genres := e.Genres
	if genres == nil {
		genres = []string{}
	}
	idKey := firstNonEmpty(e.IMDbID, strconv.Itoa(tmdbID), e.Title)
	return Item{
		ID:             "mdblist:" + idKey,
		Kind:           kind,
		Title:          e.Title,
		ReleaseYear:    year,
		Rating:         rating,
		Genres:         genres,
		PosterURL:      e.Poster,
		BackdropURL:    e.Backdrop,
		ExternalIDs:    ext,
		SourceProvider: ProviderMDBList,
		SourceName:     firstNonEmpty(listName, "MDBList"),
	}
}

func (c *MDBListClient) FetchList(ctx context.Context, apiKey, ref, listName, kindFilter string) ([]Item, error) {
	path, ok := ParseMDBListRef(ref)
	if !ok {
		return nil, fmt.Errorf("invalid mdblist reference %q", ref)
	}
	q := url.Values{}
	q.Set("apikey", strings.TrimSpace(apiKey))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.baseURL, "/")+path+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("mdblist status %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var entries []mdblistEntry
	var arr []mdblistEntry
	if err := json.Unmarshal(raw, &arr); err == nil {
		entries = arr
	} else {
		var wrapped struct {
			Movies []mdblistEntry `json:"movies"`
			Shows  []mdblistEntry `json:"shows"`
		}
		if err := json.Unmarshal(raw, &wrapped); err != nil {
			return nil, err
		}
		for _, m := range wrapped.Movies {
			if m.MediaType == "" {
				m.MediaType = "movie"
			}
			entries = append(entries, m)
		}
		for _, s := range wrapped.Shows {
			if s.MediaType == "" {
				s.MediaType = "show"
			}
			entries = append(entries, s)
		}
	}

	items := make([]Item, 0, len(entries))
	for _, e := range entries {
		if strings.TrimSpace(e.Title) == "" {
			continue
		}
		it := e.toItem(kindFilter, listName)
		if kindFilter != "" && kindFilter != "mixed" && it.Kind != kindFilter {
			continue
		}
		items = append(items, it)
		if len(items) >= 24 {
			break
		}
	}
	return items, nil
}

func (c *MDBListClient) Test(ctx context.Context, apiKey string) (*TestResult, error) {
	if strings.TrimSpace(apiKey) == "" {
		return &TestResult{Ok: false, Status: "missing_key", Message: "MDBList API key is required"}, nil
	}
	q := url.Values{}
	q.Set("apikey", strings.TrimSpace(apiKey))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.baseURL, "/")+"/user?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return &TestResult{Ok: false, Status: "error", Message: err.Error()}, nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &TestResult{Ok: false, Status: "error", Message: fmt.Sprintf("MDBList returned status %d", resp.StatusCode)}, nil
	}
	return &TestResult{Ok: true, Status: "active", Message: "MDBList API reachable"}, nil
}
