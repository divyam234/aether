package debrid

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
)

const (
	defaultPollAttempts = 6
	defaultPollDelay    = 300 * time.Millisecond
)

type httpClient struct {
	client *http.Client
}

func newHTTPClient() httpClient {
	return httpClient{
		client: &http.Client{Timeout: 12 * time.Second},
	}
}

func (c httpClient) doJSON(ctx context.Context, method, targetURL string, headers map[string]string, body io.Reader, contentType string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, targetURL, body)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "AETHER/1.0")
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet := strings.TrimSpace(string(raw))
		if len(snippet) > 180 {
			snippet = snippet[:180]
		}
		return fmt.Errorf("status %d: %s", resp.StatusCode, snippet)
	}
	if out == nil || len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	return json.Unmarshal(raw, out)
}

func parseTimeFlexible(s string) *time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			u := t.UTC()
			return &u
		}
	}
	return nil
}

func sleepPoll(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func DefaultProviders() map[string]Provider {
	return map[string]Provider{
		ProviderRealDebrid: NewRealDebrid(""),
		ProviderTorBox:     NewTorBox(""),
		ProviderAllDebrid:  NewAllDebrid(""),
		ProviderPremiumize: NewPremiumize(""),
		ProviderDebridLink: NewDebridLink(""),
		ProviderOffcloud:   NewOffcloud(""),
		ProviderEasyDebrid: NewEasyDebrid(""),
	}
}

// -----------------------------------------------------------------------------
// 1. Real-Debrid
// -----------------------------------------------------------------------------
type RealDebrid struct {
	baseURL string
	http    httpClient
}

func NewRealDebrid(baseURL string) *RealDebrid {
	if baseURL == "" {
		baseURL = "https://api.real-debrid.com/rest/1.0"
	}
	return &RealDebrid{baseURL: strings.TrimRight(baseURL, "/"), http: newHTTPClient()}
}

func (p *RealDebrid) Name() string { return ProviderRealDebrid }

func (p *RealDebrid) CheckAccount(ctx context.Context, apiKey string) (*AccountInfo, error) {
	var resp struct {
		Username   string `json:"username"`
		Type       string `json:"type"`
		Expiration string `json:"expiration"`
	}
	err := p.http.doJSON(ctx, http.MethodGet, p.baseURL+"/user", map[string]string{
		"Authorization": "Bearer " + apiKey,
	}, nil, "", &resp)
	if err != nil {
		return nil, err
	}
	status := "active"
	if resp.Type != "" {
		status = resp.Type
	}
	return &AccountInfo{
		Status:    status,
		Username:  resp.Username,
		ExpiresAt: parseTimeFlexible(resp.Expiration),
	}, nil
}

func (p *RealDebrid) CheckCached(_ context.Context, _ string, _ []string) (map[string]bool, error) {
	// Real-Debrid deprecated /torrents/instantAvailability.
	return map[string]bool{}, nil
}

func (p *RealDebrid) ResolveInfoHash(ctx context.Context, apiKey, infoHash string, fileIdx int, filename string) (*ResolvedFile, error) {
	auth := map[string]string{"Authorization": "Bearer " + apiKey}
	form := url.Values{"magnet": {MagnetURI(infoHash)}}
	var added struct {
		ID string `json:"id"`
	}
	if err := p.http.doJSON(ctx, http.MethodPost, p.baseURL+"/torrents/addMagnet", auth, strings.NewReader(form.Encode()), "application/x-www-form-urlencoded", &added); err != nil {
		return nil, fmt.Errorf("realdebrid addMagnet: %w", err)
	}
	if added.ID == "" {
		return nil, errors.New("realdebrid addMagnet returned empty id")
	}

	type rdInfo struct {
		Status string `json:"status"`
		Links  []string `json:"links"`
		Files  []struct {
			ID       int    `json:"id"`
			Path     string `json:"path"`
			Bytes    int64  `json:"bytes"`
			Selected int    `json:"selected"`
		} `json:"files"`
	}
	var info rdInfo
	if err := p.http.doJSON(ctx, http.MethodGet, p.baseURL+"/torrents/info/"+url.PathEscape(added.ID), auth, nil, "", &info); err != nil {
		return nil, fmt.Errorf("realdebrid info: %w", err)
	}

	candidates := make([]CandidateFile, 0, len(info.Files))
	for _, f := range info.Files {
		candidates = append(candidates, CandidateFile{
			Index: f.ID - 1,
			ID:    strconv.Itoa(f.ID),
			Name:  f.Path,
			Size:  f.Bytes,
		})
	}
	chosen, ok := SelectVideoFile(candidates, fileIdx, filename)
	selectIDs := "all"
	if ok && chosen.ID != "" {
		selectIDs = chosen.ID
	}
	selForm := url.Values{"files": {selectIDs}}
	if err := p.http.doJSON(ctx, http.MethodPost, p.baseURL+"/torrents/selectFiles/"+url.PathEscape(added.ID), auth, strings.NewReader(selForm.Encode()), "application/x-www-form-urlencoded", nil); err != nil {
		return nil, fmt.Errorf("realdebrid selectFiles: %w", err)
	}

	for attempt := 0; attempt < defaultPollAttempts; attempt++ {
		if err := p.http.doJSON(ctx, http.MethodGet, p.baseURL+"/torrents/info/"+url.PathEscape(added.ID), auth, nil, "", &info); err != nil {
			return nil, fmt.Errorf("realdebrid poll info: %w", err)
		}
		if info.Status == "downloaded" && len(info.Links) > 0 {
			break
		}
		if attempt < defaultPollAttempts-1 && !sleepPoll(ctx, defaultPollDelay) {
			return nil, ctx.Err()
		}
	}
	if len(info.Links) == 0 {
		return nil, fmt.Errorf("realdebrid torrent not ready (status=%s)", info.Status)
	}

	unrestForm := url.Values{"link": {info.Links[0]}}
	var unrest struct {
		Download string `json:"download"`
		Filename string `json:"filename"`
		Filesize int64  `json:"filesize"`
	}
	if err := p.http.doJSON(ctx, http.MethodPost, p.baseURL+"/unrestrict/link", auth, strings.NewReader(unrestForm.Encode()), "application/x-www-form-urlencoded", &unrest); err != nil {
		return nil, fmt.Errorf("realdebrid unrestrict: %w", err)
	}
	if unrest.Download == "" {
		return nil, errors.New("realdebrid unrestrict returned empty download url")
	}
	return &ResolvedFile{
		URL:      unrest.Download,
		Filename: unrest.Filename,
		Size:     unrest.Filesize,
		Provider: ProviderRealDebrid,
	}, nil
}

// -----------------------------------------------------------------------------
// 2. TorBox
// -----------------------------------------------------------------------------
type TorBox struct {
	baseURL string
	http    httpClient
}

func NewTorBox(baseURL string) *TorBox {
	if baseURL == "" {
		baseURL = "https://api.torbox.app/v1/api"
	}
	return &TorBox{baseURL: strings.TrimRight(baseURL, "/"), http: newHTTPClient()}
}

func (p *TorBox) Name() string { return ProviderTorBox }

func (p *TorBox) CheckAccount(ctx context.Context, apiKey string) (*AccountInfo, error) {
	var resp struct {
		Success bool `json:"success"`
		Data    struct {
			Email            string `json:"email"`
			Plan             int    `json:"plan"`
			PremiumExpiresAt string `json:"premium_expires_at"`
		} `json:"data"`
	}
	err := p.http.doJSON(ctx, http.MethodGet, p.baseURL+"/user/me", map[string]string{
		"Authorization": "Bearer " + apiKey,
	}, nil, "", &resp)
	if err != nil {
		return nil, err
	}
	status := "free"
	if resp.Data.Plan > 0 {
		status = "premium"
	}
	return &AccountInfo{
		Status:    status,
		Username:  resp.Data.Email,
		ExpiresAt: parseTimeFlexible(resp.Data.PremiumExpiresAt),
	}, nil
}

func (p *TorBox) CheckCached(ctx context.Context, apiKey string, infoHashes []string) (map[string]bool, error) {
	out := make(map[string]bool, len(infoHashes))
	if len(infoHashes) == 0 {
		return out, nil
	}
	q := url.Values{
		"hash":   {strings.Join(infoHashes, ",")},
		"format": {"object"},
	}
	var resp struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	err := p.http.doJSON(ctx, http.MethodGet, p.baseURL+"/torrents/checkcached?"+q.Encode(), map[string]string{
		"Authorization": "Bearer " + apiKey,
	}, nil, "", &resp)
	if err != nil {
		return nil, err
	}
	for k, v := range resp.Data {
		trimmed := strings.TrimSpace(string(v))
		if trimmed != "" && trimmed != "null" && trimmed != "false" {
			out[strings.ToLower(k)] = true
		}
	}
	return out, nil
}

func (p *TorBox) ResolveInfoHash(ctx context.Context, apiKey, infoHash string, fileIdx int, filename string) (*ResolvedFile, error) {
	auth := map[string]string{"Authorization": "Bearer " + apiKey}
	form := url.Values{
		"magnet":    {MagnetURI(infoHash)},
		"seed":      {"1"},
		"allow_zip": {"false"},
	}
	var created struct {
		Data struct {
			TorrentID int `json:"torrent_id"`
		} `json:"data"`
	}
	if err := p.http.doJSON(ctx, http.MethodPost, p.baseURL+"/torrents/createtorrent", auth, strings.NewReader(form.Encode()), "application/x-www-form-urlencoded", &created); err != nil {
		return nil, fmt.Errorf("torbox createtorrent: %w", err)
	}
	if created.Data.TorrentID == 0 {
		return nil, errors.New("torbox createtorrent returned empty torrent_id")
	}

	var list struct {
		Data struct {
			DownloadFinished bool `json:"download_finished"`
			Files            []struct {
				ID   int    `json:"id"`
				Name string `json:"name"`
				Size int64  `json:"size"`
			} `json:"files"`
		} `json:"data"`
	}
	for attempt := 0; attempt < defaultPollAttempts; attempt++ {
		u := fmt.Sprintf("%s/torrents/mylist?id=%d&bypass_cache=true", p.baseURL, created.Data.TorrentID)
		if err := p.http.doJSON(ctx, http.MethodGet, u, auth, nil, "", &list); err != nil {
			return nil, fmt.Errorf("torbox mylist: %w", err)
		}
		if len(list.Data.Files) > 0 && list.Data.DownloadFinished {
			break
		}
		if attempt < defaultPollAttempts-1 && !sleepPoll(ctx, defaultPollDelay) {
			return nil, ctx.Err()
		}
	}
	if len(list.Data.Files) == 0 {
		return nil, errors.New("torbox torrent has no files ready")
	}

	candidates := make([]CandidateFile, 0, len(list.Data.Files))
	for i, f := range list.Data.Files {
		candidates = append(candidates, CandidateFile{
			Index: i,
			ID:    strconv.Itoa(f.ID),
			Name:  f.Name,
			Size:  f.Size,
		})
	}
	chosen, _ := SelectVideoFile(candidates, fileIdx, filename)
	q := url.Values{
		"token":      {apiKey},
		"torrent_id": {strconv.Itoa(created.Data.TorrentID)},
		"file_id":    {chosen.ID},
		"zip_link":   {"false"},
	}
	var dl struct {
		Data string `json:"data"`
	}
	if err := p.http.doJSON(ctx, http.MethodGet, p.baseURL+"/torrents/requestdl?"+q.Encode(), auth, nil, "", &dl); err != nil {
		return nil, fmt.Errorf("torbox requestdl: %w", err)
	}
	if dl.Data == "" {
		return nil, errors.New("torbox requestdl returned empty url")
	}
	return &ResolvedFile{
		URL:      dl.Data,
		Filename: chosen.Name,
		Size:     chosen.Size,
		Provider: ProviderTorBox,
	}, nil
}

// -----------------------------------------------------------------------------
// 3. AllDebrid
// -----------------------------------------------------------------------------
type AllDebrid struct {
	baseURL string
	http    httpClient
}

func NewAllDebrid(baseURL string) *AllDebrid {
	if baseURL == "" {
		baseURL = "https://api.alldebrid.com/v4"
	}
	return &AllDebrid{baseURL: strings.TrimRight(baseURL, "/"), http: newHTTPClient()}
}

func (p *AllDebrid) Name() string { return ProviderAllDebrid }

func (p *AllDebrid) CheckAccount(ctx context.Context, apiKey string) (*AccountInfo, error) {
	var resp struct {
		Data struct {
			User struct {
				Username     string `json:"username"`
				IsPremium    bool   `json:"isPremium"`
				PremiumUntil int64  `json:"premiumUntil"`
			} `json:"user"`
		} `json:"data"`
	}
	err := p.http.doJSON(ctx, http.MethodGet, p.baseURL+"/user?agent=aether", map[string]string{
		"Authorization": "Bearer " + apiKey,
	}, nil, "", &resp)
	if err != nil {
		return nil, err
	}
	status := "free"
	if resp.Data.User.IsPremium {
		status = "premium"
	}
	var exp *time.Time
	if resp.Data.User.PremiumUntil > 0 {
		t := time.Unix(resp.Data.User.PremiumUntil, 0).UTC()
		exp = &t
	}
	return &AccountInfo{
		Status:    status,
		Username:  resp.Data.User.Username,
		ExpiresAt: exp,
	}, nil
}

func (p *AllDebrid) CheckCached(_ context.Context, _ string, _ []string) (map[string]bool, error) {
	return map[string]bool{}, nil
}

func (p *AllDebrid) ResolveInfoHash(ctx context.Context, apiKey, infoHash string, fileIdx int, filename string) (*ResolvedFile, error) {
	auth := map[string]string{"Authorization": "Bearer " + apiKey}
	form := url.Values{"magnets[]": {MagnetURI(infoHash)}}
	var uploaded struct {
		Data struct {
			Magnets []struct {
				ID int `json:"id"`
			} `json:"magnets"`
		} `json:"data"`
	}
	if err := p.http.doJSON(ctx, http.MethodPost, p.baseURL+"/magnet/upload?agent=aether", auth, strings.NewReader(form.Encode()), "application/x-www-form-urlencoded", &uploaded); err != nil {
		return nil, fmt.Errorf("alldebrid upload: %w", err)
	}
	if len(uploaded.Data.Magnets) == 0 || uploaded.Data.Magnets[0].ID == 0 {
		return nil, errors.New("alldebrid upload returned no magnet id")
	}
	id := uploaded.Data.Magnets[0].ID

	var st struct {
		Data struct {
			Magnets struct {
				StatusCode int `json:"statusCode"`
				Links      []struct {
					Link     string `json:"link"`
					Filename string `json:"filename"`
					Size     int64  `json:"size"`
				} `json:"links"`
			} `json:"magnets"`
		} `json:"data"`
	}
	for attempt := 0; attempt < defaultPollAttempts; attempt++ {
		u := fmt.Sprintf("%s/magnet/status?agent=aether&id=%d", p.baseURL, id)
		if err := p.http.doJSON(ctx, http.MethodGet, u, auth, nil, "", &st); err != nil {
			return nil, fmt.Errorf("alldebrid status: %w", err)
		}
		if st.Data.Magnets.StatusCode == 4 && len(st.Data.Magnets.Links) > 0 {
			break
		}
		if attempt < defaultPollAttempts-1 && !sleepPoll(ctx, defaultPollDelay) {
			return nil, ctx.Err()
		}
	}
	if len(st.Data.Magnets.Links) == 0 {
		return nil, fmt.Errorf("alldebrid magnet not ready (statusCode=%d)", st.Data.Magnets.StatusCode)
	}
	candidates := make([]CandidateFile, 0, len(st.Data.Magnets.Links))
	for i, l := range st.Data.Magnets.Links {
		candidates = append(candidates, CandidateFile{
			Index: i,
			Name:  l.Filename,
			Size:  l.Size,
			URL:   l.Link,
		})
	}
	chosen, _ := SelectVideoFile(candidates, fileIdx, filename)

	q := url.Values{"agent": {"aether"}, "link": {chosen.URL}}
	var unlocked struct {
		Data struct {
			Link     string `json:"link"`
			Filename string `json:"filename"`
			Filesize int64  `json:"filesize"`
		} `json:"data"`
	}
	if err := p.http.doJSON(ctx, http.MethodGet, p.baseURL+"/link/unlock?"+q.Encode(), auth, nil, "", &unlocked); err != nil {
		return nil, fmt.Errorf("alldebrid unlock: %w", err)
	}
	if unlocked.Data.Link == "" {
		return nil, errors.New("alldebrid unlock returned empty link")
	}
	return &ResolvedFile{
		URL:      unlocked.Data.Link,
		Filename: unlocked.Data.Filename,
		Size:     unlocked.Data.Filesize,
		Provider: ProviderAllDebrid,
	}, nil
}

// -----------------------------------------------------------------------------
// 4. Premiumize
// -----------------------------------------------------------------------------
type Premiumize struct {
	baseURL string
	http    httpClient
}

func NewPremiumize(baseURL string) *Premiumize {
	if baseURL == "" {
		baseURL = "https://www.premiumize.me/api"
	}
	return &Premiumize{baseURL: strings.TrimRight(baseURL, "/"), http: newHTTPClient()}
}

func (p *Premiumize) Name() string { return ProviderPremiumize }

func (p *Premiumize) CheckAccount(ctx context.Context, apiKey string) (*AccountInfo, error) {
	var resp struct {
		Status       string `json:"status"`
		CustomerID   any    `json:"customer_id"`
		PremiumUntil int64  `json:"premium_until"`
	}
	u := p.baseURL + "/account/info?apikey=" + url.QueryEscape(apiKey)
	if err := p.http.doJSON(ctx, http.MethodGet, u, nil, nil, "", &resp); err != nil {
		return nil, err
	}
	if resp.Status != "success" && resp.Status != "" {
		return nil, fmt.Errorf("premiumize status: %s", resp.Status)
	}
	var exp *time.Time
	if resp.PremiumUntil > 0 {
		t := time.Unix(resp.PremiumUntil, 0).UTC()
		exp = &t
	}
	return &AccountInfo{
		Status:    "premium",
		Username:  fmt.Sprint(resp.CustomerID),
		ExpiresAt: exp,
	}, nil
}

func (p *Premiumize) CheckCached(ctx context.Context, apiKey string, infoHashes []string) (map[string]bool, error) {
	out := make(map[string]bool, len(infoHashes))
	if len(infoHashes) == 0 {
		return out, nil
	}
	q := url.Values{"apikey": {apiKey}}
	for _, h := range infoHashes {
		q.Add("items[]", h)
	}
	var resp struct {
		Response []bool `json:"response"`
	}
	if err := p.http.doJSON(ctx, http.MethodGet, p.baseURL+"/cache/check?"+q.Encode(), nil, nil, "", &resp); err != nil {
		return nil, err
	}
	for i, h := range infoHashes {
		if i < len(resp.Response) && resp.Response[i] {
			out[strings.ToLower(h)] = true
		}
	}
	return out, nil
}

func (p *Premiumize) ResolveInfoHash(ctx context.Context, apiKey, infoHash string, fileIdx int, filename string) (*ResolvedFile, error) {
	form := url.Values{"src": {MagnetURI(infoHash)}}
	var resp struct {
		Status  string `json:"status"`
		Content []struct {
			Path string `json:"path"`
			Size int64  `json:"size"`
			Link string `json:"link"`
		} `json:"content"`
	}
	u := p.baseURL + "/transfer/directdl?apikey=" + url.QueryEscape(apiKey)
	if err := p.http.doJSON(ctx, http.MethodPost, u, nil, strings.NewReader(form.Encode()), "application/x-www-form-urlencoded", &resp); err != nil {
		return nil, fmt.Errorf("premiumize directdl: %w", err)
	}
	if len(resp.Content) == 0 {
		return nil, errors.New("premiumize directdl returned no files")
	}
	candidates := make([]CandidateFile, 0, len(resp.Content))
	for i, c := range resp.Content {
		candidates = append(candidates, CandidateFile{
			Index: i,
			Name:  c.Path,
			Size:  c.Size,
			URL:   c.Link,
		})
	}
	chosen, _ := SelectVideoFile(candidates, fileIdx, filename)
	if chosen.URL == "" {
		return nil, errors.New("premiumize returned empty link")
	}
	return &ResolvedFile{
		URL:      chosen.URL,
		Filename: path.Base(chosen.Name),
		Size:     chosen.Size,
		Provider: ProviderPremiumize,
	}, nil
}

// -----------------------------------------------------------------------------
// 5. Debrid-Link
// -----------------------------------------------------------------------------
type DebridLink struct {
	baseURL string
	http    httpClient
}

func NewDebridLink(baseURL string) *DebridLink {
	if baseURL == "" {
		baseURL = "https://debrid-link.com/api/v2"
	}
	return &DebridLink{baseURL: strings.TrimRight(baseURL, "/"), http: newHTTPClient()}
}

func (p *DebridLink) Name() string { return ProviderDebridLink }

func (p *DebridLink) CheckAccount(ctx context.Context, apiKey string) (*AccountInfo, error) {
	var resp struct {
		Value struct {
			Username    string `json:"username"`
			AccountType int    `json:"accountType"`
			PremiumLeft int64  `json:"premiumLeft"`
		} `json:"value"`
	}
	err := p.http.doJSON(ctx, http.MethodGet, p.baseURL+"/account/infos", map[string]string{
		"Authorization": "Bearer " + apiKey,
	}, nil, "", &resp)
	if err != nil {
		return nil, err
	}
	status := "free"
	if resp.Value.AccountType > 0 || resp.Value.PremiumLeft > 0 {
		status = "premium"
	}
	var exp *time.Time
	if resp.Value.PremiumLeft > 0 {
		t := time.Now().Add(time.Duration(resp.Value.PremiumLeft) * time.Second).UTC()
		exp = &t
	}
	return &AccountInfo{
		Status:    status,
		Username:  resp.Value.Username,
		ExpiresAt: exp,
	}, nil
}

func (p *DebridLink) CheckCached(ctx context.Context, apiKey string, infoHashes []string) (map[string]bool, error) {
	out := make(map[string]bool, len(infoHashes))
	if len(infoHashes) == 0 {
		return out, nil
	}
	u := p.baseURL + "/seedbox/cached?url=" + url.QueryEscape(strings.Join(infoHashes, ","))
	var resp struct {
		Value map[string]json.RawMessage `json:"value"`
	}
	err := p.http.doJSON(ctx, http.MethodGet, u, map[string]string{
		"Authorization": "Bearer " + apiKey,
	}, nil, "", &resp)
	if err != nil {
		return nil, err
	}
	for k, v := range resp.Value {
		trimmed := strings.TrimSpace(string(v))
		if trimmed != "" && trimmed != "null" && trimmed != "false" {
			out[strings.ToLower(k)] = true
		}
	}
	return out, nil
}

func (p *DebridLink) ResolveInfoHash(ctx context.Context, apiKey, infoHash string, fileIdx int, filename string) (*ResolvedFile, error) {
	bodyBytes, _ := json.Marshal(map[string]any{
		"url":   MagnetURI(infoHash),
		"async": false,
	})
	var resp struct {
		Value struct {
			Files []struct {
				Name        string `json:"name"`
				Size        int64  `json:"size"`
				DownloadURL string `json:"downloadUrl"`
			} `json:"files"`
		} `json:"value"`
	}
	err := p.http.doJSON(ctx, http.MethodPost, p.baseURL+"/seedbox/add", map[string]string{
		"Authorization": "Bearer " + apiKey,
	}, bytes.NewReader(bodyBytes), "application/json", &resp)
	if err != nil {
		return nil, fmt.Errorf("debridlink add: %w", err)
	}
	if len(resp.Value.Files) == 0 {
		return nil, errors.New("debridlink returned no files")
	}
	candidates := make([]CandidateFile, 0, len(resp.Value.Files))
	for i, f := range resp.Value.Files {
		candidates = append(candidates, CandidateFile{
			Index: i,
			Name:  f.Name,
			Size:  f.Size,
			URL:   f.DownloadURL,
		})
	}
	chosen, _ := SelectVideoFile(candidates, fileIdx, filename)
	if chosen.URL == "" {
		return nil, errors.New("debridlink returned empty downloadUrl")
	}
	return &ResolvedFile{
		URL:      chosen.URL,
		Filename: chosen.Name,
		Size:     chosen.Size,
		Provider: ProviderDebridLink,
	}, nil
}

// -----------------------------------------------------------------------------
// 6. Offcloud
// -----------------------------------------------------------------------------
type Offcloud struct {
	baseURL string
	http    httpClient
}

func NewOffcloud(baseURL string) *Offcloud {
	if baseURL == "" {
		baseURL = "https://offcloud.com/api"
	}
	return &Offcloud{baseURL: strings.TrimRight(baseURL, "/"), http: newHTTPClient()}
}

func (p *Offcloud) Name() string { return ProviderOffcloud }

func (p *Offcloud) CheckAccount(ctx context.Context, apiKey string) (*AccountInfo, error) {
	var resp struct {
		Email          string `json:"email"`
		ExpirationDate string `json:"expirationDate"`
	}
	err := p.http.doJSON(ctx, http.MethodGet, p.baseURL+"/account/stats?key="+url.QueryEscape(apiKey), nil, nil, "", &resp)
	if err != nil {
		// Fallback to /account/info on alternate deployments.
		if err2 := p.http.doJSON(ctx, http.MethodGet, p.baseURL+"/account/info?key="+url.QueryEscape(apiKey), nil, nil, "", &resp); err2 != nil {
			return nil, err
		}
	}
	return &AccountInfo{
		Status:    "active",
		Username:  resp.Email,
		ExpiresAt: parseTimeFlexible(resp.ExpirationDate),
	}, nil
}

func (p *Offcloud) CheckCached(ctx context.Context, apiKey string, infoHashes []string) (map[string]bool, error) {
	out := make(map[string]bool, len(infoHashes))
	if len(infoHashes) == 0 {
		return out, nil
	}
	bodyBytes, _ := json.Marshal(map[string]any{"hashes": infoHashes})
	var resp struct {
		CachedItems []string `json:"cachedItems"`
	}
	if err := p.http.doJSON(ctx, http.MethodPost, p.baseURL+"/cache?key="+url.QueryEscape(apiKey), nil, bytes.NewReader(bodyBytes), "application/json", &resp); err != nil {
		return nil, err
	}
	for _, h := range resp.CachedItems {
		out[strings.ToLower(h)] = true
	}
	return out, nil
}

func (p *Offcloud) ResolveInfoHash(ctx context.Context, apiKey, infoHash string, fileIdx int, filename string) (*ResolvedFile, error) {
	bodyBytes, _ := json.Marshal(map[string]any{"url": MagnetURI(infoHash)})
	var resp struct {
		RequestID string `json:"requestId"`
		FileName  string `json:"fileName"`
		URL       string `json:"url"`
		IsDir     bool   `json:"isDirectory"`
	}
	if err := p.http.doJSON(ctx, http.MethodPost, p.baseURL+"/cloud?key="+url.QueryEscape(apiKey), nil, bytes.NewReader(bodyBytes), "application/json", &resp); err != nil {
		return nil, fmt.Errorf("offcloud cloud: %w", err)
	}
	if resp.URL != "" && !resp.IsDir && isVideoFile(resp.FileName) {
		return &ResolvedFile{
			URL:      resp.URL,
			Filename: resp.FileName,
			Provider: ProviderOffcloud,
		}, nil
	}
	if resp.RequestID == "" {
		return nil, errors.New("offcloud returned no requestId or playable url")
	}
	var links []string
	exploreURL := fmt.Sprintf("%s/cloud/explore/%s?key=%s", p.baseURL, url.PathEscape(resp.RequestID), url.QueryEscape(apiKey))
	if err := p.http.doJSON(ctx, http.MethodGet, exploreURL, nil, nil, "", &links); err != nil {
		return nil, fmt.Errorf("offcloud explore: %w", err)
	}
	if len(links) == 0 {
		return nil, errors.New("offcloud explore returned no files")
	}
	candidates := make([]CandidateFile, 0, len(links))
	for i, l := range links {
		candidates = append(candidates, CandidateFile{
			Index: i,
			Name:  path.Base(l),
			URL:   l,
		})
	}
	chosen, _ := SelectVideoFile(candidates, fileIdx, filename)
	return &ResolvedFile{
		URL:      chosen.URL,
		Filename: chosen.Name,
		Provider: ProviderOffcloud,
	}, nil
}

// -----------------------------------------------------------------------------
// 7. EasyDebrid
// -----------------------------------------------------------------------------
type EasyDebrid struct {
	baseURL string
	http    httpClient
}

func NewEasyDebrid(baseURL string) *EasyDebrid {
	if baseURL == "" {
		baseURL = "https://easydebrid.com/api/v1"
	}
	return &EasyDebrid{baseURL: strings.TrimRight(baseURL, "/"), http: newHTTPClient()}
}

func (p *EasyDebrid) Name() string { return ProviderEasyDebrid }

func (p *EasyDebrid) CheckAccount(ctx context.Context, apiKey string) (*AccountInfo, error) {
	var resp struct {
		ID        string `json:"id"`
		PaidUntil string `json:"paid_until"`
	}
	err := p.http.doJSON(ctx, http.MethodGet, p.baseURL+"/user/details", map[string]string{
		"Authorization": "Bearer " + apiKey,
	}, nil, "", &resp)
	if err != nil {
		return nil, err
	}
	return &AccountInfo{
		Status:    "active",
		Username:  resp.ID,
		ExpiresAt: parseTimeFlexible(resp.PaidUntil),
	}, nil
}

func (p *EasyDebrid) CheckCached(ctx context.Context, apiKey string, infoHashes []string) (map[string]bool, error) {
	out := make(map[string]bool, len(infoHashes))
	if len(infoHashes) == 0 {
		return out, nil
	}
	magnets := make([]string, len(infoHashes))
	for i, h := range infoHashes {
		magnets[i] = MagnetURI(h)
	}
	bodyBytes, _ := json.Marshal(map[string]any{"urls": magnets})
	var resp struct {
		Cached []bool `json:"cached"`
	}
	err := p.http.doJSON(ctx, http.MethodPost, p.baseURL+"/link/lookup", map[string]string{
		"Authorization": "Bearer " + apiKey,
	}, bytes.NewReader(bodyBytes), "application/json", &resp)
	if err != nil {
		return nil, err
	}
	for i, h := range infoHashes {
		if i < len(resp.Cached) && resp.Cached[i] {
			out[strings.ToLower(h)] = true
		}
	}
	return out, nil
}

func (p *EasyDebrid) ResolveInfoHash(ctx context.Context, apiKey, infoHash string, fileIdx int, filename string) (*ResolvedFile, error) {
	bodyBytes, _ := json.Marshal(map[string]any{"url": MagnetURI(infoHash)})
	var resp struct {
		Files []struct {
			Filename string `json:"filename"`
			Size     int64  `json:"size"`
			URL      string `json:"url"`
		} `json:"files"`
	}
	err := p.http.doJSON(ctx, http.MethodPost, p.baseURL+"/link/generate", map[string]string{
		"Authorization": "Bearer " + apiKey,
	}, bytes.NewReader(bodyBytes), "application/json", &resp)
	if err != nil {
		return nil, fmt.Errorf("easydebrid generate: %w", err)
	}
	if len(resp.Files) == 0 {
		return nil, errors.New("easydebrid returned no files")
	}
	candidates := make([]CandidateFile, 0, len(resp.Files))
	for i, f := range resp.Files {
		candidates = append(candidates, CandidateFile{
			Index: i,
			Name:  f.Filename,
			Size:  f.Size,
			URL:   f.URL,
		})
	}
	chosen, _ := SelectVideoFile(candidates, fileIdx, filename)
	if chosen.URL == "" {
		return nil, errors.New("easydebrid returned empty url")
	}
	return &ResolvedFile{
		URL:      chosen.URL,
		Filename: chosen.Name,
		Size:     chosen.Size,
		Provider: ProviderEasyDebrid,
	}, nil
}
