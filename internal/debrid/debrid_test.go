package debrid

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	gendb "github.com/divyam234/aether/gen/db"
)

func TestKeyCipherRoundTripAndTamper(t *testing.T) {
	c, err := NewKeyCipher("test-secret-key-32-chars")
	if err != nil {
		t.Fatalf("NewKeyCipher: %v", err)
	}
	enc, err := c.Encrypt("rd_secret_token_9876")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	got, err := c.Decrypt(enc)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if got != "rd_secret_token_9876" {
		t.Fatalf("got %q, want %q", got, "rd_secret_token_9876")
	}
	enc[len(enc)-1] ^= 0xff
	if _, err := c.Decrypt(enc); err == nil {
		t.Fatalf("expected error on tampered ciphertext")
	}
	if MaskKey("rd_secret_token_9876") != "••••9876" {
		t.Fatalf("unexpected mask: %s", MaskKey("rd_secret_token_9876"))
	}
	if MaskKey("ab") != "••••" {
		t.Fatalf("unexpected short mask: %s", MaskKey("ab"))
	}
}

func TestSelectVideoFile(t *testing.T) {
	files := []CandidateFile{
		{Index: 0, Name: "sample.mkv", Size: 500},
		{Index: 1, Name: "Movie.2025.2160p.mkv", Size: 10000},
		{Index: 2, Name: "Movie.2025.srt", Size: 200},
	}
	got, ok := SelectVideoFile(files, -1, "")
	if !ok || got.Index != 1 {
		t.Fatalf("largest non-sample expected index 1, got %+v", got)
	}
	got, ok = SelectVideoFile(files, 0, "")
	if !ok || got.Index != 0 {
		t.Fatalf("explicit fileIdx expected 0, got %+v", got)
	}
	got, ok = SelectVideoFile(files, -1, "movie.2025.2160p.mkv")
	if !ok || got.Index != 1 {
		t.Fatalf("filename match expected 1, got %+v", got)
	}
}

