package debrid

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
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
		case "/user":
			writeJSON(w, map[string]any{"data": map[string]any{"user": map[string]any{"username": "aduser", "isPremium": true, "premiumUntil": 1800000000}}})
		case "/magnet/upload":
			writeJSON(w, map[string]any{"data": map[string]any{"magnets": []map[string]any{{"id": 5}}}})
		case "/magnet/status":
			writeJSON(w, map[string]any{"data": map[string]any{"magnets": map[string]any{"statusCode": 4, "links": []map[string]any{{"link": "https://ad/1", "filename": "a.mkv", "size": 100}}}}})
		case "/link/unlock":
			writeJSON(w, map[string]any{"data": map[string]any{"link": "https://cdn.ad/a.mkv", "filename": "a.mkv", "filesize": 100}})
		}
	}))
	defer adSrv.Close()
	ad := NewAllDebrid(adSrv.URL)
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
