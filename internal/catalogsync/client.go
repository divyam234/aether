package catalogsync

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// SyncState is persisted by AETHER (e.g. in app_settings) between runs.
type SyncState struct {
	Epoch       string `json:"epoch"`
	ByteOffset  int64  `json:"byte_offset"`
	IndexETag   string `json:"index_etag,omitempty"`
	ShelvesETag string `json:"shelves_etag,omitempty"`
}

// SyncResult summarizes one Sync() pass.
type SyncResult struct {
	Mode           string // "noop" | "delta" | "bootstrap"
	State          SyncState
	RecordsApplied int
	BytesFetched   int64
	Index          *Index
	Shelves        *Shelves
}

// Client syncs aether-catalog.zst, index.json, and shelves.json over HTTP using
// ETag conditional requests and HTTP Range byte-offset streaming.
type Client struct {
	BaseURL    string
	HTTPClient *http.Client
}

func NewClient(baseURL string, httpClient *http.Client) *Client {
	if httpClient == nil {
		var transport *http.Transport
		if def, ok := http.DefaultTransport.(*http.Transport); ok {
			transport = def.Clone()
		} else {
			transport = &http.Transport{}
		}
		transport.DialContext = (&net.Dialer{
			Timeout:   15 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext
		transport.TLSHandshakeTimeout = 15 * time.Second
		transport.ResponseHeaderTimeout = 30 * time.Second
		// Rely on request context deadlines instead of a fixed total-body Timeout so
		// large multi-frame Zstd downloads plus Postgres batch upserts never abort at 5m.
		httpClient = &http.Client{Transport: transport}
	}
	return &Client{
		BaseURL:    strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		HTTPClient: httpClient,
	}
}

func (c *Client) FetchIndex(ctx context.Context, etag string) (*Index, string, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/index.json", nil)
	if err != nil {
		return nil, "", false, err
	}
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, "", false, fmt.Errorf("fetch index.json: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified {
		return nil, etag, true, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, "", false, fmt.Errorf("fetch index.json: status %d", resp.StatusCode)
	}
	var idx Index
	if err := json.NewDecoder(resp.Body).Decode(&idx); err != nil {
		return nil, "", false, fmt.Errorf("decode index.json: %w", err)
	}
	if idx.Asset == "" {
		idx.Asset = "aether-catalog.zst"
	}
	return &idx, resp.Header.Get("ETag"), false, nil
}

func (c *Client) FetchShelves(ctx context.Context, etag string) (*Shelves, string, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/shelves.json", nil)
	if err != nil {
		return nil, "", false, err
	}
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, "", false, fmt.Errorf("fetch shelves.json: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified {
		return nil, etag, true, nil
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, "", true, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, "", false, fmt.Errorf("fetch shelves.json: status %d", resp.StatusCode)
	}
	var s Shelves
	if err := json.NewDecoder(resp.Body).Decode(&s); err != nil {
		return nil, "", false, fmt.Errorf("decode shelves.json: %w", err)
	}
	return &s, resp.Header.Get("ETag"), false, nil
}

// Sync performs a conditional check on index.json and streams either the full
// catalog (on first boot or epoch compaction) or only the newly appended Zstd
// frames via HTTP Range, invoking apply for every decoded record.
func (c *Client) Sync(ctx context.Context, state SyncState, apply func(Record) error) (*SyncResult, error) {
	nextState := state
	res := &SyncResult{Mode: "noop", State: nextState}

	idx, idxETag, notMod, err := c.FetchIndex(ctx, state.IndexETag)
	if err != nil {
		return nil, err
	}
	if !notMod {
		res.Index = idx
		nextState.IndexETag = idxETag

		var startOffset int64
		var mode string
		switch {
		case state.Epoch == "" || state.Epoch != idx.Epoch || state.ByteOffset <= 0 || state.ByteOffset > idx.TotalBytes:
			startOffset = 0
			mode = "bootstrap"
		case state.ByteOffset == idx.TotalBytes:
			mode = "noop"
		default:
			startOffset = state.ByteOffset
			mode = "delta"
		}

		if mode != "noop" && idx.TotalBytes > 0 {
			endOffset := idx.TotalBytes - 1
			nRecords, nBytes, err := c.streamRange(ctx, idx.Asset, startOffset, endOffset, apply)
			if err != nil {
				return nil, err
			}
			res.Mode = mode
			res.RecordsApplied = nRecords
			res.BytesFetched = nBytes
			nextState.Epoch = idx.Epoch
			nextState.ByteOffset = idx.TotalBytes
		} else if idx.Epoch != "" {
			nextState.Epoch = idx.Epoch
		}
	}

	// Always check shelves.json conditionally (cheap ETag check; may update independently).
	shelves, shelvesETag, shelvesNotMod, err := c.FetchShelves(ctx, state.ShelvesETag)
	if err != nil {
		return nil, err
	}
	if !shelvesNotMod && shelves != nil {
		res.Shelves = shelves
		nextState.ShelvesETag = shelvesETag
	}

	res.State = nextState
	return res, nil
}

// FetchFrame streams a single specific frame from aether-catalog.zst by FrameMeta.ID.
func (c *Client) FetchFrame(ctx context.Context, idx *Index, frameID int, apply func(Record) error) (int, int64, error) {
	if idx == nil {
		return 0, 0, fmt.Errorf("index is nil")
	}
	for _, fm := range idx.Frames {
		if fm.ID == frameID {
			if fm.Len <= 0 {
				return 0, 0, nil
			}
			return c.streamRange(ctx, idx.Asset, fm.Offset, fm.Offset+fm.Len-1, apply)
		}
	}
	return 0, 0, fmt.Errorf("frame id %d not found in index", frameID)
}

type countingReader struct {
	r io.Reader
	n int64
}

func (cr *countingReader) Read(p []byte) (int, error) {
	n, err := cr.r.Read(p)
	cr.n += int64(n)
	return n, err
}

func (c *Client) streamRange(ctx context.Context, asset string, start, end int64, apply func(Record) error) (int, int64, error) {
	url := c.BaseURL + "/" + strings.TrimLeft(asset, "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, 0, err
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return 0, 0, fmt.Errorf("fetch range %d-%d: %w", start, end, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusPartialContent && !(start == 0 && resp.StatusCode == http.StatusOK) {
		return 0, 0, fmt.Errorf("unexpected status %d for range %d-%d", resp.StatusCode, start, end)
	}

	cr := &countingReader{r: resp.Body}
	count, err := ReadStream(cr, apply)
	if err != nil {
		return count, cr.n, err
	}
	return count, cr.n, nil
}
