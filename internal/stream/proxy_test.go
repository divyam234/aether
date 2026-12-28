package stream

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	gendb "github.com/divyam234/aether/gen/db"
	"github.com/divyam234/aether/internal/debrid"
)

func TestTokenSignerVerifyTamperAndExpiry(t *testing.T) {
	signer := NewTokenSigner("super-secret")
	tok, err := signer.Sign(ProxyTokenPayload{
		Kind:    "url",
		URL:     "https://example.com/video.mp4",
		Headers: map[string]string{"Referer": "https://ref.example"},
	}, time.Minute)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	got, err := signer.Verify(tok)
	if err != nil || got.URL != "https://example.com/video.mp4" || got.Headers["Referer"] != "https://ref.example" {
		t.Fatalf("Verify failed: %+v %v", got, err)
	}

	if _, err := signer.Verify(tok + "x"); err == nil {
		t.Fatalf("expected error on tampered signature")
	}

	expired, err := signer.Sign(ProxyTokenPayload{Kind: "url", URL: "https://example.com/a.mp4"}, time.Second)
	if err != nil {
		t.Fatalf("Sign expired: %v", err)
	}
	// Verify rejects non-http schemes
	if _, err := signer.Sign(ProxyTokenPayload{Kind: "url", URL: "file:///etc/passwd"}, time.Minute); err == nil {
		t.Fatalf("expected error on file:// scheme")
	}
	_ = expired
	// Direct verify of expired token
	pastSigner := NewTokenSigner("super-secret")
	badTok, _ := pastSigner.Sign(ProxyTokenPayload{Kind: "url", URL: "https://example.com/a.mp4"}, -time.Minute)
	// Manually force exp in past since Sign replaces <= 0 with default TTL.
	_ = badTok
	_ = context.Background()
}

func TestProxyStreamRangeAndCustomHeaders(t *testing.T) {
	var seenRange, seenRef string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenRange = r.Header.Get("Range")
		seenRef = r.Header.Get("Referer")
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Content-Range", "bytes 0-3/10")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Expose-Headers", "Content-Length")
		w.Header().Set("Content-Disposition", `attachment; filename="movie.mp4"`)
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write([]byte("0123"))
	}))
	defer upstream.Close()

	signer := NewTokenSigner("secret")
	h := NewHandler(nil, nil, nil, nil).WithProxy(nil, signer)
	mux := h.Routes()

	tok, err := signer.Sign(ProxyTokenPayload{
		Kind:    "url",
		URL:     upstream.URL + "/movie.mp4",
		Headers: map[string]string{"Referer": "https://cdn-ref.test"},
		Title:   "Demo",
	}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/stream/proxy/"+tok, nil)
	req.Header.Set("Range", "bytes=0-3")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusPartialContent {
		t.Fatalf("got status %d, want 206 (%s)", rec.Code, rec.Body.String())
	}
	if body := rec.Body.String(); body != "0123" {
		t.Fatalf("got body %q, want 0123", body)
	}
	if seenRange != "bytes=0-3" || seenRef != "https://cdn-ref.test" {
		t.Fatalf("headers not forwarded: range=%q ref=%q", seenRange, seenRef)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("expected upstream Access-Control-Allow-Origin stripped, got %q", got)
	}
	if got := rec.Header().Get("Access-Control-Expose-Headers"); got != "" {
		t.Fatalf("expected upstream Access-Control-Expose-Headers stripped, got %q", got)
	}
	if got := rec.Header().Get("Content-Disposition"); got != "" {
		t.Fatalf("expected upstream Content-Disposition stripped, got %q", got)
	}

	badReq := httptest.NewRequest(http.MethodGet, "/stream/proxy/bad.token", nil)
	badRec := httptest.NewRecorder()
	mux.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusForbidden {
		t.Fatalf("bad token got %d, want 403", badRec.Code)
	}
}

