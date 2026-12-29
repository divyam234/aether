package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

type cinemetaEpisode struct {
	Season    int    `json:"season"`
	Episode   int    `json:"episode"`
	Title     string `json:"title"`
	Name      string `json:"name"`
	Overview  string `json:"overview"`
	Thumbnail string `json:"thumbnail"`
	Released  string `json:"released"`
}

type cinemetaMetaResp struct {
	Meta struct {
		Videos []cinemetaEpisode `json:"videos"`
	} `json:"meta"`
}

type cinemetaCacheEntry struct {
	episodes  map[string]cinemetaEpisode // key: "S:E"
	expiresAt time.Time
}

var (
	cinemetaMu    sync.RWMutex
	cinemetaCache = make(map[string]cinemetaCacheEntry)
	cinemetaHTTP  = &http.Client{Timeout: 4 * time.Second}
)

// fetchCinemetaEpisodes returns a cached map of "season:episode" -> episode metadata
// from Cinemeta's public Stremio meta endpoint for the given IMDb ID.
func fetchCinemetaEpisodes(ctx context.Context, imdbID string) map[string]cinemetaEpisode {
	imdbID = strings.TrimSpace(imdbID)
	if !strings.HasPrefix(imdbID, "tt") {
		return nil
	}

	now := time.Now()
	cinemetaMu.RLock()
	if ent, ok := cinemetaCache[imdbID]; ok && now.Before(ent.expiresAt) {
		cinemetaMu.RUnlock()
		return ent.episodes
	}
	cinemetaMu.RUnlock()

	url := fmt.Sprintf("https://v3-cinemeta.strem.io/meta/series/%s.json", imdbID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Accept", "application/json")

	resp, err := cinemetaHTTP.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}

	var parsed cinemetaMetaResp
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil
	}

	epMap := make(map[string]cinemetaEpisode, len(parsed.Meta.Videos))
	for _, v := range parsed.Meta.Videos {
		if v.Season <= 0 || v.Episode <= 0 {
			continue
		}
		epMap[fmt.Sprintf("%d:%d", v.Season, v.Episode)] = v
	}

	cinemetaMu.Lock()
	cinemetaCache[imdbID] = cinemetaCacheEntry{
		episodes:  epMap,
		expiresAt: now.Add(6 * time.Hour),
	}
	cinemetaMu.Unlock()
	return epMap
}
