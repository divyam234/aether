//go:build integration

package server_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"github.com/google/uuid"

	gendb "github.com/divyam234/aether/gen/db"
	"github.com/divyam234/aether/internal/config"
	appdb "github.com/divyam234/aether/internal/db"
	"github.com/divyam234/aether/internal/jobs"
	"github.com/divyam234/aether/internal/server"
)

func TestAetherBackendE2E(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; run via ./scripts/test-postgres.sh go test -v -race -tags=integration ./...")
	}
	ffmpegBin, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not found in PATH to synthesize test video fixtures")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	tmpDir := t.TempDir()
	cacheDir := filepath.Join(tmpDir, "cache")
	mediaDir := filepath.Join(tmpDir, "library")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("AETHER_OFFLINE_DISCOVERY", "1")
	const testSchema = "aether_e2e_test"
	cfg := config.Config{
		Addr:              ":0",
		DatabaseURL:       dbURL,
		DBSchema:          testSchema,
		CacheDir:          cacheDir,
		JWTSecret:         "integration-test-jwt-secret-key",
		AccessTokenTTL:    time.Hour,
		RefreshTokenTTL:   24 * time.Hour,
		AddonTimeout:      600 * time.Millisecond, // fast timeout for slow-addon isolation test
		StreamCacheTTL:    10 * time.Minute,
		MissingGraceHours: 72,
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	app, err := server.New(ctx, cfg, logger)
	if err != nil {
		t.Fatalf("server.New failed: %v", err)
	}
	defer func() {
		shutdownCtx, sc := context.WithTimeout(context.Background(), 10*time.Second)
		defer sc()
		app.Shutdown(shutdownCtx)
		if cleanupStore, cErr := appdb.Connect(context.Background(), dbURL); cErr == nil {
			_, _ = cleanupStore.Pool.Exec(context.Background(), `DROP SCHEMA IF EXISTS "`+testSchema+`" CASCADE`)
			cleanupStore.Close()
		}
		_ = gendb.ConfigureSchema(appdb.DefaultSchema)
	}()

	if err := app.StartBackground(ctx); err != nil {
		t.Fatalf("StartBackground failed: %v", err)
	}

	ts := httptest.NewServer(app.Handler)
	defer ts.Close()
	client := ts.Client()

	doJSON := func(method, path, token string, body any) (*http.Response, []byte) {
		t.Helper()
		var r io.Reader
		if body != nil {
			b, err := json.Marshal(body)
			if err != nil {
				t.Fatalf("marshal request: %v", err)
			}
			r = bytes.NewReader(b)
		}
		req, err := http.NewRequestWithContext(ctx, method, ts.URL+path, r)
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s failed: %v", method, path, err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp, raw
	}

	// -------------------------------------------------------------------------
	// 1. Health check
	// -------------------------------------------------------------------------
	t.Run("Health", func(t *testing.T) {
		resp, raw := doJSON(http.MethodGet, "/api/v1/health", "", nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("health status = %d body=%s", resp.StatusCode, string(raw))
		}
		var h struct {
			Status   string `json:"status"`
			Database string `json:"database"`
		}
		if err := json.Unmarshal(raw, &h); err != nil || h.Status != "ok" || h.Database != "ok" {
			t.Fatalf("unexpected health payload: %s", string(raw))
		}
	})

	// -------------------------------------------------------------------------
	// 2. Auth lifecycle, PIN profiles, & 4-digit TV Device Code Flow
	// -------------------------------------------------------------------------
	var accessToken, refreshToken, defaultProfileID string
	t.Run("AuthAndProfilesAndDeviceCode", func(t *testing.T) {
		// Register first user -> admin
		resp, raw := doJSON(http.MethodPost, "/api/v1/auth/register", "", map[string]any{
			"username": "admin",
			"email":    "admin@aether.local",
			"password": "password123",
		})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("register status = %d body=%s", resp.StatusCode, string(raw))
		}
		var reg struct {
			AccessToken  string `json:"accessToken"`
			RefreshToken string `json:"refreshToken"`
			User         struct {
				Role string `json:"role"`
			} `json:"user"`
			ActiveProfile struct {
				ID string `json:"id"`
			} `json:"activeProfile"`
		}
		if err := json.Unmarshal(raw, &reg); err != nil {
			t.Fatal(err)
		}
		if reg.User.Role != "admin" || reg.AccessToken == "" || reg.ActiveProfile.ID == "" {
			t.Fatalf("unexpected register response: %s", string(raw))
		}
		accessToken = reg.AccessToken
		refreshToken = reg.RefreshToken
		defaultProfileID = reg.ActiveProfile.ID

		// Login
		resp, raw = doJSON(http.MethodPost, "/api/v1/auth/login", "", map[string]any{
			"username": "admin",
			"password": "password123",
		})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("login status = %d body=%s", resp.StatusCode, string(raw))
		}

		// Refresh rotation
		resp, raw = doJSON(http.MethodPost, "/api/v1/auth/refresh", "", map[string]any{
			"refreshToken": refreshToken,
		})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("refresh status = %d body=%s", resp.StatusCode, string(raw))
		}
		// Reusing revoked refresh token must fail with 401
		resp, _ = doJSON(http.MethodPost, "/api/v1/auth/refresh", "", map[string]any{
			"refreshToken": refreshToken,
		})
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("reused refresh token status = %d, want 401", resp.StatusCode)
		}

		// /auth/me
		resp, _ = doJSON(http.MethodGet, "/api/v1/auth/me", accessToken, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("/auth/me status = %d, want 200", resp.StatusCode)
		}

		// Create PIN-protected profile
		resp, raw = doJSON(http.MethodPost, "/api/v1/profiles", accessToken, map[string]any{
			"name":        "Living Room",
			"accentColor": "#38BDF8",
			"pin":         "4242",
			"isKids":      false,
		})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("create profile status = %d body=%s", resp.StatusCode, string(raw))
		}
		var prof struct {
			ID     string `json:"id"`
			HasPin bool   `json:"hasPin"`
		}
		_ = json.Unmarshal(raw, &prof)
		if !prof.HasPin || prof.ID == "" {
			t.Fatalf("expected PIN profile, got %s", string(raw))
		}

		// Wrong PIN -> 403
		resp, _ = doJSON(http.MethodPost, "/api/v1/profiles/"+prof.ID+"/select", accessToken, map[string]any{
			"pin": "9999",
		})
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("wrong PIN status = %d, want 403", resp.StatusCode)
		}
		// Correct PIN -> 200
		resp, raw = doJSON(http.MethodPost, "/api/v1/profiles/"+prof.ID+"/select", accessToken, map[string]any{
			"pin": "4242",
		})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("correct PIN status = %d body=%s", resp.StatusCode, string(raw))
		}
		// Update profile PIN via Argon2id, verify new PIN works and old fails, then clear PIN
		resp, raw = doJSON(http.MethodPatch, "/api/v1/profiles/"+prof.ID, accessToken, map[string]any{
			"pin": "5678",
		})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("update profile PIN status = %d body=%s", resp.StatusCode, string(raw))
		}
		resp, _ = doJSON(http.MethodPost, "/api/v1/profiles/"+prof.ID+"/select", accessToken, map[string]any{"pin": "4242"})
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("old PIN after update status = %d, want 403", resp.StatusCode)
		}
		resp, raw = doJSON(http.MethodPost, "/api/v1/profiles/"+prof.ID+"/select", accessToken, map[string]any{"pin": "5678"})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("new PIN after update status = %d body=%s", resp.StatusCode, string(raw))
		}
		resp, raw = doJSON(http.MethodPatch, "/api/v1/profiles/"+prof.ID, accessToken, map[string]any{
			"pin": "",
		})
		if resp.StatusCode != http.StatusOK || strings.Contains(string(raw), `"hasPin":true`) {
			t.Fatalf("clear profile PIN failed: %d %s", resp.StatusCode, string(raw))
		}
		resp, raw = doJSON(http.MethodPost, "/api/v1/profiles/"+prof.ID+"/select", accessToken, map[string]any{})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("select profile after clearing PIN status = %d body=%s", resp.StatusCode, string(raw))
		}
		// Delete extra profile succeeds
		resp, _ = doJSON(http.MethodDelete, "/api/v1/profiles/"+prof.ID, accessToken, nil)
		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("delete profile status = %d, want 204", resp.StatusCode)
		}
		// Deleting last remaining profile fails with 400
		resp, _ = doJSON(http.MethodDelete, "/api/v1/profiles/"+defaultProfileID, accessToken, nil)
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("delete last profile status = %d, want 400", resp.StatusCode)
		}

		// 4-digit TV Device Code Flow
		resp, raw = doJSON(http.MethodPost, "/api/v1/auth/device/code", "", map[string]any{
			"deviceName": "Apple TV 4K",
		})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("startDeviceCode status = %d body=%s", resp.StatusCode, string(raw))
		}
		var dc struct {
			DeviceCode string `json:"deviceCode"`
			UserCode   string `json:"userCode"`
		}
		_ = json.Unmarshal(raw, &dc)
		if len(dc.UserCode) != 4 || dc.DeviceCode == "" {
			t.Fatalf("expected 4-digit userCode, got %s", string(raw))
		}

		// Poll -> pending
		resp, raw = doJSON(http.MethodPost, "/api/v1/auth/device/poll", "", map[string]any{
			"deviceCode": dc.DeviceCode,
		})
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"pending"`) {
			t.Fatalf("expected pending device poll, got %d %s", resp.StatusCode, string(raw))
		}

		// Authorize from authenticated user
		resp, raw = doJSON(http.MethodPost, "/api/v1/auth/device/authorize", accessToken, map[string]any{
			"userCode":  dc.UserCode,
			"profileId": defaultProfileID,
		})
		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("authorizeDeviceCode status = %d body=%s", resp.StatusCode, string(raw))
		}

		// Poll -> authorized with tokens
		resp, raw = doJSON(http.MethodPost, "/api/v1/auth/device/poll", "", map[string]any{
			"deviceCode": dc.DeviceCode,
		})
		var pollRes struct {
			Status string `json:"status"`
			Auth   struct {
				AccessToken string `json:"accessToken"`
			} `json:"auth"`
		}
		_ = json.Unmarshal(raw, &pollRes)
		if resp.StatusCode != http.StatusOK || pollRes.Status != "authorized" || pollRes.Auth.AccessToken == "" {
			t.Fatalf("expected authorized device poll with token, got %d %s", resp.StatusCode, string(raw))
		}
		// Second poll of consumed device code must return 404 (one-time redemption)
		resp, _ = doJSON(http.MethodPost, "/api/v1/auth/device/poll", "", map[string]any{
			"deviceCode": dc.DeviceCode,
		})
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("re-poll consumed device code status = %d, want 404", resp.StatusCode)
		}
		// Closed registration by default after first admin exists
		resp, _ = doJSON(http.MethodPost, "/api/v1/auth/register", "", map[string]any{
			"username": "intruder",
			"email":    "intruder@aether.local",
			"password": "password123",
		})
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("registration when closed status = %d, want 403", resp.StatusCode)
		}
	})

	// -------------------------------------------------------------------------
	// 3. Telemetry endpoint
	// -------------------------------------------------------------------------
	t.Run("ServerTelemetry", func(t *testing.T) {
		resp, raw := doJSON(http.MethodGet, "/api/v1/server/telemetry", accessToken, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("telemetry status = %d body=%s", resp.StatusCode, string(raw))
		}
		var tel struct {
			Goroutines       int32  `json:"goroutines"`
			MemoryTotalBytes uint64 `json:"memoryTotalBytes"`
		}
		if err := json.Unmarshal(raw, &tel); err != nil || tel.Goroutines <= 0 {
			t.Fatalf("unexpected telemetry: %s", string(raw))
		}
	})

	// -------------------------------------------------------------------------
	// 4. 4-Stage riverpro Scanning & Enrichment Pipeline + SSE + Move Detection
	// -------------------------------------------------------------------------
	moviePath := filepath.Join(mediaDir, "Interstellar.2014.IMAX.1080p.HDR10.mp4")
	deadpoolPath := filepath.Join(mediaDir, "Deadpool.2016.1080p.mp4")
	seriesPath := filepath.Join(mediaDir, "Severance.S01E01.1080p.mp4")
	seriesEp2Path := filepath.Join(mediaDir, "Severance.S01E02.1080p.mp4")
	generateTestMP4(t, ffmpegBin, moviePath)
	generateTestMP4(t, ffmpegBin, deadpoolPath)
	generateTestMP4(t, ffmpegBin, seriesPath)
	generateTestMP4(t, ffmpegBin, seriesEp2Path)

	subPath := filepath.Join(mediaDir, "Interstellar.2014.IMAX.1080p.HDR10.en.srt")
	if err := os.WriteFile(subPath, []byte("1\n00:00:00,000 --> 00:00:02,000\nDo not go gentle\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	interstellarNFO := `<?xml version="1.0" encoding="UTF-8"?>
