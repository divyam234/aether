package media

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCachePutReserveAndPurgeOrphans(t *testing.T) {
	c, err := NewCache(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	key1, path1, err := c.PutBytes("thumbnails", "jpg", []byte("fake-jpeg-bytes-1"))
	if err != nil {
		t.Fatal(err)
	}
	_, path2, err := c.PutBytes("thumbnails", "jpg", []byte("fake-jpeg-bytes-2"))
	if err != nil {
		t.Fatal(err)
	}

	// Content-addressed deduplication
	key1Dup, _, err := c.PutBytes("thumbnails", "jpg", []byte("fake-jpeg-bytes-1"))
	if err != nil {
		t.Fatal(err)
	}
	if key1 != key1Dup {
		t.Fatalf("expected identical key for identical bytes: %s != %s", key1, key1Dup)
	}

	// Path traversal guard
	if p := c.Path("../../etc/passwd"); p != "" {
		t.Fatalf("expected empty path on traversal attempt, got %q", p)
	}

	// Purge orphans: keep only key1
	removed, err := c.PurgeOrphans(map[string]struct{}{key1: {}})
	if err != nil {
		t.Fatal(err)
	}
	if removed != 1 {
		t.Fatalf("removed = %d, want 1", removed)
	}
	if _, err := os.Stat(path1); err != nil {
		t.Fatalf("expected kept asset %s to exist: %v", path1, err)
	}
	if _, err := os.Stat(path2); !os.IsNotExist(err) {
		t.Fatalf("expected orphan asset %s to be deleted", path2)
	}
}

func TestExtractAccentColor(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	// Fill with dark background + vibrant Ice Cyan (#38BDF8) center
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			if x >= 16 && x < 48 && y >= 16 && y < 48 {
				img.Set(x, y, color.RGBA{R: 0x38, G: 0xBD, B: 0xF8, A: 0xFF})
			} else {
				img.Set(x, y, color.RGBA{R: 0x05, G: 0x05, B: 0x07, A: 0xFF})
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	got := ExtractAccentColor(buf.Bytes())
	if got != "#38BDF8" {
		t.Fatalf("ExtractAccentColor = %q, want #38BDF8", got)
	}
	if fallback := ExtractAccentColor([]byte("not-an-image")); fallback != "#FFFFFF" {
		t.Fatalf("fallback = %q, want #FFFFFF", fallback)
	}
}

func TestProberCGOAndTrickplay(t *testing.T) {
	ffmpegBin, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed in PATH to synthesize test fixture mp4")
	}

	tmp := t.TempDir()
	videoPath := filepath.Join(tmp, "Fixture.Movie.2024.1080p.HDR10.mp4")

	// Synthesize a 4-second H.264 + AAC test MP4 fixture (test setup only; production probing uses go-vidthumb CGO).
	cmd := exec.Command(ffmpegBin,
		"-y",
		"-f", "lavfi", "-i", "testsrc2=size=640x360:rate=24:duration=4",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=4",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-preset", "ultrafast",
		"-c:a", "aac", "-b:a", "64k",
		"-movflags", "+faststart",
		videoPath,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to generate test mp4 fixture: %v\n%s", err, string(out))
	}

	// Add a sidecar subtitle
	subPath := filepath.Join(tmp, "Fixture.Movie.2024.1080p.HDR10.en.srt")
	if err := os.WriteFile(subPath, []byte("1\n00:00:00,000 --> 00:00:02,000\nHello AETHER\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cache, err := NewCache(filepath.Join(tmp, "cache"))
	if err != nil {
		t.Fatal(err)
	}
	prober := NewProber(cache)

	// 1. In-process CGO ProbeFile via go-vidthumb
	probe, err := prober.ProbeFile(context.Background(), videoPath)
	if err != nil {
		t.Fatalf("ProbeFile failed: %v", err)
	}
	if probe.Container != "mp4" {
		t.Errorf("Container = %q, want mp4", probe.Container)
	}
	if probe.Video.Width != 640 || probe.Video.Height != 360 {
		t.Errorf("dimensions = %dx%d, want 640x360", probe.Video.Width, probe.Video.Height)
	}
	if probe.Video.Codec == "" {
		t.Errorf("expected non-empty video codec")
	}
	if probe.Duration < 3.0 {
		t.Errorf("Duration = %f, expected >= 3.0s", probe.Duration)
	}
	if probe.HDRFormat != "HDR10" {
		t.Errorf("HDRFormat = %q, want HDR10", probe.HDRFormat)
	}
	if len(probe.AudioTracks) == 0 {
		t.Errorf("expected at least 1 audio track")
	}

	// 2. Sidecar subtitle caching
	subs := prober.CacheSidecarSubtitles(videoPath)
	if len(subs) != 1 || subs[0].Language != "en" || !strings.HasPrefix(subs[0].CacheKey, "subtitles/") {
		t.Fatalf("unexpected cached subtitles: %+v", subs)
	}
	if _, err := os.Stat(cache.Path(subs[0].CacheKey)); err != nil {
		t.Fatalf("cached subtitle file missing: %v", err)
	}

	// 3. In-process CGO Trickplay Sprite + WebVTT + Thumbnail + Accent Color
	bundle, err := prober.GenerateThumbnailsAndTrickplay(context.Background(), "test-file-1", videoPath)
	if err != nil {
		t.Fatalf("GenerateThumbnailsAndTrickplay failed: %v", err)
	}
	if bundle.SpriteKey == "" || bundle.VTTKey == "" {
		t.Fatalf("expected sprite and vtt keys, got %+v", bundle)
	}
	if _, err := os.Stat(cache.Path(bundle.SpriteKey)); err != nil {
		t.Fatalf("sprite file missing: %v", err)
	}
	vttBytes, err := os.ReadFile(cache.Path(bundle.VTTKey))
	if err != nil || !strings.Contains(string(vttBytes), "WEBVTT") {
		t.Fatalf("invalid VTT output: err=%v content=%q", err, string(vttBytes))
	}
	if !strings.HasPrefix(bundle.AccentColor, "#") || len(bundle.AccentColor) != 7 {
		t.Fatalf("invalid AccentColor: %q", bundle.AccentColor)
	}
}
