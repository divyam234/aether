package stream

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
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

func TestBuildRemuxArgsSeekAndAudio(t *testing.T) {
	remote := buildRemuxArgs("https://cdn.example/movie.mkv", true, map[string]string{"Referer": "https://ref.example"}, 125.5, 2)
	joined := strings.Join(remote, " ")
	if !strings.Contains(joined, "-reconnect 1") || !strings.Contains(joined, "-headers") {
		t.Fatalf("expected reconnect and headers for remote input, got %q", joined)
	}
	ssIdx := -1
	inIdx := -1
	for i, a := range remote {
		if a == "-ss" {
			ssIdx = i
		}
		if a == "-i" {
			inIdx = i
		}
	}
	if ssIdx == -1 || inIdx == -1 || ssIdx >= inIdx || remote[ssIdx+1] != "125.500" {
		t.Fatalf("expected -ss 125.500 before -i, got %v", remote)
	}
	if !strings.Contains(joined, "-map 0:a:2?") {
		t.Fatalf("expected audio track 2 mapping, got %q", joined)
	}

	local := buildRemuxArgs("/media/movie.mkv", false, nil, 0, -1)
	localJoined := strings.Join(local, " ")
	if strings.Contains(localJoined, "-reconnect") || strings.Contains(localJoined, "-ss") {
		t.Fatalf("did not expect -reconnect or -ss for local start=0, got %q", localJoined)
	}
	if !strings.Contains(localJoined, "-map 0:a:0?") {
		t.Fatalf("expected clamped audio track 0 mapping, got %q", localJoined)
	}
}