func TestAllSevenProviderAdapters(t *testing.T) {
	ctx := context.Background()
	writeJSON := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}

	// 1. Real-Debrid
	rdSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/user":
			writeJSON(w, map[string]any{"username": "rduser", "type": "premium", "expiration": "2027-01-01T00:00:00Z"})
		case "/torrents/addMagnet":
			writeJSON(w, map[string]any{"id": "tid1"})
		case "/torrents/info/tid1":
			writeJSON(w, map[string]any{
				"status": "downloaded",
				"links":  []string{"https://rd/link1"},
				"files":  []map[string]any{{"id": 1, "path": "/movie.mkv", "bytes": 999}},
			})
		case "/torrents/selectFiles/tid1":
			w.WriteHeader(http.StatusNoContent)
		case "/unrestrict/link":
			writeJSON(w, map[string]any{"download": "https://cdn.rd/movie.mkv", "filename": "movie.mkv", "filesize": 999})
		}
	}))
	defer rdSrv.Close()
	rd := NewRealDebrid(rdSrv.URL)
	if info, err := rd.CheckAccount(ctx, "k"); err != nil || info.Username != "rduser" {
		t.Fatalf("rd CheckAccount: %+v %v", info, err)
	}
	if res, err := rd.ResolveInfoHash(ctx, "k", "abc123", 0, ""); err != nil || res.URL != "https://cdn.rd/movie.mkv" {
		t.Fatalf("rd Resolve: %+v %v", res, err)
	}

	// 2. TorBox
	tbSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/user/me":
			writeJSON(w, map[string]any{"success": true, "data": map[string]any{"email": "tb@x", "plan": 1}})
		case "/torrents/checkcached":
			writeJSON(w, map[string]any{"data": map[string]any{"abc123": map[string]any{"name": "m"}}})
		case "/torrents/createtorrent":
			writeJSON(w, map[string]any{"data": map[string]any{"torrent_id": 42}})
		case "/torrents/mylist":
			writeJSON(w, map[string]any{"data": map[string]any{"download_finished": true, "files": []map[string]any{{"id": 7, "name": "m.mp4", "size": 500}}}})
		case "/torrents/requestdl":
			writeJSON(w, map[string]any{"data": "https://cdn.tb/m.mp4"})
		}
	}))
	defer tbSrv.Close()
	tb := NewTorBox(tbSrv.URL)
	if info, err := tb.CheckAccount(ctx, "k"); err != nil || info.Status != "premium" {
		t.Fatalf("tb CheckAccount: %+v %v", info, err)
	}
	if hits, err := tb.CheckCached(ctx, "k", []string{"abc123"}); err != nil || !hits["abc123"] {
		t.Fatalf("tb CheckCached: %+v %v", hits, err)
	}
	if res, err := tb.ResolveInfoHash(ctx, "k", "abc123", -1, ""); err != nil || res.URL != "https://cdn.tb/m.mp4" {
		t.Fatalf("tb Resolve: %+v %v", res, err)
	}

	// 3. AllDebrid
	adSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v4/user":
			writeJSON(w, map[string]any{
				"status": "success",
				"data":   map[string]any{"user": map[string]any{"username": "aduser", "isPremium": true, "premiumUntil": 1800000000}},
			})
		case "/v4/magnet/upload":
			writeJSON(w, map[string]any{
				"status": "success",
				"data":   map[string]any{"magnets": []map[string]any{{"id": 5, "ready": false}}},
			})
		case "/v4.1/magnet/status":
			writeJSON(w, map[string]any{
				"status": "success",
				"data":   map[string]any{"magnets": map[string]any{"id": 5, "status": "Ready", "statusCode": 4}},
			})
		case "/v4/magnet/files":
			if err := r.ParseForm(); err != nil || r.Form.Get("id[]") != "5" {
				t.Errorf("expected id[]=5, got %v (err=%v)", r.Form, err)
			}
			writeJSON(w, map[string]any{
				"status": "success",
				"data": map[string]any{
					"magnets": []map[string]any{
						{
							"id": 5,
							"files": []map[string]any{
								{
									"n": "Movie.2025",
									"e": []map[string]any{
										{"n": "sample.mkv", "s": 50, "l": "https://ad/sample"},
										{"n": "a.mkv", "s": 100, "l": "https://ad/1"},
									},
								},
							},
						},
					},
				},
			})
		case "/v4/link/unlock":
			if got := r.URL.Query().Get("link"); got != "https://ad/1" {
				t.Errorf("expected unlock link https://ad/1, got %q", got)
			}
			writeJSON(w, map[string]any{
				"status": "success",
				"data":   map[string]any{"link": "https://cdn.ad/a.mkv", "filename": "a.mkv", "filesize": 100},
			})
		default:
			t.Errorf("unexpected AllDebrid path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer adSrv.Close()
	ad := NewAllDebrid(adSrv.URL + "/v4")
	if info, err := ad.CheckAccount(ctx, "k"); err != nil || info.Username != "aduser" {
		t.Fatalf("ad CheckAccount: %+v %v", info, err)
	}
	if res, err := ad.ResolveInfoHash(ctx, "k", "abc123", -1, ""); err != nil || res.URL != "https://cdn.ad/a.mkv" {
		t.Fatalf("ad Resolve: %+v %v", res, err)
	}

	// 4. Premiumize
	pmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/account/info":
			writeJSON(w, map[string]any{"status": "success", "customer_id": "pm1", "premium_until": 1800000000})
		case "/cache/check":
			writeJSON(w, map[string]any{"response": []bool{true}})
		case "/transfer/directdl":
			writeJSON(w, map[string]any{"status": "success", "content": []map[string]any{{"path": "dir/p.mkv", "size": 200, "link": "https://cdn.pm/p.mkv"}}})
		}
	}))
	defer pmSrv.Close()
	pm := NewPremiumize(pmSrv.URL)
	if info, err := pm.CheckAccount(ctx, "k"); err != nil || info.Username != "pm1" {
		t.Fatalf("pm CheckAccount: %+v %v", info, err)
	}
	if hits, err := pm.CheckCached(ctx, "k", []string{"abc123"}); err != nil || !hits["abc123"] {
		t.Fatalf("pm CheckCached: %+v %v", hits, err)
	}
	if res, err := pm.ResolveInfoHash(ctx, "k", "abc123", -1, ""); err != nil || res.URL != "https://cdn.pm/p.mkv" {
		t.Fatalf("pm Resolve: %+v %v", res, err)
	}

	// 5. Debrid-Link
	dlSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/account/infos":
			writeJSON(w, map[string]any{"value": map[string]any{"username": "dluser", "accountType": 1, "premiumLeft": 3600}})
		case "/seedbox/cached":
			writeJSON(w, map[string]any{"value": map[string]any{"abc123": map[string]any{"name": "d"}}})
		case "/seedbox/add":
			writeJSON(w, map[string]any{"value": map[string]any{"files": []map[string]any{{"name": "d.mkv", "size": 300, "downloadUrl": "https://cdn.dl/d.mkv"}}}})
		}
	}))
	defer dlSrv.Close()
	dl := NewDebridLink(dlSrv.URL)
	if info, err := dl.CheckAccount(ctx, "k"); err != nil || info.Username != "dluser" {
		t.Fatalf("dl CheckAccount: %+v %v", info, err)
	}
	if hits, err := dl.CheckCached(ctx, "k", []string{"abc123"}); err != nil || !hits["abc123"] {
		t.Fatalf("dl CheckCached: %+v %v", hits, err)
	}
	if res, err := dl.ResolveInfoHash(ctx, "k", "abc123", -1, ""); err != nil || res.URL != "https://cdn.dl/d.mkv" {
		t.Fatalf("dl Resolve: %+v %v", res, err)
	}

	// 6. Offcloud
	ocSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/account/stats":
			writeJSON(w, map[string]any{"email": "oc@x", "expirationDate": "2027-01-01T00:00:00Z"})
		case r.URL.Path == "/cache":
			writeJSON(w, map[string]any{"cachedItems": []string{"abc123"}})
		case r.URL.Path == "/cloud":
			writeJSON(w, map[string]any{"requestId": "req1", "isDirectory": true})
		case strings.HasPrefix(r.URL.Path, "/cloud/explore/"):
			writeJSON(w, []string{"https://cdn.oc/o.mkv"})
		}
	}))
	defer ocSrv.Close()
	oc := NewOffcloud(ocSrv.URL)
	if info, err := oc.CheckAccount(ctx, "k"); err != nil || info.Username != "oc@x" {
		t.Fatalf("oc CheckAccount: %+v %v", info, err)
	}
	if hits, err := oc.CheckCached(ctx, "k", []string{"abc123"}); err != nil || !hits["abc123"] {
		t.Fatalf("oc CheckCached: %+v %v", hits, err)
	}
	if res, err := oc.ResolveInfoHash(ctx, "k", "abc123", -1, ""); err != nil || res.URL != "https://cdn.oc/o.mkv" {
		t.Fatalf("oc Resolve: %+v %v", res, err)
	}

	// 7. EasyDebrid
	edSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/user/details":
			writeJSON(w, map[string]any{"id": "ed1", "paid_until": "2027-01-01T00:00:00Z"})
		case "/link/lookup":
			writeJSON(w, map[string]any{"cached": []bool{true}})
		case "/link/generate":
			writeJSON(w, map[string]any{"files": []map[string]any{{"filename": "e.mkv", "size": 400, "url": "https://cdn.ed/e.mkv"}}})
		}
	}))
	defer edSrv.Close()
	ed := NewEasyDebrid(edSrv.URL)
	if info, err := ed.CheckAccount(ctx, "k"); err != nil || info.Username != "ed1" {
		t.Fatalf("ed CheckAccount: %+v %v", info, err)
	}
	if hits, err := ed.CheckCached(ctx, "k", []string{"abc123"}); err != nil || !hits["abc123"] {
		t.Fatalf("ed CheckCached: %+v %v", hits, err)
	}
	if res, err := ed.ResolveInfoHash(ctx, "k", "abc123", -1, ""); err != nil || res.URL != "https://cdn.ed/e.mkv" {
		t.Fatalf("ed Resolve: %+v %v", res, err)
	}
}