<movie>
  <title>Interstellar</title>
  <tagline>Mankind was born on Earth. It was never meant to die here.</tagline>
  <plot>Explorers travel through a wormhole in space.</plot>
  <year>2014</year>
  <rating>8.7</rating>
  <mpaa>PG-13</mpaa>
  <genre>Sci-Fi</genre>
  <genre>Adventure</genre>
  <studio>Paramount</studio>
  <director>Christopher Nolan</director>
  <actor><name>Matthew McConaughey</name><role>Cooper</role><order>0</order></actor>
</movie>`
	if err := os.WriteFile(filepath.Join(mediaDir, "Interstellar.2014.IMAX.1080p.HDR10.nfo"), []byte(interstellarNFO), 0o644); err != nil {
		t.Fatal(err)
	}
	deadpoolNFO := `<?xml version="1.0" encoding="UTF-8"?>
<movie>
  <title>Deadpool</title>
  <plot>A wisecracking mercenary gets experimented on.</plot>
  <year>2016</year>
  <rating>8.0</rating>
  <mpaa>R</mpaa>
  <genre>Action</genre>
  <genre>Sci-Fi</genre>
  <studio>20th Century Fox</studio>
</movie>`
	if err := os.WriteFile(filepath.Join(mediaDir, "Deadpool.2016.1080p.nfo"), []byte(deadpoolNFO), 0o644); err != nil {
		t.Fatal(err)
	}

	var libraryID, movieID, deadpoolID, movieFileID, seriesID, ep1ID, ep2ID, vttURL, thumbURL string

	t.Run("FourStagePipelineAndSSE", func(t *testing.T) {
		// Connect to live SSE stream before triggering scan
		sseCtx, sseCancel := context.WithCancel(ctx)
		defer sseCancel()
		// Unauthenticated SSE must return 401
		unauthSSE, err := client.Get(ts.URL + "/stream/events")
		if err != nil {
			t.Fatalf("unauth SSE request failed: %v", err)
		}
		unauthSSE.Body.Close()
		if unauthSSE.StatusCode != http.StatusUnauthorized {
			t.Fatalf("unauth SSE status = %d, want 401", unauthSSE.StatusCode)
		}
		sseReq, _ := http.NewRequestWithContext(sseCtx, http.MethodGet, ts.URL+"/stream/events?token="+accessToken, nil)
		sseResp, err := client.Do(sseReq)
		if err != nil {
			t.Fatalf("SSE connect failed: %v", err)
		}
		defer sseResp.Body.Close()
		if ct := sseResp.Header.Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
			t.Fatalf("unexpected SSE Content-Type: %q", ct)
		}

		readyEvents := make(chan string, 16)
		go func() {
			sc := bufio.NewScanner(sseResp.Body)
			for sc.Scan() {
				line := sc.Text()
				if strings.HasPrefix(line, "event: library.item_ready") {
					readyEvents <- line
				}
			}
		}()

		// Create library
		resp, raw := doJSON(http.MethodPost, "/api/v1/libraries", accessToken, map[string]any{
			"name":     "NAS Media",
			"kind":     "mixed",
			"paths":    []string{mediaDir},
			"autoScan": false,
		})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("createLibrary status = %d body=%s", resp.StatusCode, string(raw))
		}
		var lib struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(raw, &lib)
		libraryID = lib.ID

		// Trigger scan
		resp, raw = doJSON(http.MethodPost, "/api/v1/libraries/"+libraryID+"/scan", accessToken, nil)
		if resp.StatusCode != http.StatusAccepted {
			t.Fatalf("triggerScan status = %d body=%s", resp.StatusCode, string(raw))
		}

		// Wait for all 4 files to complete the full 4-stage riverpro DAG and emit library.item_ready SSE
		gotReady := 0
		deadline := time.After(60 * time.Second)
		for gotReady < 4 {
			select {
			case <-readyEvents:
				gotReady++
			case <-deadline:
				t.Fatalf("timed out waiting for 4 library.item_ready SSE events (got %d)", gotReady)
			}
		}

		// List media and verify movies and series
		resp, raw = doJSON(http.MethodGet, "/api/v1/media", accessToken, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("listMedia status = %d body=%s", resp.StatusCode, string(raw))
		}
		var listRes struct {
			Items []struct {
				ID          string `json:"id"`
				Kind        string `json:"kind"`
				Title       string `json:"title"`
				AccentColor string `json:"accentColor"`
			} `json:"items"`
			Total int64 `json:"total"`
		}
		_ = json.Unmarshal(raw, &listRes)
		if listRes.Total != 3 {
			t.Fatalf("expected 3 media items, got %d (%s)", listRes.Total, string(raw))
		}
		for _, it := range listRes.Items {
			if !strings.HasPrefix(it.AccentColor, "#") {
				t.Errorf("missing accentColor on %s: %q", it.Title, it.AccentColor)
			}
			switch {
			case it.Kind == "movie" && it.Title == "Interstellar":
				movieID = it.ID
			case it.Kind == "movie" && it.Title == "Deadpool":
				deadpoolID = it.ID
			case it.Kind == "series":
				seriesID = it.ID
			}
		}
		if movieID == "" || deadpoolID == "" || seriesID == "" {
			t.Fatalf("expected Interstellar, Deadpool, and Severance, got %+v", listRes.Items)
		}

		// Verify movie detail (probed via go-vidthumb CGO, cached subtitle, trickplay)
		resp, raw = doJSON(http.MethodGet, "/api/v1/media/"+movieID, accessToken, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("getMediaDetail(movie) status = %d body=%s", resp.StatusCode, string(raw))
		}
		var mDetail struct {
			Files []struct {
				ID           string `json:"id"`
				FilePath     string `json:"filePath"`
				FileHash     string `json:"fileHash"`
				HDRFormat    string `json:"hdrFormat"`
				Edition      string `json:"edition"`
				ThumbnailURL string `json:"thumbnailUrl"`
				SpriteURL    string `json:"spriteUrl"`
				VTTURL       string `json:"vttUrl"`
				Video        struct {
					Codec  string `json:"codec"`
					Width  int32  `json:"width"`
					Height int32  `json:"height"`
				} `json:"video"`
				SubtitleTracks []struct {
					Language string `json:"language"`
					URL      string `json:"url"`
				} `json:"subtitleTracks"`
			} `json:"files"`
		}
		_ = json.Unmarshal(raw, &mDetail)
		if len(mDetail.Files) != 1 {
			t.Fatalf("expected 1 movie file, got %d", len(mDetail.Files))
		}
		mf := mDetail.Files[0]
		movieFileID = mf.ID
		vttURL = mf.VTTURL
		thumbURL = mf.ThumbnailURL
		if mf.Video.Width != 640 || mf.Video.Height != 360 || mf.Video.Codec == "" {
			t.Errorf("unexpected probed video spec: %+v", mf.Video)
		}
		if mf.HDRFormat != "HDR10" || mf.Edition != "IMAX" {
			t.Errorf("expected HDR10 + IMAX, got hdr=%q edition=%q", mf.HDRFormat, mf.Edition)
		}
		if mf.SpriteURL == "" || mf.VTTURL == "" || mf.ThumbnailURL == "" {
			t.Errorf("expected thumbnail/sprite/vtt URLs, got %+v", mf)
		}
		if len(mf.SubtitleTracks) != 1 || mf.SubtitleTracks[0].Language != "en" {
			t.Errorf("expected cached en subtitle, got %+v", mf.SubtitleTracks)
		}

		// Verify series detail (seasons + episodes)
		resp, raw = doJSON(http.MethodGet, "/api/v1/media/"+seriesID, accessToken, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("getMediaDetail(series) status = %d body=%s", resp.StatusCode, string(raw))
		}
		var sDetail struct {
			Seasons []struct {
				SeasonNumber int32 `json:"seasonNumber"`
				Episodes     []struct {
					ID            string `json:"id"`
					EpisodeNumber int32  `json:"episodeNumber"`
					Files         []struct {
						ID string `json:"id"`
					} `json:"files"`
				} `json:"episodes"`
			} `json:"seasons"`
		}
		_ = json.Unmarshal(raw, &sDetail)
		if len(sDetail.Seasons) != 1 || len(sDetail.Seasons[0].Episodes) != 2 || len(sDetail.Seasons[0].Episodes[0].Files) != 1 {
			t.Fatalf("unexpected series hierarchy: %s", string(raw))
		}
		for _, ep := range sDetail.Seasons[0].Episodes {
			if ep.EpisodeNumber == 1 {
				ep1ID = ep.ID
			} else if ep.EpisodeNumber == 2 {
				ep2ID = ep.ID
			}
		}
		if ep1ID == "" || ep2ID == "" {
			t.Fatalf("expected episode 1 and episode 2 IDs, got ep1=%q ep2=%q", ep1ID, ep2ID)
		}

		// Move/rename detection via partial xxHash64: move movie file into subdir & re-scan
		subDir := filepath.Join(mediaDir, "moved")
		if err := os.MkdirAll(subDir, 0o755); err != nil {
			t.Fatal(err)
		}
		movedMoviePath := filepath.Join(subDir, "Interstellar.2014.IMAX.1080p.HDR10.mp4")
		if err := os.Rename(moviePath, movedMoviePath); err != nil {
			t.Fatal(err)
		}
		moviePath = movedMoviePath

		resp, _ = doJSON(http.MethodPost, "/api/v1/libraries/"+libraryID+"/scan", accessToken, nil)
		if resp.StatusCode != http.StatusAccepted {
			t.Fatalf("rescan status = %d", resp.StatusCode)
		}

		// Poll DB via API until filePath reflects the moved location with the SAME file ID
		movedOK := false
		for range 40 {
			_, dRaw := doJSON(http.MethodGet, "/api/v1/media/"+movieID, accessToken, nil)
			var check struct {
				Files []struct {
					ID       string `json:"id"`
					FilePath string `json:"filePath"`
				} `json:"files"`
			}
			_ = json.Unmarshal(dRaw, &check)
			if len(check.Files) == 1 && check.Files[0].FilePath == movedMoviePath {
				if check.Files[0].ID != movieFileID {
					t.Fatalf("file ID changed on move: %s != %s", check.Files[0].ID, movieFileID)
				}
				movedOK = true
				break
			}
			time.Sleep(150 * time.Millisecond)
		}
		if !movedOK {
			t.Fatalf("expected move/rename detection to update filePath to %s", movedMoviePath)
		}
	})

	// -------------------------------------------------------------------------
	// 5. Full-Text (tsvector) + Fuzzy (pg_trgm) Search
	// -------------------------------------------------------------------------
	t.Run("SearchFullTextAndFuzzy", func(t *testing.T) {
		// Exact full-text
		resp, raw := doJSON(http.MethodGet, "/api/v1/search?q=Interstellar", accessToken, nil)
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), "Interstellar") {
			t.Fatalf("full-text search failed: %d %s", resp.StatusCode, string(raw))
		}
		// Typo fuzzy match via pg_trgm
		resp, raw = doJSON(http.MethodGet, "/api/v1/search?q=Interstelar", accessToken, nil)
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), "Interstellar") {
			t.Fatalf("fuzzy pg_trgm search failed: %d %s", resp.StatusCode, string(raw))
		}
		// Filtered by kind=series
		resp, raw = doJSON(http.MethodGet, "/api/v1/search?q=Severance&kind=series", accessToken, nil)
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), "Severance") {
			t.Fatalf("series search failed: %d %s", resp.StatusCode, string(raw))
		}
	})

	// -------------------------------------------------------------------------
	// 6. Unified Stream Resolver (Local NAS + Fast Stremio Addon + Slow Addon Timeout + Cache)
	// -------------------------------------------------------------------------
	t.Run("UnifiedStreamResolverAndAddons", func(t *testing.T) {
		var fastHits atomic.Int32
		fastAddon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/manifest.json":
				_, _ = w.Write([]byte(`{"id":"org.aether.mockfast","name":"MockFast Debrid","version":"1.2.0","description":"Fast test addon"}`))
			case "/stream/movie/tt0816692.json":
				fastHits.Add(1)
				_, _ = w.Write([]byte(`{"streams":[{"name":"MockFast 4K","title":"Interstellar 2160p Dolby Vision Remux","url":"https://cdn.example.invalid/interstellar.mkv"}]}`))
			default:
				http.NotFound(w, r)
			}
		}))
		defer fastAddon.Close()

		slowAddon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Path == "/manifest.json" {
				_, _ = w.Write([]byte(`{"id":"org.aether.mockslow","name":"MockSlow","version":"1.0.0"}`))
				return
			}
			select {
			case <-time.After(3 * time.Second):
			case <-r.Context().Done():
			}
		}))
		defer slowAddon.Close()

		// Attach IMDb external ID to movie
		_, err := app.Store.Pool.Exec(ctx, gendb.RenderSchema(`UPDATE /* TEMPLATE: schema */media_items SET external_ids = '{"imdb":"tt0816692"}'::jsonb WHERE id = $1`), movieID)
		if err != nil {
			t.Fatal(err)
		}

		// Register both Stremio HTTP addons
		resp, raw := doJSON(http.MethodPost, "/api/v1/addons", accessToken, map[string]any{
			"manifestUrl": fastAddon.URL + "/manifest.json",
			"priority":    10,
			"enabled":     true,
		})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("create fast addon status = %d body=%s", resp.StatusCode, string(raw))
		}
		var createdAddon struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(raw, &createdAddon)

		resp, raw = doJSON(http.MethodPost, "/api/v1/addons", accessToken, map[string]any{
			"manifestUrl": slowAddon.URL + "/manifest.json",
			"priority":    20,
			"enabled":     true,
		})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("create slow addon status = %d body=%s", resp.StatusCode, string(raw))
		}

		// Resolve streams: must aggregate Local NAS + Fast Addon and isolate Slow Addon within AddonTimeout
		start := time.Now()
		resp, raw = doJSON(http.MethodGet, "/api/v1/media/"+movieID+"/streams", accessToken, nil)
		elapsed := time.Since(start)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("resolveStreams status = %d body=%s", resp.StatusCode, string(raw))
		}
		if elapsed > 2*time.Second {
			t.Fatalf("resolveStreams took %v; slow addon timeout isolation failed", elapsed)
		}
		var sRes struct {
			Streams []struct {
				Origin       string `json:"origin"`
				ProviderName string `json:"providerName"`
				Score        int32  `json:"score"`
			} `json:"streams"`
		}
		_ = json.Unmarshal(raw, &sRes)
		if len(sRes.Streams) != 2 {
			t.Fatalf("expected 2 streams (local + fast addon), got %d: %s", len(sRes.Streams), string(raw))
		}
		if sRes.Streams[0].Origin != "local" || sRes.Streams[1].Origin != "addon" {
			t.Fatalf("expected local ranked before addon, got %+v", sRes.Streams)
		}

		// Second call must hit 10-min in-memory cache (fastHits stays 1)
		resp, _ = doJSON(http.MethodGet, "/api/v1/media/"+movieID+"/streams", accessToken, nil)
		if resp.StatusCode != http.StatusOK || fastHits.Load() != 1 {
			t.Fatalf("expected cached addon result (hits=%d)", fastHits.Load())
		}

		// PATCH and DELETE addon
		resp, raw = doJSON(http.MethodPatch, "/api/v1/addons/"+createdAddon.ID, accessToken, map[string]any{
			"enabled": false,
		})
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"enabled":false`) {
			t.Fatalf("patch addon failed: %d %s", resp.StatusCode, string(raw))
		}
		resp, _ = doJSON(http.MethodDelete, "/api/v1/addons/"+createdAddon.ID, accessToken, nil)
		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("delete addon status = %d, want 204", resp.StatusCode)
		}
	})

	// -------------------------------------------------------------------------
	// 7. Streaming Engine (/stream/* raw net/http: Range Direct Play, HLS, Cached Assets)
	// -------------------------------------------------------------------------
	t.Run("StreamingEngine", func(t *testing.T) {
		// Direct Play HTTP Range request
		// Unauthenticated direct stream must return 401
		unauthDirect, err := client.Get(ts.URL + "/stream/direct/" + movieFileID)
		if err != nil {
			t.Fatal(err)
		}
		unauthDirect.Body.Close()
		if unauthDirect.StatusCode != http.StatusUnauthorized {
			t.Fatalf("unauth direct stream status = %d, want 401", unauthDirect.StatusCode)
		}
		// Direct Play HTTP Range request (authenticated)
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/stream/direct/"+movieFileID, nil)
		req.Header.Set("Authorization", "Bearer "+accessToken)
		req.Header.Set("Range", "bytes=0-1023")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		rangeBytes, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusPartialContent {
			t.Fatalf("direct play Range status = %d, want 206", resp.StatusCode)
		}
		if len(rangeBytes) != 1024 {
			t.Fatalf("range bytes len = %d, want 1024", len(rangeBytes))
		}
		diskBytes, err := os.ReadFile(moviePath)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(rangeBytes, diskBytes[:1024]) {
			t.Fatalf("direct play Range bytes do not match disk bytes")
		}

		// HLS master & media playlist (with ?token= query param propagated)
		resp, err = client.Get(ts.URL + "/stream/hls/" + movieFileID + "/master.m3u8?token=" + accessToken)
		if err != nil {
			t.Fatal(err)
		}
		masterBody, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(masterBody), "#EXTM3U") || !strings.Contains(string(masterBody), "token=") {
			t.Fatalf("unexpected HLS master: %d %s", resp.StatusCode, string(masterBody))
		}

		resp, err = client.Get(ts.URL + "/stream/hls/" + movieFileID + "/index.m3u8?token=" + accessToken)
		if err != nil {
			t.Fatal(err)
		}
		idxBody, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(idxBody), "#EXT-X-ENDLIST") {
			t.Fatalf("unexpected HLS media playlist: %d %s", resp.StatusCode, string(idxBody))
		}

		// Cached VTT & Thumbnail assets with immutable Cache-Control
		for _, assetURL := range []string{vttURL, thumbURL} {
			resp, err = client.Get(ts.URL + assetURL)
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK || len(body) == 0 {
				t.Fatalf("asset %s failed: status=%d len=%d", assetURL, resp.StatusCode, len(body))
			}
			if !strings.Contains(resp.Header.Get("Cache-Control"), "immutable") {
				t.Errorf("asset %s missing immutable Cache-Control header", assetURL)
			}
		}
	})

	// -------------------------------------------------------------------------
	// 8. Playback Progress, Continue Watching, & Collections
	// -------------------------------------------------------------------------
	t.Run("PlaybackAndCollections", func(t *testing.T) {
		resp, raw := doJSON(http.MethodPut, "/api/v1/playback/progress", accessToken, map[string]any{
			"mediaItemId":     movieID,
			"positionSeconds": 120.5,
			"durationSeconds": 3600.0,
		})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("updatePlaybackProgress status = %d body=%s", resp.StatusCode, string(raw))
		}

		resp, raw = doJSON(http.MethodGet, "/api/v1/playback/continue-watching", accessToken, nil)
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), movieID) {
			t.Fatalf("continue-watching missing movie: %d %s", resp.StatusCode, string(raw))
		}

		// Create custom collection, add item, fetch, remove item
		resp, raw = doJSON(http.MethodPost, "/api/v1/collections", accessToken, map[string]any{
			"name":        "Sci-Fi Classics",
			"kind":        "custom",
			"description": "Best sci-fi",
		})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("createCollection status = %d body=%s", resp.StatusCode, string(raw))
		}
		var col struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(raw, &col)

		resp, _ = doJSON(http.MethodPost, "/api/v1/collections/"+col.ID+"/items", accessToken, map[string]any{
			"mediaItemId": movieID,
		})
		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("addCollectionItem status = %d, want 204", resp.StatusCode)
		}

		resp, raw = doJSON(http.MethodGet, "/api/v1/collections/"+col.ID, accessToken, nil)
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), movieID) {
			t.Fatalf("getCollection missing item: %d %s", resp.StatusCode, string(raw))
		}

		resp, _ = doJSON(http.MethodDelete, "/api/v1/collections/"+col.ID+"/items/"+movieID, accessToken, nil)
		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("removeCollectionItem status = %d, want 204", resp.StatusCode)
		}
		// Update & delete custom collection
		resp, raw = doJSON(http.MethodPatch, "/api/v1/collections/"+col.ID, accessToken, map[string]any{
			"name": "Sci-Fi Masterpieces",
		})
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), "Sci-Fi Masterpieces") {
			t.Fatalf("updateCollection failed: %d %s", resp.StatusCode, string(raw))
		}
		resp, _ = doJSON(http.MethodDelete, "/api/v1/collections/"+col.ID, accessToken, nil)
		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("deleteCollection status = %d, want 204", resp.StatusCode)
		}
	})

	// -------------------------------------------------------------------------
	// 9. Maintenance Cleanup (Orphan Cache GC)
	// -------------------------------------------------------------------------
	t.Run("MaintenanceOrphanCacheGC", func(t *testing.T) {
		_, orphanPath, err := app.Cache.PutBytes("thumbnails", "jpg", []byte("unreferenced-orphan-asset"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := app.Jobs.Client.Insert(ctx, jobs.MaintenanceCleanupArgs{}, nil); err != nil {
			t.Fatalf("insert maintenance job: %v", err)
		}

		purged := false
		for range 40 {
			if _, err := os.Stat(orphanPath); os.IsNotExist(err) {
				purged = true
				break
			}
			time.Sleep(150 * time.Millisecond)
		}
		if !purged {
			t.Fatalf("expected MaintenanceCleanupJob to purge orphan cache file %s", orphanPath)
		}
	})

	// -------------------------------------------------------------------------
	// 10. Rich Discovery: NFO Metadata, Credits, People, Genres, Similar, WebVTT Subtitles
	// -------------------------------------------------------------------------
	t.Run("RichDiscoveryAndSubtitles", func(t *testing.T) {
		resp, raw := doJSON(http.MethodGet, "/api/v1/media/"+movieID, accessToken, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("getMediaDetail status = %d body=%s", resp.StatusCode, string(raw))
		}
		var detail struct {
			Item struct {
				Tagline       string   `json:"tagline"`
				ContentRating string   `json:"contentRating"`
				Genres        []string `json:"genres"`
				Studios       []string `json:"studios"`
			} `json:"item"`
			Credits []struct {
				Person struct {
					ID   string `json:"id"`
					Name string `json:"name"`
				} `json:"person"`
				Role string `json:"role"`
			} `json:"credits"`
		}
		_ = json.Unmarshal(raw, &detail)
		if detail.Item.ContentRating != "PG-13" || !strings.Contains(detail.Item.Tagline, "Earth") {
			t.Fatalf("expected NFO metadata (PG-13 + tagline), got %+v", detail.Item)
		}
		if len(detail.Credits) < 2 {
			t.Fatalf("expected NFO credits (director + actor), got %+v", detail.Credits)
		}

		// People detail
		personID := detail.Credits[0].Person.ID
		resp, raw = doJSON(http.MethodGet, "/api/v1/people/"+personID, accessToken, nil)
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), movieID) {
			t.Fatalf("getPersonDetail failed: %d %s", resp.StatusCode, string(raw))
		}

		// Genres aggregation
		resp, raw = doJSON(http.MethodGet, "/api/v1/genres", accessToken, nil)
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"Sci-Fi"`) {
			t.Fatalf("listGenres failed: %d %s", resp.StatusCode, string(raw))
		}

		// Similar media (shared Sci-Fi genre -> Deadpool)
		resp, raw = doJSON(http.MethodGet, "/api/v1/media/"+movieID+"/similar", accessToken, nil)
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), deadpoolID) {
			t.Fatalf("getSimilarMedia missing Deadpool: %d %s", resp.StatusCode, string(raw))
		}

		// On-the-fly SRT -> WebVTT streaming
		vttResp, err := client.Get(ts.URL + "/stream/subtitles/" + movieFileID + "/0.vtt?token=" + accessToken)
		if err != nil {
			t.Fatal(err)
		}
		vttBody, _ := io.ReadAll(vttResp.Body)
		vttResp.Body.Close()
		if vttResp.StatusCode != http.StatusOK || !strings.Contains(vttResp.Header.Get("Content-Type"), "text/vtt") {
			t.Fatalf("subtitle VTT failed: status=%d ct=%q", vttResp.StatusCode, vttResp.Header.Get("Content-Type"))
		}
		if !strings.HasPrefix(string(vttBody), "WEBVTT") || !strings.Contains(string(vttBody), "00:00:00.000 --> 00:00:02.000") {
			t.Fatalf("unexpected WebVTT payload: %q", string(vttBody))
		}
	})

	// -------------------------------------------------------------------------
	// 11. Skip Segments & Transparent Playback Decision Engine
	// -------------------------------------------------------------------------
	t.Run("SegmentsAndPlaybackDecision", func(t *testing.T) {
		resp, raw := doJSON(http.MethodPut, "/api/v1/media/"+movieID+"/segments", accessToken, map[string]any{
			"segments": []map[string]any{
				{"kind": "intro", "title": "Opening", "startSeconds": 0, "endSeconds": 45},
				{"kind": "credits", "title": "End Credits", "startSeconds": 100, "endSeconds": 120},
			},
		})
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"intro"`) {
			t.Fatalf("replaceMediaSegments failed: %d %s", resp.StatusCode, string(raw))
		}

		resp, raw = doJSON(http.MethodGet, "/api/v1/media/"+movieID+"/segments", accessToken, nil)
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"credits"`) {
			t.Fatalf("listMediaSegments failed: %d %s", resp.StatusCode, string(raw))
		}

		// Direct Play when client supports h264 + aac + mp4
		resp, raw = doJSON(http.MethodPost, "/api/v1/media/"+movieID+"/playback-info", accessToken, map[string]any{
			"supportedVideoCodecs": []string{"h264"},
			"supportedAudioCodecs": []string{"aac"},
			"supportedContainers":  []string{"mp4"},
		})
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"direct_play"`) || !strings.Contains(string(raw), `"intro"`) {
			t.Fatalf("playback-info direct_play failed: %d %s", resp.StatusCode, string(raw))
		}

		// Direct Play when container is unsupported (handled client-side)
		resp, raw = doJSON(http.MethodPost, "/api/v1/media/"+movieID+"/playback-info", accessToken, map[string]any{
			"supportedVideoCodecs": []string{"h264"},
			"supportedAudioCodecs": []string{"aac"},
			"supportedContainers":  []string{"webm"},
		})
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"direct_play"`) {
			t.Fatalf("playback-info client-side direct_play failed: %d %s", resp.StatusCode, string(raw))
		}

		// HLS fallback when maxBitrate is tiny
		resp, raw = doJSON(http.MethodPost, "/api/v1/media/"+movieID+"/playback-info", accessToken, map[string]any{
			"supportedVideoCodecs": []string{"h264"},
			"supportedAudioCodecs": []string{"aac"},
			"supportedContainers":  []string{"mp4"},
			"maxBitrate":           1000,
		})
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"hls"`) {
			t.Fatalf("playback-info hls failed: %d %s", resp.StatusCode, string(raw))
		}
	})

	// -------------------------------------------------------------------------
	// 12. Mark Played, Next Up, Aggregated Home Hub & Smart Collections
	// -------------------------------------------------------------------------
	t.Run("MarkPlayedNextUpHomeAndSmartCollections", func(t *testing.T) {
		resp, raw := doJSON(http.MethodPost, "/api/v1/playback/played", accessToken, map[string]any{
			"mediaItemId": seriesID,
			"episodeId":   ep1ID,
			"played":      true,
		})
		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("markPlayed status = %d body=%s", resp.StatusCode, string(raw))
		}

		// Next Up must recommend Episode 2
		resp, raw = doJSON(http.MethodGet, "/api/v1/playback/next-up", accessToken, nil)
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), ep2ID) {
			t.Fatalf("getNextUp missing S01E02 (%s): %d %s", ep2ID, resp.StatusCode, string(raw))
		}

		// Aggregated Home Hub
		resp, raw = doJSON(http.MethodGet, "/api/v1/home", accessToken, nil)
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), ep2ID) || !strings.Contains(string(raw), movieID) {
			t.Fatalf("getHomeHub incomplete: %d %s", resp.StatusCode, string(raw))
		}

		// Smart Collection: Sci-Fi + HDR only -> must include Interstellar and exclude Deadpool (SDR)
		resp, raw = doJSON(http.MethodPost, "/api/v1/collections", accessToken, map[string]any{
			"name": "HDR Sci-Fi",
			"kind": "smart",
			"rules": map[string]any{
				"genres":  []string{"Sci-Fi"},
				"hdrOnly": true,
			},
		})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("create smart collection status = %d body=%s", resp.StatusCode, string(raw))
		}
		var smartCol struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(raw, &smartCol)

		resp, raw = doJSON(http.MethodGet, "/api/v1/collections/"+smartCol.ID, accessToken, nil)
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), movieID) || strings.Contains(string(raw), deadpoolID) {
			t.Fatalf("smart collection eval mismatch: %d %s", resp.StatusCode, string(raw))
		}
	})

	// -------------------------------------------------------------------------
	// 13. Metadata Edit, Lock, Refresh, Identify & Profile Parental Controls
	// -------------------------------------------------------------------------
	t.Run("MetadataManagementAndParentalControls", func(t *testing.T) {
		resp, raw := doJSON(http.MethodPatch, "/api/v1/media/"+movieID, accessToken, map[string]any{
			"tagline":        "Locked Custom Tagline",
			"metadataLocked": true,
		})
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), "Locked Custom Tagline") || !strings.Contains(string(raw), `"metadataLocked":true`) {
			t.Fatalf("patchMedia failed: %d %s", resp.StatusCode, string(raw))
		}

		resp, raw = doJSON(http.MethodPost, "/api/v1/media/"+movieID+"/refresh", accessToken, nil)
		if resp.StatusCode != http.StatusAccepted || !strings.Contains(string(raw), `"queued"`) {
			t.Fatalf("refreshMedia failed: %d %s", resp.StatusCode, string(raw))
		}

		resp, raw = doJSON(http.MethodPost, "/api/v1/media/"+movieID+"/identify", accessToken, map[string]any{
			"imdbId": "tt0816692",
			"query":  "Interstellar",
			"year":   2014,
		})
		if resp.StatusCode != http.StatusAccepted || !strings.Contains(string(raw), `"queued"`) {
			t.Fatalf("identifyMedia failed: %d %s", resp.StatusCode, string(raw))
		}

		// Create PG-13 restricted profile with playback preferences
		resp, raw = doJSON(http.MethodPost, "/api/v1/profiles", accessToken, map[string]any{
			"name":             "Teen Profile",
			"accentColor":      "#10B981",
			"isKids":           true,
			"maxContentRating": "PG-13",
			"preferences": map[string]any{
				"preferredAudioLang":    "en",
				"preferredSubtitleLang": "en",
				"autoSkipIntro":         true,
				"autoSkipCredits":       false,
				"autoPlayNext":          true,
				"directPlayOnly":        false,
			},
		})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("create restricted profile status = %d body=%s", resp.StatusCode, string(raw))
		}
		var teenProf struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(raw, &teenProf)

		// Patch profile preferences
		resp, raw = doJSON(http.MethodPatch, "/api/v1/profiles/"+teenProf.ID, accessToken, map[string]any{
			"maxContentRating": "PG-13",
			"preferences": map[string]any{
				"autoSkipIntro":   true,
				"autoSkipCredits": true,
				"autoPlayNext":    true,
				"directPlayOnly":  false,
			},
		})
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"PG-13"`) {
			t.Fatalf("patch profile failed: %d %s", resp.StatusCode, string(raw))
		}

		// Select restricted profile and verify R-rated Deadpool is filtered out everywhere
		resp, raw = doJSON(http.MethodPost, "/api/v1/profiles/"+teenProf.ID+"/select", accessToken, map[string]any{})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("select restricted profile status = %d body=%s", resp.StatusCode, string(raw))
		}
		var teenAuth struct {
			AccessToken string `json:"accessToken"`
		}
		_ = json.Unmarshal(raw, &teenAuth)

		resp, raw = doJSON(http.MethodGet, "/api/v1/media", teenAuth.AccessToken, nil)
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), movieID) || strings.Contains(string(raw), deadpoolID) {
			t.Fatalf("parental filter failed on /media: %d %s", resp.StatusCode, string(raw))
		}
		resp, raw = doJSON(http.MethodGet, "/api/v1/search?q=Deadpool", teenAuth.AccessToken, nil)
		if resp.StatusCode != http.StatusOK || strings.Contains(string(raw), deadpoolID) {
			t.Fatalf("parental filter failed on /search: %d %s", resp.StatusCode, string(raw))
		}
		resp, raw = doJSON(http.MethodGet, "/api/v1/home", teenAuth.AccessToken, nil)
		if resp.StatusCode != http.StatusOK || strings.Contains(string(raw), deadpoolID) {
			t.Fatalf("parental filter failed on /home: %d %s", resp.StatusCode, string(raw))
		}
		// Direct detail & stream resolution for R-rated Deadpool must return 403 for PG-13 profile
		resp, _ = doJSON(http.MethodGet, "/api/v1/media/"+deadpoolID, teenAuth.AccessToken, nil)
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("parental control on /media/{id} status = %d, want 403", resp.StatusCode)
		}
		resp, _ = doJSON(http.MethodGet, "/api/v1/media/"+deadpoolID+"/streams", teenAuth.AccessToken, nil)
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("parental control on /media/{id}/streams status = %d, want 403", resp.StatusCode)
		}
	})

	// -------------------------------------------------------------------------
	// 14. Watch Party (SyncPlay) & Admin Jobs / Kill Stream
	// -------------------------------------------------------------------------
	t.Run("WatchPartyAndAdminControls", func(t *testing.T) {
		resp, raw := doJSON(http.MethodPost, "/api/v1/watch-party", accessToken, map[string]any{
			"mediaItemId": movieID,
		})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("createWatchParty status = %d body=%s", resp.StatusCode, string(raw))
		}
		var wp struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(raw, &wp)
		if len(wp.Code) != 6 {
			t.Fatalf("expected 6-char watch party code, got %q", wp.Code)
		}

		resp, raw = doJSON(http.MethodPost, "/api/v1/watch-party/"+wp.Code+"/join", accessToken, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("joinWatchParty failed: %d %s", resp.StatusCode, string(raw))
		}

		resp, raw = doJSON(http.MethodPost, "/api/v1/watch-party/"+wp.Code+"/state", accessToken, map[string]any{
			"isPlaying":       true,
			"positionSeconds": 42.5,
			"playbackRate":    1.0,
		})
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"isPlaying":true`) {
			t.Fatalf("updateWatchPartyState failed: %d %s", resp.StatusCode, string(raw))
		}

		resp, raw = doJSON(http.MethodGet, "/api/v1/watch-party/"+wp.Code, accessToken, nil)
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), wp.Code) {
			t.Fatalf("getWatchParty failed: %d %s", resp.StatusCode, string(raw))
		}

		resp, _ = doJSON(http.MethodDelete, "/api/v1/watch-party/"+wp.Code+"/leave", accessToken, nil)
		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("leaveWatchParty status = %d, want 204", resp.StatusCode)
		}

		// Admin job queue visibility
		resp, raw = doJSON(http.MethodGet, "/api/v1/server/jobs?limit=10", accessToken, nil)
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"items"`) {
			t.Fatalf("listServerJobs failed: %d %s", resp.StatusCode, string(raw))
		}

		// Kill active stream: unknown stream -> 404; registered stream -> 204 + context canceled
		resp, _ = doJSON(http.MethodPost, "/api/v1/server/streams/nonexistent/stop", accessToken, nil)
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("stop unknown stream status = %d, want 404", resp.StatusCode)
		}
		streamCtx, streamCancel := context.WithCancel(ctx)
		defer streamCancel()
		app.Hub.RegisterStreamWithCancel("test-stream-kill", uuid.New(), "test.mp4", "127.0.0.1", "direct_play", streamCancel)
		resp, raw = doJSON(http.MethodPost, "/api/v1/server/streams/test-stream-kill/stop", accessToken, nil)
		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("stop active stream status = %d body=%s", resp.StatusCode, string(raw))
		}
		if streamCtx.Err() == nil {
			t.Fatalf("expected active stream context to be canceled on stop")
		}
	})

	// -------------------------------------------------------------------------
	// 15. RBAC, User Management, Library/Media CRUD, Password Change & Logout
	// -------------------------------------------------------------------------
	t.Run("RBACAndAdminCRUDAndSessionLifecycle", func(t *testing.T) {
		// Temporarily allow registration to create a non-admin member user
		app.Auth.SetAllowRegistration(true)
		resp, raw := doJSON(http.MethodPost, "/api/v1/auth/register", "", map[string]any{
			"username": "member1",
			"email":    "member1@aether.local",
			"password": "memberpassword",
		})
		app.Auth.SetAllowRegistration(false)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("register member status = %d body=%s", resp.StatusCode, string(raw))
		}
		var memberAuth struct {
			AccessToken  string `json:"accessToken"`
			RefreshToken string `json:"refreshToken"`
			User         struct {
				ID   string `json:"id"`
				Role string `json:"role"`
			} `json:"user"`
		}
		_ = json.Unmarshal(raw, &memberAuth)
		if memberAuth.User.Role != "member" {
			t.Fatalf("expected member role, got %q", memberAuth.User.Role)
		}

		// Member must receive 403 on admin-only routes
		for _, tc := range []struct {
			method string
			path   string
			body   any
		}{
			{http.MethodPost, "/api/v1/libraries/" + libraryID + "/scan", nil},
			{http.MethodPatch, "/api/v1/libraries/" + libraryID, map[string]any{"name": "Hacked"}},
			{http.MethodPost, "/api/v1/addons", map[string]any{"manifestUrl": "https://example.invalid/manifest.json"}},
			{http.MethodPut, "/api/v1/media/" + movieID + "/segments", map[string]any{"segments": []any{}}},
			{http.MethodDelete, "/api/v1/media/" + deadpoolID, nil},
			{http.MethodGet, "/api/v1/users", nil},
		} {
			r, _ := doJSON(tc.method, tc.path, memberAuth.AccessToken, tc.body)
			if r.StatusCode != http.StatusForbidden {
				t.Fatalf("member %s %s status = %d, want 403", tc.method, tc.path, r.StatusCode)
			}
		}

		// Cross-user device code profile authorization must fail with 403
		resp, raw = doJSON(http.MethodPost, "/api/v1/auth/device/code", "", map[string]any{"deviceName": "Rogue TV"})
		var rogueDC struct {
			UserCode string `json:"userCode"`
		}
		_ = json.Unmarshal(raw, &rogueDC)
		resp, _ = doJSON(http.MethodPost, "/api/v1/auth/device/authorize", memberAuth.AccessToken, map[string]any{
			"userCode":  rogueDC.UserCode,
			"profileId": defaultProfileID, // belongs to admin, not member1
		})
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("cross-user device code profile auth status = %d, want 403", resp.StatusCode)
		}

		// Admin user management: list, promote, delete
		resp, raw = doJSON(http.MethodGet, "/api/v1/users", accessToken, nil)
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), "member1") {
			t.Fatalf("listUsers failed: %d %s", resp.StatusCode, string(raw))
		}
		resp, raw = doJSON(http.MethodPatch, "/api/v1/users/"+memberAuth.User.ID+"/role", accessToken, map[string]any{"role": "admin"})
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"role":"admin"`) {
			t.Fatalf("updateUserRole failed: %d %s", resp.StatusCode, string(raw))
		}

		// Member change password & logout
		resp, _ = doJSON(http.MethodPost, "/api/v1/auth/password", memberAuth.AccessToken, map[string]any{
			"currentPassword": "memberpassword",
			"newPassword":     "newmemberpassword",
		})
		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("changePassword status = %d, want 204", resp.StatusCode)
		}
		// Refresh token from before password change must be revoked
		resp, _ = doJSON(http.MethodPost, "/api/v1/auth/refresh", "", map[string]any{
			"refreshToken": memberAuth.RefreshToken,
		})
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("refresh after password change status = %d, want 401", resp.StatusCode)
		}
		// Login with new password and logout
		resp, raw = doJSON(http.MethodPost, "/api/v1/auth/login", "", map[string]any{
			"username": "member1",
			"password": "newmemberpassword",
		})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("login with new password status = %d body=%s", resp.StatusCode, string(raw))
		}
		var newLogin struct {
			AccessToken  string `json:"accessToken"`
			RefreshToken string `json:"refreshToken"`
		}
		_ = json.Unmarshal(raw, &newLogin)
		resp, _ = doJSON(http.MethodPost, "/api/v1/auth/logout", newLogin.AccessToken, map[string]any{
			"refreshToken": newLogin.RefreshToken,
		})
		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("logout status = %d, want 204", resp.StatusCode)
		}
		resp, _ = doJSON(http.MethodPost, "/api/v1/auth/refresh", "", map[string]any{
			"refreshToken": newLogin.RefreshToken,
		})
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("refresh after logout status = %d, want 401", resp.StatusCode)
		}

		// Admin delete user
		resp, _ = doJSON(http.MethodDelete, "/api/v1/users/"+memberAuth.User.ID, accessToken, nil)
		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("deleteUser status = %d, want 204", resp.StatusCode)
		}

		// Admin update library & delete media item
		resp, raw = doJSON(http.MethodPatch, "/api/v1/libraries/"+libraryID, accessToken, map[string]any{
			"name": "Primary NAS",
		})
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), "Primary NAS") {
			t.Fatalf("updateLibrary failed: %d %s", resp.StatusCode, string(raw))
		}
		resp, _ = doJSON(http.MethodDelete, "/api/v1/media/"+deadpoolID, accessToken, nil)
		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("deleteMediaItem status = %d, want 204", resp.StatusCode)
		}
		resp, _ = doJSON(http.MethodGet, "/api/v1/media/"+deadpoolID, accessToken, nil)
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("get deleted media status = %d, want 404", resp.StatusCode)
		}
	})
}

func generateTestMP4(t *testing.T, ffmpegBin, outPath string) {
	t.Helper()
	cmd := exec.Command(ffmpegBin,
		"-y",
		"-f", "lavfi", "-i", "testsrc2=size=640x360:rate=24:duration=3",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=3",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-preset", "ultrafast",
		"-c:a", "aac", "-b:a", "64k",
		"-movflags", "+faststart",
		"-metadata", "title="+filepath.Base(outPath),
		outPath,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generateTestMP4(%s) failed: %v\n%s", outPath, err, fmt.Sprintf("%s", out))
	}
}
