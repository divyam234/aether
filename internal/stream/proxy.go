package stream

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

var hopByHopHeaders = map[string]struct{}{
	"Connection":          {},
	"Keep-Alive":          {},
	"Proxy-Authenticate":  {},
	"Proxy-Authorization": {},
	"Te":                  {},
	"Trailers":            {},
	"Transfer-Encoding":   {},
	"Upgrade":             {},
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
	h.serveProxiedStream(w, r, payload.URL, payload.Headers, label, "remote_proxy")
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
	h.serveProxiedStream(w, r, resolved.URL, payload.Headers, label, "debrid")
}

func (h *Handler) serveProxiedStream(w http.ResponseWriter, r *http.Request, targetURL string, extraHeaders map[string]string, title, mode string) {
	if r.URL.Query().Get("remux") == "1" && r.Method == http.MethodGet {
		h.serveRemuxedStream(w, r, targetURL, true, extraHeaders, title, mode+"_remux")
		return
	}

	streamCtx, cancel := context.WithCancel(r.Context())
	defer cancel()

	req, err := http.NewRequestWithContext(streamCtx, r.Method, targetURL, nil)
	if err != nil {
		http.Error(w, "invalid upstream url", http.StatusBadRequest)
		return
	}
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

func buildRemuxArgs(input string, isRemote bool, extraHeaders map[string]string, startSec float64, audioIdx int) []string {
	if audioIdx < 0 {
		audioIdx = 0
	} else if audioIdx > 32 {
		audioIdx = 32
	}
	args := []string{
		"-hide_banner", "-loglevel", "error",
	}
	if isRemote {
		args = append(args, "-reconnect", "1", "-reconnect_streamed", "1", "-reconnect_delay_max", "5")
		if len(extraHeaders) > 0 {
			var hdrBuf strings.Builder
			for k, v := range extraHeaders {
				fmt.Fprintf(&hdrBuf, "%s: %s\r\n", k, v)
			}
			args = append(args, "-headers", hdrBuf.String())
		}
	}
	if startSec > 0 && !math.IsNaN(startSec) && !math.IsInf(startSec, 0) {
		args = append(args, "-ss", fmt.Sprintf("%.3f", startSec))
	}
	args = append(args,
		"-i", input,
		"-map", "0:v:0", "-map", fmt.Sprintf("0:a:%d?", audioIdx),
		"-c:v", "copy",
		"-c:a", "aac", "-b:a", "192k", "-ac", "2",
		"-movflags", "frag_keyframe+empty_moov+default_base_moof",
		"-f", "mp4", "pipe:1",
	)
	return args
}

func (h *Handler) serveRemuxedStream(w http.ResponseWriter, r *http.Request, targetURL string, isRemote bool, extraHeaders map[string]string, title, mode string) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		http.Error(w, "ffmpeg not available for remux", http.StatusNotImplemented)
		return
	}
	streamCtx, cancel := context.WithCancel(r.Context())
	defer cancel()

	var startSec float64
	if rawStart := strings.TrimSpace(r.URL.Query().Get("start")); rawStart != "" {
		if parsed, err := strconv.ParseFloat(rawStart, 64); err == nil && parsed > 0 && !math.IsNaN(parsed) && !math.IsInf(parsed, 0) {
			startSec = parsed
		}
	}
	audioIdx := 0
	if rawAudio := strings.TrimSpace(r.URL.Query().Get("audio")); rawAudio != "" {
		if parsed, err := strconv.Atoi(rawAudio); err == nil {
			audioIdx = parsed
		}
	}

	args := buildRemuxArgs(targetURL, isRemote, extraHeaders, startSec, audioIdx)

	cmd := exec.CommandContext(streamCtx, "ffmpeg", args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		http.Error(w, "remux pipe failed", http.StatusInternalServerError)
		return
	}
	if err := cmd.Start(); err != nil {
		http.Error(w, "remux start failed", http.StatusBadGateway)
		return
	}
	defer func() { _ = cmd.Wait() }()

	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Cache-Control", "no-store")

	streamID := uuid.NewString()
	var onBytes func(int64)
	if h.hub != nil {
		onBytes = h.hub.RegisterStreamWithCancel(streamID, uuid.Nil, title, r.RemoteAddr, mode, cancel)
		defer h.hub.UnregisterStream(streamID)
	}
	cw := &countingWriter{ResponseWriter: w, ctx: streamCtx, onWrite: onBytes}
	_, _ = io.Copy(cw, stdout)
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