type stubProvider struct {
	name string
	err  error
	url  string
}

func (s stubProvider) Name() string { return s.name }
func (s stubProvider) CheckAccount(context.Context, string) (*AccountInfo, error) {
	return &AccountInfo{Status: "active"}, s.err
}
func (s stubProvider) CheckCached(context.Context, string, []string) (map[string]bool, error) {
	return map[string]bool{}, nil
}
func (s stubProvider) ResolveInfoHash(context.Context, string, string, int, string) (*ResolvedFile, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &ResolvedFile{URL: s.url, Provider: s.name}, nil
}

func TestManagerFallbackAndCache(t *testing.T) {
	m, err := NewManagerWithProviders(nil, "secret", map[string]Provider{
		ProviderRealDebrid: stubProvider{name: ProviderRealDebrid, err: errors.New("down")},
		ProviderTorBox:     stubProvider{name: ProviderTorBox, url: "https://tb/ok.mp4"},
	})
	if err != nil {
		t.Fatal(err)
	}
	k1, _, _ := m.EncryptKey("key1")
	k2, _, _ := m.EncryptKey("key2")
	accts := []gendb.DebridAccount{
		{Provider: ProviderRealDebrid, ApiKeyEncrypted: k1},
		{Provider: ProviderTorBox, ApiKeyEncrypted: k2},
	}
	res, err := m.ResolveWithAccounts(context.Background(), accts, "deadbeef", 0, "", "deadbeef:0:")
	if err != nil || res.URL != "https://tb/ok.mp4" || res.Provider != ProviderTorBox {
		t.Fatalf("fallback failed: %+v %v", res, err)
	}
}

