package discovery

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type TraktClient struct {
	baseURL    string
	httpClient *http.Client
}

func NewTraktClient(httpClient *http.Client) *TraktClient {
	return &TraktClient{
		baseURL:    "https://api.trakt.tv",
		httpClient: httpClient,
	}
}

// ParseTraktListRef resolves Trakt presets ("trending/movies") and custom user lists.
func ParseTraktListRef(ref string) (path string, defaultKind string, ok bool) {
	trimmed := strings.TrimSpace(ref)
	trimmed = strings.TrimSuffix(trimmed, "/")
	if trimmed == "" {
		return "", "", false
	}
	lower := strings.ToLower(trimmed)
	switch lower {
	case "trending/movies":
		return "/movies/trending", "movie", true
	case "trending/shows":
		return "/shows/trending", "series", true
	case "popular/movies":
		return "/movies/popular", "movie", true
	case "popular/shows":
		return "/shows/popular", "series", true
	case "anticipated/movies":
		return "/movies/anticipated", "movie", true
	case "anticipated/shows":
		return "/shows/anticipated", "series", true
	}
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		if u, err := url.Parse(trimmed); err == nil {
			parts := strings.Split(strings.Trim(u.Path, "/"), "/")
			if len(parts) >= 4 && parts[0] == "users" && parts[2] == "lists" {
				return fmt.Sprintf("/users/%s/lists/%s/items", url.PathEscape(parts[1]), url.PathEscape(parts[3])), "mixed", true
			}
		}
	}
	if strings.HasPrefix(lower, "users/") {
		clean := strings.TrimPrefix(trimmed, "/")
		if !strings.HasSuffix(strings.ToLower(clean), "/items") {
			clean += "/items"
		}
		return "/" + clean, "mixed", true
	}
	return "", "", false
}

type traktMediaObj struct {
	Title string `json:"title"`
	Year  int32  `json:"year"`
	IDs   struct {
		Trakt int    `json:"trakt"`
		IMDb  string `json:"imdb"`
		TMDB  int    `json:"tmdb"`
		TVDB  int    `json:"tvdb"`
	} `json:"ids"`
}

func (c *TraktClient) doGet(ctx context.Context, clientID, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.baseURL, "/")+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("trakt-api-version", "2")
	req.Header.Set("trakt-api-key", strings.TrimSpace(clientID))

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("trakt status %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (c *TraktClient) FetchList(ctx context.Context, clientID, ref, listName, kindFilter string) ([]Item, error) {
	path, defaultKind, ok := ParseTraktListRef(ref)
	if !ok {
		return nil, fmt.Errorf("invalid trakt list reference %q", ref)
	}
	var rows []struct {
		Type  string         `json:"type"`
		Movie *traktMediaObj `json:"movie"`
		Show  *traktMediaObj `json:"show"`
		Title string         `json:"title"`
		Year  int32          `json:"year"`
		IDs   struct {
			Trakt int    `json:"trakt"`
			IMDb  string `json:"imdb"`
			TMDB  int    `json:"tmdb"`
			TVDB  int    `json:"tvdb"`
		} `json:"ids"`
	}
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	if err := c.doGet(ctx, clientID, path+sep+"limit=24", &rows); err != nil {
		return nil, err
	}

	items := make([]Item, 0, len(rows))
	for _, r := range rows {
		var obj traktMediaObj
		kind := defaultKind
		switch {
		case r.Movie != nil:
			obj = *r.Movie
			kind = "movie"
		case r.Show != nil:
			obj = *r.Show
			kind = "series"
		case r.Title != "":
			obj.Title = r.Title
			obj.Year = r.Year
			obj.IDs = r.IDs
			if r.Type == "show" {
				kind = "series"
			} else if r.Type == "movie" {
				kind = "movie"
			}
		default:
			continue
		}
		if kind == "" || kind == "mixed" {
			kind = "movie"
		}
		if kindFilter != "" && kindFilter != "mixed" && kind != kindFilter {
			continue
		}
		ext := make(map[string]string)
		if obj.IDs.IMDb != "" {
			ext["imdb"] = obj.IDs.IMDb
		}
		if obj.IDs.TMDB > 0 {
			ext["tmdb"] = strconv.Itoa(obj.IDs.TMDB)
		}
		if obj.IDs.TVDB > 0 {
			ext["tvdb"] = strconv.Itoa(obj.IDs.TVDB)
		}
		idKey := firstNonEmpty(obj.IDs.IMDb, strconv.Itoa(obj.IDs.TMDB), strconv.Itoa(obj.IDs.Trakt), obj.Title)
		items = append(items, Item{
			ID:             "trakt:" + kind + ":" + idKey,
			Kind:           kind,
			Title:          obj.Title,
			ReleaseYear:    obj.Year,
			Genres:         []string{},
			ExternalIDs:    ext,
			SourceProvider: ProviderTrakt,
			SourceName:     firstNonEmpty(listName, "Trakt"),
		})
	}
	return items, nil
}

func (c *TraktClient) Test(ctx context.Context, clientID string) (*TestResult, error) {
	if strings.TrimSpace(clientID) == "" {
		return &TestResult{Ok: false, Status: "missing_key", Message: "Trakt Client ID is required"}, nil
	}
	var rows []map[string]any
	if err := c.doGet(ctx, clientID, "/movies/trending?limit=1", &rows); err != nil {
		return &TestResult{Ok: false, Status: "error", Message: err.Error()}, nil
	}
	return &TestResult{Ok: true, Status: "active", Message: "Trakt API reachable"}, nil
}
