package media

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"

	previewer "github.com/divyam234/go-vidthumb"
)

type VideoSpec struct {
	Codec     string  `json:"codec"`
	Width     int     `json:"width"`
	Height    int     `json:"height"`
	FPS       float64 `json:"fps"`
	Bitrate   int64   `json:"bitrate"`
	HDRFormat string  `json:"hdr_format,omitempty"`
}

type AudioTrackSpec struct {
	Index    int    `json:"index"`
	Codec    string `json:"codec"`
	Language string `json:"language,omitempty"`
	Channels int    `json:"channels"`
	Title    string `json:"title,omitempty"`
}

type SubtitleTrackSpec struct {
	Index    int    `json:"index"`
	Codec    string `json:"codec"`
	Language string `json:"language,omitempty"`
	Title    string `json:"title,omitempty"`
	CacheKey string `json:"cache_key,omitempty"`
}

type ProbeResult struct {
	Container   string
	Resolution  string
	HDRFormat   string
	Bitrate     int64
	Duration    float64
	Video       VideoSpec
	AudioTracks []AudioTrackSpec
	Subtitles   []SubtitleTrackSpec
}

type ThumbnailBundle struct {
	ThumbnailKey string
	SpriteKey    string
	VTTKey       string
	AccentColor  string
}

type Prober struct {
	cache *Cache
}

func NewProber(cache *Cache) *Prober {
	previewer.SetLogLevel(previewer.LogLevelError)
	return &Prober{cache: cache}
}

// ProbeFile inspects a media file strictly in-process via go-vidthumb CGO (zero ffmpeg CLI).
func (p *Prober) ProbeFile(ctx context.Context, path string) (*ProbeResult, error) {
	info, err := previewer.ProbeFile(ctx, path)
	if err != nil {
		return nil, fmt.Errorf("go-vidthumb probe %s: %w", path, err)
	}

	container := strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
	res := resolutionLabel(info.Width, info.Height)
	hdr := inferHDRFromPath(path)

	audioTracks := []AudioTrackSpec{}
	if info.AudioCodec != "" {
		audioTracks = append(audioTracks, AudioTrackSpec{
			Index:    0,
			Codec:    info.AudioCodec,
			Language: "und",
			Channels: 2,
			Title:    strings.ToUpper(info.AudioCodec),
		})
	}

	sidecars := discoverSidecarSubtitles(path)
	for i := range sidecars {
		// Never persist raw local filesystem paths in CacheKey before CacheSidecarSubtitles caches them.
		sidecars[i].CacheKey = ""
	}

	return &ProbeResult{
		Container:  container,
		Resolution: res,
		HDRFormat:  hdr,
		Bitrate:    info.Bitrate,
		Duration:   info.Duration,
		Video: VideoSpec{
			Codec:     info.VideoCodec,
			Width:     info.Width,
			Height:    info.Height,
			FPS:       info.FPS,
			Bitrate:   info.Bitrate,
			HDRFormat: hdr,
		},
		AudioTracks: audioTracks,
		Subtitles:   sidecars,
	}, nil
}

// GenerateThumbnailsAndTrickplay uses go-vidthumb CGO to generate a primary JPEG thumbnail,
// trickplay sprite sheet, WebVTT index, and extracts the dominant vibrant accent color.
func (p *Prober) GenerateThumbnailsAndTrickplay(ctx context.Context, fileID, path string) (*ThumbnailBundle, error) {
	spriteKey, spritePath, err := p.cache.ReservePath("trickplay", fileID+"-sprite", "jpg")
	if err != nil {
		return nil, err
	}
	vttKey, vttPath, err := p.cache.ReservePath("trickplay", fileID+"-vtt", "vtt")
	if err != nil {
		return nil, err
	}

	spriteOpts := previewer.SpriteOptions{
		Enabled:     true,
		Columns:     5,
		Rows:        4,
		ThumbWidth:  160,
		JPEGQuality: 82,
		FastSeek:    true,
	}

	spriteRes, _, err := previewer.GenerateSpriteFromFile(ctx, path, spritePath, vttPath, spriteOpts, 2)
	if err != nil {
		return nil, fmt.Errorf("go-vidthumb generate sprite: %w", err)
	}

	var thumbKey string
	accent := "#FFFFFF"
	if spriteRes != nil && len(spriteRes.Thumbs) > 0 {
		// Pick a representative mid-video frame for the poster/still thumbnail and ambient glow.
		mid := spriteRes.Thumbs[len(spriteRes.Thumbs)/2]
		if len(mid.RGBA) == mid.Width*mid.Height*4 {
			img := &image.RGBA{
				Pix:    mid.RGBA,
				Stride: mid.Width * 4,
				Rect:   image.Rect(0, 0, mid.Width, mid.Height),
			}
			var buf bytes.Buffer
			if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 86}); err == nil {
				accent = ExtractAccentColor(buf.Bytes())
				if k, _, err := p.cache.PutBytes("thumbnails", "jpg", buf.Bytes()); err == nil {
					thumbKey = k
				}
			}
		}
	}

	// Fallback accent extraction from the sprite sheet if needed.
	if accent == "#FFFFFF" {
		if raw, err := os.ReadFile(spritePath); err == nil {
			accent = ExtractAccentColor(raw)
		}
	}

	return &ThumbnailBundle{
		ThumbnailKey: thumbKey,
		SpriteKey:    spriteKey,
		VTTKey:       vttKey,
		AccentColor:  accent,
	}, nil
}