func TestAllDebridErrorsAndReadyFastPath(t *testing.T) {
	ctx := context.Background()
	writeJSON := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}

	t.Run("CheckAccount surfaces HTTP 200 AUTH_BLOCKED error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{
				"status": "error",
				"error":  map[string]any{"code": "AUTH_BLOCKED", "message": "New IP blocked"},
			})
		}))
		defer srv.Close()
		ad := NewAllDebrid(srv.URL + "/v4")
		_, err := ad.CheckAccount(ctx, "k")
		if err == nil || !strings.Contains(err.Error(), "AUTH_BLOCKED") {
			t.Fatalf("expected AUTH_BLOCKED error, got %v", err)
		}
	})

	t.Run("upload surfaces top-level NO_SERVER error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{
				"status": "error",
				"error":  map[string]any{"code": "NO_SERVER", "message": "Servers are not allowed"},
			})
		}))
		defer srv.Close()
		ad := NewAllDebrid(srv.URL + "/v4")
		_, err := ad.ResolveInfoHash(ctx, "k", "abc123", -1, "")
		if err == nil || !strings.Contains(err.Error(), "NO_SERVER") {
			t.Fatalf("expected NO_SERVER error, got %v", err)
		}
	})

	t.Run("upload surfaces per-magnet MAGNET_INVALID_URI error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string]any{
				"status": "success",
				"data": map[string]any{
					"magnets": []map[string]any{
						{"error": map[string]any{"code": "MAGNET_INVALID_URI", "message": "Magnet is not valid"}},
					},
				},
			})
		}))
		defer srv.Close()
		ad := NewAllDebrid(srv.URL + "/v4")
		_, err := ad.ResolveInfoHash(ctx, "k", "abc123", -1, "")
		if err == nil || !strings.Contains(err.Error(), "MAGNET_INVALID_URI") {
			t.Fatalf("expected MAGNET_INVALID_URI error, got %v", err)
		}
	})

	t.Run("ready true skips v4.1 status endpoint", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/v4/magnet/upload":
				writeJSON(w, map[string]any{
					"status": "success",
					"data":   map[string]any{"magnets": []map[string]any{{"id": 9, "ready": true}}},
				})
			case "/v4.1/magnet/status":
				t.Errorf("status endpoint must not be called when upload returns ready=true")
				w.WriteHeader(http.StatusInternalServerError)
			case "/v4/magnet/files":
				writeJSON(w, map[string]any{
					"status": "success",
					"data": map[string]any{
						"magnets": []map[string]any{
							{
								"id":    9,
								"files": []map[string]any{{"n": "movie.mkv", "s": 2048, "l": "https://ad/m"}},
							},
						},
					},
				})
			case "/v4/link/unlock":
				writeJSON(w, map[string]any{
					"status": "success",
					"data":   map[string]any{"link": "https://cdn.ad/movie.mkv", "filename": "movie.mkv", "filesize": 2048},
				})
			default:
				t.Errorf("unexpected path: %s", r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer srv.Close()
		ad := NewAllDebrid(srv.URL + "/v4")
		res, err := ad.ResolveInfoHash(ctx, "k", "abc123", -1, "")
		if err != nil || res.URL != "https://cdn.ad/movie.mkv" {
			t.Fatalf("expected ready fast-path resolve, got %+v %v", res, err)
		}
	})

	t.Run("status array with terminal statusCode 7 fails fast on first attempt", func(t *testing.T) {
		statusCalls := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/v4/magnet/upload":
				writeJSON(w, map[string]any{
					"status": "success",
					"data":   map[string]any{"magnets": []map[string]any{{"id": 11, "ready": false}}},
				})
			case "/v4.1/magnet/status":
				statusCalls++
				writeJSON(w, map[string]any{
					"status": "success",
					"data": map[string]any{
						"magnets": []map[string]any{
							{"id": 11, "status": "Processing failed", "statusCode": 7},
						},
					},
				})
			default:
				t.Errorf("unexpected path: %s", r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer srv.Close()
		ad := NewAllDebrid(srv.URL + "/v4")
		_, err := ad.ResolveInfoHash(ctx, "k", "abc123", -1, "")
		if err == nil || !strings.Contains(err.Error(), "statusCode=7") {
			t.Fatalf("expected terminal statusCode=7 error, got %v", err)
		}
		if statusCalls != 1 {
			t.Fatalf("expected 1 status call (fail fast), got %d", statusCalls)
		}
	})

	t.Run("files surfaces per-magnet MAGNET_INVALID_ID with string id", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/v4/magnet/upload":
				writeJSON(w, map[string]any{
					"status": "success",
					"data":   map[string]any{"magnets": []map[string]any{{"id": 5, "ready": true}}},
				})
			case "/v4/magnet/files":
				writeJSON(w, map[string]any{
					"status": "success",
					"data": map[string]any{
						"magnets": []map[string]any{
							{
								"id":    "5",
								"error": map[string]any{"code": "MAGNET_INVALID_ID", "message": "This magnet ID does not exist"},
							},
						},
					},
				})
			default:
				t.Errorf("unexpected path: %s", r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer srv.Close()
		ad := NewAllDebrid(srv.URL + "/v4")
		_, err := ad.ResolveInfoHash(ctx, "k", "abc123", -1, "")
		if err == nil || !strings.Contains(err.Error(), "MAGNET_INVALID_ID") {
			t.Fatalf("expected MAGNET_INVALID_ID error, got %v", err)
		}
	})
}

