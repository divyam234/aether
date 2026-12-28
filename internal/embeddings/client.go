package embeddings

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

type Client struct {
	batchClient *http.Client
	queryClient *http.Client
}

func NewClient() *Client {
	return &Client{
		batchClient: &http.Client{Timeout: 15 * time.Second},
		queryClient: &http.Client{Timeout: 5 * time.Second},
	}
}

func NormalizeEndpointURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("embedding endpoint URL is required")
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("invalid embedding URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("embedding URL must use http or https")
	}
	if u.Host == "" {
		return "", fmt.Errorf("embedding URL missing host")
	}
	p := strings.TrimRight(u.Path, "/")
	switch {
	case p == "":
		u.Path = "/v1/embeddings"
	case p == "/v1":
		u.Path = "/v1/embeddings"
	}
	return u.String(), nil
}

func (c *Client) Embed(ctx context.Context, endpointURL, model, apiKey string, inputs []string) ([][]float32, error) {
	if len(inputs) == 0 {
		return nil, nil
	}
	target, err := NormalizeEndpointURL(endpointURL)
	if err != nil {
		return nil, err
	}
	payload := map[string]any{
		"model": model,
		"input": inputs,
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if strings.TrimSpace(apiKey) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiKey))
	}

	httpClient := c.batchClient
	if len(inputs) == 1 {
		httpClient = c.queryClient
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("embedding server returned status %d", resp.StatusCode)
	}

	var decoded struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		return nil, err
	}
	if len(decoded.Data) != len(inputs) {
		return nil, fmt.Errorf("embedding count mismatch: expected %d, got %d", len(inputs), len(decoded.Data))
	}
	sort.Slice(decoded.Data, func(i, j int) bool { return decoded.Data[i].Index < decoded.Data[j].Index })

	out := make([][]float32, len(decoded.Data))
	for i, d := range decoded.Data {
		if len(d.Embedding) == 0 {
			return nil, fmt.Errorf("empty embedding vector at index %d", i)
		}
		out[i] = Normalize(d.Embedding)
	}
	return out, nil
}

func (c *Client) Test(ctx context.Context, endpointURL, model, apiKey string) (dims int, latencyMs int64, err error) {
	start := time.Now()
	vecs, err := c.Embed(ctx, endpointURL, model, apiKey, []string{FormatQueryForModel(model, "cyberpunk sci-fi thriller")})
	if err != nil {
		return 0, 0, err
	}
	if len(vecs) == 0 || len(vecs[0]) == 0 {
		return 0, 0, fmt.Errorf("provider returned empty embedding")
	}
	return len(vecs[0]), time.Since(start).Milliseconds(), nil
}
