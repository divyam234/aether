package stream

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/divyam234/aether/internal/debrid"
)

var hopByHopHeaders = map[string]struct{}{
	"Connection":                       {},
	"Keep-Alive":                       {},
	"Proxy-Authenticate":               {},
	"Proxy-Authorization":              {},
	"Te":                               {},
	"Trailers":                         {},
	"Transfer-Encoding":                {},
	"Upgrade":                          {},
	"Access-Control-Allow-Origin":      {},
	"Access-Control-Allow-Headers":     {},
	"Access-Control-Allow-Methods":     {},
	"Access-Control-Expose-Headers":    {},
	"Access-Control-Allow-Credentials": {},
	"Access-Control-Max-Age":           {},
	"Content-Disposition":              {},
}

func (h *Handler) handleProxyStream(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.authenticate(w, r); !ok {
		return
	}
	if h.signer == nil {
		http.Error(w, "stream proxy disabled", http.StatusServiceUnavailable)
		return
	}
	payload, err := h.signer.Verify(r.PathValue("token"))
	if err != nil || payload.Kind != "url" {
		http.Error(w, "invalid or expired stream token", http.StatusForbidden)
		return
	}
	label := payload.Title
	if label == "" {
		label = filepath.Base(payload.URL)
	}
	h.serveProxiedStream(w, r, payload.URL, payload.Headers, "", label, "remote_proxy")
}

func (h *Handler) handleDebridStream(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.authenticate(w, r); !ok {
		return
	}
	if h.signer == nil || h.debridMgr == nil {
		http.Error(w, "debrid proxy disabled", http.StatusServiceUnavailable)
		return
	}
	payload, err := h.signer.Verify(r.PathValue("token"))
	if err != nil || payload.Kind != "debrid" {
		http.Error(w, "invalid or expired debrid token", http.StatusForbidden)
		return
	}
	resolved, err := h.debridMgr.Resolve(r.Context(), payload.InfoHash, payload.FileIdx, payload.Filename)
	if err != nil {
		http.Error(w, fmt.Sprintf("debrid resolve failed: %v", err), http.StatusBadGateway)
		return
	}
	label := payload.Title
	if label == "" {
		label = resolved.Filename
	}
	if label == "" {
		label = payload.InfoHash
	}
	h.serveProxiedStream(w, r, resolved.URL, payload.Headers, resolved.ProxyURL, label, "debrid")
}

func (h *Handler) serveProxiedStream(w http.ResponseWriter, r *http.Request, targetURL string, extraHeaders map[string]string, proxyURL, title, mode string) {
	streamCtx, cancel := context.WithCancel(r.Context())
	defer cancel()

	if proxyURL != "" {
		parsed, err := debrid.ValidateAndParseProxyURL(proxyURL)
		if err != nil {
			http.Error(w, "invalid debrid proxy url", http.StatusBadGateway)
			return
		}
		streamCtx = debrid.WithProxyURL(streamCtx, parsed)
	}

	req, err := http.NewRequestWithContext(streamCtx, r.Method, targetURL, nil)
	if err != nil {
		http.Error(w, "invalid upstream url", http.StatusBadRequest)
		return
	}
	req.Header.Set("User-Agent", "AETHER/1.0")
	for k, v := range extraHeaders {
		if strings.TrimSpace(k) != "" {
			req.Header.Set(k, v)
		}
	}
	if rng := r.Header.Get("Range"); rng != "" {
		req.Header.Set("Range", rng)
	}
	if ifRng := r.Header.Get("If-Range"); ifRng != "" {
		req.Header.Set("If-Range", ifRng)
	}

	client := h.proxyClient
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		http.Error(w, "upstream stream failed", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	for k, vals := range resp.Header {
		if _, skip := hopByHopHeaders[http.CanonicalHeaderKey(k)]; skip {
			continue
		}
		for _, v := range vals {
			w.Header().Add(k, v)
		}
	}
	if w.Header().Get("Accept-Ranges") == "" {
		w.Header().Set("Accept-Ranges", "bytes")
	}
	if u, parseErr := url.Parse(targetURL); parseErr == nil {
		if ct := contentTypeForExt(filepath.Ext(u.Path)); ct != "" && (w.Header().Get("Content-Type") == "" || w.Header().Get("Content-Type") == "application/octet-stream") {
			w.Header().Set("Content-Type", ct)
		}
	}

	w.WriteHeader(resp.StatusCode)
	if r.Method == http.MethodHead {
		return
	}

	streamID := uuid.NewString()
	var onBytes func(int64)
	if h.hub != nil {
		onBytes = h.hub.RegisterStreamWithCancel(streamID, uuid.Nil, title, r.RemoteAddr, mode, cancel)
		defer h.hub.UnregisterStream(streamID)
	}
	cw := &countingWriter{ResponseWriter: w, ctx: streamCtx, onWrite: onBytes}
	_, _ = io.Copy(cw, resp.Body)
}

func (h *Handler) handleSubtitleProxy(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.authenticate(w, r); !ok {
		return
	}
	if h.signer == nil {
		http.Error(w, "subtitle proxy disabled", http.StatusServiceUnavailable)
		return
	}
	payload, err := h.signer.Verify(r.PathValue("token"))
	if err != nil || payload.Kind != "sub" {
		http.Error(w, "invalid or expired subtitle token", http.StatusForbidden)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, payload.URL, nil)
	if err != nil {
		http.Error(w, "invalid subtitle url", http.StatusBadRequest)
		return
	}
	req.Header.Set("User-Agent", "AETHER/1.0")
	for k, v := range payload.Headers {
		if strings.TrimSpace(k) != "" {
			req.Header.Set(k, v)
		}
	}
	client := h.proxyClient
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		http.Error(w, "upstream subtitle failed", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		http.Error(w, fmt.Sprintf("upstream subtitle status %d", resp.StatusCode), http.StatusBadGateway)
		return
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 5<<20))
	if err != nil {
		http.Error(w, "read subtitle failed", http.StatusBadGateway)
		return
	}

	lowerPath := strings.ToLower(payload.URL)
	if u, parseErr := url.Parse(payload.URL); parseErr == nil {
		lowerPath = strings.ToLower(u.Path)
	}
	if strings.HasSuffix(lowerPath, ".ass") || strings.HasSuffix(lowerPath, ".ssa") {
		w.Header().Set("Content-Type", "text/x-ssa; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(raw)
		return
	}

	vtt := ConvertSRTToWebVTT(string(raw))
	w.Header().Set("Content-Type", "text/vtt; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write([]byte(vtt))
}