func TestProxyValidationMaskingAndRouting(t *testing.T) {
	for _, valid := range []string{
		"",
		"http://proxy.local:8080",
		"https://alice:secret@proxy.local:8443",
		"socks5://127.0.0.1:1080",
		"socks5h://user:pass@127.0.0.1:1080",
	} {
		if _, err := ValidateAndParseProxyURL(valid); err != nil {
			t.Fatalf("expected valid proxy %q, got err: %v", valid, err)
		}
	}
	for _, invalid := range []string{
		"ftp://proxy.local:21",
		"proxy.local:8080",
		"http://",
		"http://alice:supersecret@proxy.local:8080\n",
	} {
		if _, err := ValidateAndParseProxyURL(invalid); err == nil {
			t.Fatalf("expected error for invalid proxy %q", invalid)
		} else if strings.Contains(err.Error(), "supersecret") {
			t.Fatalf("error leaked credentials: %v", err)
		}
	}
	if got := MaskProxyURL("http://alice:supersecret@proxy.local:8080"); got != "http://alice:••••@proxy.local:8080" {
		t.Fatalf("unexpected masked proxy URL: %q", got)
	}
	if got := MaskProxyURL("socks5://proxy.local:1080"); got != "socks5://proxy.local:1080" {
		t.Fatalf("unexpected unauth proxy URL: %q", got)
	}
	if got := MaskProxyURL("http://alice@proxy.local:8080"); got != "http://alice@proxy.local:8080" {
		t.Fatalf("unexpected user-only proxy URL: %q", got)
	}

	writeJSON := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v4/user":
			writeJSON(w, map[string]any{
				"status": "success",
				"data":   map[string]any{"user": map[string]any{"username": "proxied-ad", "isPremium": true}},
			})
		case "/v4/magnet/upload":
			writeJSON(w, map[string]any{
				"status": "success",
				"data":   map[string]any{"magnets": []map[string]any{{"id": 7, "ready": true}}},
			})
		case "/v4/magnet/files":
			writeJSON(w, map[string]any{
				"status": "success",
				"data": map[string]any{
					"magnets": []map[string]any{
						{"id": 7, "files": []map[string]any{{"n": "movie.mkv", "s": 1024, "l": "https://ad/f"}}},
					},
				},
			})
		case "/v4/link/unlock":
			writeJSON(w, map[string]any{
				"status": "success",
				"data":   map[string]any{"link": "https://cdn.ad/movie.mkv", "filename": "movie.mkv", "filesize": 1024},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer target.Close()

	wantProxyAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte("alice:pass123"))
	var proxyHits int
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Proxy-Authorization"); got != wantProxyAuth {
			t.Errorf("missing/bad Proxy-Authorization: %q", got)
			w.WriteHeader(http.StatusProxyAuthRequired)
			return
		}
		proxyHits++
		fwdReq, err := http.NewRequestWithContext(r.Context(), r.Method, r.RequestURI, r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		for k, vals := range r.Header {
			if strings.EqualFold(k, "Proxy-Authorization") || strings.EqualFold(k, "Proxy-Connection") {
				continue
			}
			for _, v := range vals {
				fwdReq.Header.Add(k, v)
			}
		}
		resp, err := http.DefaultTransport.RoundTrip(fwdReq)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		for k, vals := range resp.Header {
			for _, v := range vals {
				w.Header().Add(k, v)
			}
		}
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}))
	defer proxySrv.Close()

	parsedProxy, err := url.Parse(proxySrv.URL)
	if err != nil {
		t.Fatal(err)
	}
	parsedProxy.User = url.UserPassword("alice", "pass123")
	proxyURL := parsedProxy.String()

	mgr, err := NewManagerWithProviders(nil, "secret", map[string]Provider{
		ProviderAllDebrid: NewAllDebrid(target.URL + "/v4"),
	})
	if err != nil {
		t.Fatal(err)
	}
	encKey, _, err := mgr.EncryptKey("ad-key")
	if err != nil {
		t.Fatal(err)
	}
	encProxy, preview, err := mgr.EncryptProxyURL(proxyURL)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(preview, "alice:••••@") {
		t.Fatalf("expected masked preview, got %q", preview)
	}

	acct := gendb.DebridAccount{
		Provider:          ProviderAllDebrid,
		ApiKeyEncrypted:   encKey,
		ProxyUrlEncrypted: encProxy,
	}
	info, err := mgr.TestAccount(context.Background(), acct)
	if err != nil || info.Username != "proxied-ad" {
		t.Fatalf("TestAccount via proxy failed: %+v %v", info, err)
	}
	res, err := mgr.ResolveWithAccounts(context.Background(), []gendb.DebridAccount{acct}, "deadbeef", -1, "", "deadbeef:-1:")
	if err != nil || res.URL != "https://cdn.ad/movie.mkv" || res.ProxyURL != proxyURL {
		t.Fatalf("ResolveWithAccounts via proxy failed: %+v %v", res, err)
	}
	if proxyHits != 4 {
		t.Fatalf("expected 4 proxied requests (user + upload + files + unlock), got %d", proxyHits)
	}
}