// CacheSidecarSubtitles copies sidecar .srt/.vtt/.ass subtitle files into the content-addressed cache.
func (p *Prober) CacheSidecarSubtitles(mediaPath string) []SubtitleTrackSpec {
	tracks := discoverSidecarSubtitles(mediaPath)
	out := make([]SubtitleTrackSpec, 0, len(tracks))
	for _, t := range tracks {
		raw, err := os.ReadFile(t.CacheKey) // temporarily holds source path
		if err != nil {
			continue
		}
		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(t.CacheKey)), ".")
		key, _, err := p.cache.PutBytes("subtitles", ext, raw)
		if err != nil {
			continue
		}
		t.CacheKey = key
		out = append(out, t)
	}
	return out
}

func discoverSidecarSubtitles(mediaPath string) []SubtitleTrackSpec {
	dir := filepath.Dir(mediaPath)
	base := strings.TrimSuffix(filepath.Base(mediaPath), filepath.Ext(mediaPath))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []SubtitleTrackSpec{}
	}
	subExts := map[string]string{".srt": "subrip", ".vtt": "webvtt", ".ass": "ass"}
	var tracks []SubtitleTrackSpec
	idx := 0
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		ext := strings.ToLower(filepath.Ext(name))
		codec, ok := subExts[ext]
		if !ok {
			continue
		}
		stem := strings.TrimSuffix(name, filepath.Ext(name))
		if !strings.HasPrefix(stem, base) {
			continue
		}
		lang := "und"
		rest := strings.TrimPrefix(stem, base)
		rest = strings.TrimPrefix(rest, ".")
		if rest != "" {
			lang = strings.Split(rest, ".")[0]
		}
		tracks = append(tracks, SubtitleTrackSpec{
			Index:    idx,
			Codec:    codec,
			Language: lang,
			Title:    strings.ToUpper(lang) + " (" + strings.ToUpper(strings.TrimPrefix(ext, ".")) + ")",
			CacheKey: filepath.Join(dir, name),
		})
		idx++
	}
	return tracks
}

func resolutionLabel(w, h int) string {
	switch {
	case w >= 3800 || h >= 2100:
		return "2160p"
	case w >= 1900 || h >= 1000:
		return "1080p"
	case w >= 1200 || h >= 700:
		return "720p"
	case w >= 640 || h >= 480:
		return "480p"
	case h > 0:
		return fmt.Sprintf("%dp", h)
	default:
		return ""
	}
}

func inferHDRFromPath(path string) string {
	upper := strings.ToUpper(filepath.Base(path))
	switch {
	case strings.Contains(upper, "DOVI") || strings.Contains(upper, "DOLBY.VISION") || strings.Contains(upper, ".DV."):
		return "Dolby Vision"
	case strings.Contains(upper, "HDR10+") || strings.Contains(upper, "HDR10PLUS"):
		return "HDR10+"
	case strings.Contains(upper, "HDR10") || strings.Contains(upper, ".HDR."):
		return "HDR10"
	case strings.Contains(upper, "HLG"):
		return "HLG"
	default:
		return ""
	}
}