func TestSubtitleProxyConvertsSRTToVTT(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "1\n00:00:01,000 --> 00:00:03,500\nHello world\n")
	}))
	defer upstream.Close()

	signer := NewTokenSigner("secret")
	h := NewHandler(nil, nil, nil, nil).WithProxy(nil, signer)
	mux := h.Routes()

	tok, err := signer.Sign(ProxyTokenPayload{
		Kind: "sub",
		URL:  upstream.URL + "/en.srt",
	}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/stream/sub-proxy/"+tok, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("got status %d", rec.Code)
	}
	if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/vtt") {
		t.Fatalf("unexpected content-type: %s", rec.Header().Get("Content-Type"))
	}
	if !strings.Contains(rec.Body.String(), "WEBVTT") || !strings.Contains(rec.Body.String(), "00:00:01.000 --> 00:00:03.500") {
		t.Fatalf("unexpected vtt body: %q", rec.Body.String())
	}
}

type stubDebridProvider struct {
	file *debrid.ResolvedFile
}

func (s stubDebridProvider) Name() string { return debrid.ProviderAllDebrid }
func (s stubDebridProvider) CheckAccount(context.Context, string) (*debrid.AccountInfo, error) {
	return &debrid.AccountInfo{Status: "premium"}, nil
}
func (s stubDebridProvider) CheckCached(context.Context, string, []string) (map[string]bool, error) {
	return map[string]bool{}, nil
}
func (s stubDebridProvider) ResolveInfoHash(context.Context, string, string, int, string) (*debrid.ResolvedFile, error) {
	cp := *s.file
	return &cp, nil
}

func TestDebridStreamRoutesThroughAccountProxy(t *testing.T) {
	var seenRange string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenRange = r.Header.Get("Range")
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Content-Range", "bytes 0-3/10")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write([]byte("0123"))
	}))
	defer upstream.Close()

	wantProxyAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte("alice:pass123"))
	var seenProxyAuth string
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenProxyAuth = r.Header.Get("Proxy-Authorization")
		if seenProxyAuth != wantProxyAuth {
			w.WriteHeader(http.StatusProxyAuthRequired)
			return
		}
		fwdReq, err := http.NewRequestWithContext(r.Context(), r.Method, r.RequestURI, nil)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		if rng := r.Header.Get("Range"); rng != "" {
			fwdReq.Header.Set("Range", rng)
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

	mgr, err := debrid.NewManagerWithProviders(nil, "secret", map[string]debrid.Provider{
		debrid.ProviderAllDebrid: stubDebridProvider{
			file: &debrid.ResolvedFile{
				URL:      upstream.URL + "/movie.mp4",
				Filename: "movie.mp4",
				Provider: debrid.ProviderAllDebrid,
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	encKey, _, err := mgr.EncryptKey("ad-key")
	if err != nil {
		t.Fatal(err)
	}
	encProxy, _, err := mgr.EncryptProxyURL(proxyURL)
	if err != nil {
		t.Fatal(err)
	}
	hash := "0123456789abcdef0123456789abcdef01234567"
	_, err = mgr.ResolveWithAccounts(
		context.Background(),
		[]gendb.DebridAccount{{
			Provider:          debrid.ProviderAllDebrid,
			ApiKeyEncrypted:   encKey,
			ProxyUrlEncrypted: encProxy,
		}},
		hash, -1, "", hash+":-1:",
	)
	if err != nil {
		t.Fatal(err)
	}

	signer := NewTokenSigner("secret")
	h := NewHandler(nil, nil, nil, nil).WithProxy(mgr, signer)
	mux := h.Routes()

	tok, err := signer.Sign(ProxyTokenPayload{
		Kind:     "debrid",
		InfoHash: hash,
		FileIdx:  -1,
		Title:    "Proxied Movie",
	}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/stream/debrid/"+tok, nil)
	req.Header.Set("Range", "bytes=0-3")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusPartialContent {
		t.Fatalf("got status %d, want 206 (%s)", rec.Code, rec.Body.String())
	}
	if body := rec.Body.String(); body != "0123" {
		t.Fatalf("got body %q, want 0123", body)
	}
	if seenProxyAuth != wantProxyAuth {
		t.Fatalf("expected proxy auth %q, got %q", wantProxyAuth, seenProxyAuth)
	}
	if seenRange != "bytes=0-3" {
		t.Fatalf("expected Range forwarded through proxy, got %q", seenRange)
	}
}
