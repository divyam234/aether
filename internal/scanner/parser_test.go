package scanner

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestParseFilename(t *testing.T) {
	tests := []struct {
		name           string
		path           string
		libraryKind    string
		wantKind       string
		wantTitle      string
		wantYear       int
		wantSeason     int
		wantEpisode    int
		wantAbs        int
		wantEdition    string
		wantResolution string
		wantHDR        string
	}{
		{
			name:           "movie with year edition 4K Dolby Vision",
			path:           "/nas/movies/Blade.Runner.2049.2017.Director's.Cut.2160p.UHD.BluRay.DoVi.HDR10.mkv",
			libraryKind:    "movies",
			wantKind:       "movie",
			wantTitle:      "Blade Runner 2049",
			wantYear:       2017,
			wantEdition:    "Director's Cut",
			wantResolution: "2160p",
			wantHDR:        "Dolby Vision",
		},
		{
			name:           "movie 4K IMAX HDR10+",
			path:           "/nas/movies/Dune.Part.Two.(2024).IMAX.4K.HDR10+.mp4",
			libraryKind:    "movies",
			wantKind:       "movie",
			wantTitle:      "Dune Part Two",
			wantYear:       2024,
			wantEdition:    "IMAX",
			wantResolution: "2160p",
			wantHDR:        "HDR10+",
		},
		{
			name:           "standard TV S01E02",
			path:           "/nas/tv/Severance/Severance.S01E02.Half.Loop.1080p.WEB-DL.mkv",
			libraryKind:    "series",
			wantKind:       "series",
			wantTitle:      "Severance",
			wantSeason:     1,
			wantEpisode:    2,
			wantResolution: "1080p",
		},
		{
			name:           "alternate TV 2x05",
			path:           "/nas/tv/Andor.2x05.720p.HDTV.mkv",
			libraryKind:    "series",
			wantKind:       "series",
			wantTitle:      "Andor",
			wantSeason:     2,
			wantEpisode:    5,
			wantResolution: "720p",
		},
		{
			name:           "anime fansub absolute numbering",
			path:           "/nas/anime/[SubsPlease] Frieren - 14 (1080p) [ABCD1234].mkv",
			libraryKind:    "anime",
			wantKind:       "series",
			wantTitle:      "Frieren",
			wantSeason:     1,
			wantEpisode:    14,
			wantAbs:        14,
			wantResolution: "1080p",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseFilename(tc.path, tc.libraryKind)
			if got.Kind != tc.wantKind {
				t.Errorf("Kind = %q, want %q", got.Kind, tc.wantKind)
			}
			if got.Title != tc.wantTitle {
				t.Errorf("Title = %q, want %q", got.Title, tc.wantTitle)
			}
			if got.Year != tc.wantYear {
				t.Errorf("Year = %d, want %d", got.Year, tc.wantYear)
			}
			if got.Season != tc.wantSeason {
				t.Errorf("Season = %d, want %d", got.Season, tc.wantSeason)
			}
			if got.Episode != tc.wantEpisode {
				t.Errorf("Episode = %d, want %d", got.Episode, tc.wantEpisode)
			}
			if got.AbsoluteNumber != tc.wantAbs {
				t.Errorf("AbsoluteNumber = %d, want %d", got.AbsoluteNumber, tc.wantAbs)
			}
			if got.Edition != tc.wantEdition {
				t.Errorf("Edition = %q, want %q", got.Edition, tc.wantEdition)
			}
			if got.Resolution != tc.wantResolution {
				t.Errorf("Resolution = %q, want %q", got.Resolution, tc.wantResolution)
			}
			if got.HDRFormat != tc.wantHDR {
				t.Errorf("HDRFormat = %q, want %q", got.HDRFormat, tc.wantHDR)
			}
		})
	}
}

func TestIsVideoFile(t *testing.T) {
	if !IsVideoFile("movie.MKV") || !IsVideoFile("clip.mp4") || !IsVideoFile("show.m4v") {
		t.Fatalf("expected video extensions to match")
	}
	if IsVideoFile("subs.srt") || IsVideoFile("poster.jpg") || IsVideoFile("readme.txt") {
		t.Fatalf("expected non-video extensions to be rejected")
	}
}

func TestComputePartialXXHash64(t *testing.T) {
	dir := t.TempDir()

	// 1. Small file (<= 128KB)
	smallPath := filepath.Join(dir, "small.mp4")
	if err := os.WriteFile(smallPath, []byte("hello-aether-media"), 0o644); err != nil {
		t.Fatal(err)
	}
	h1, s1, err := ComputePartialXXHash64(smallPath)
	if err != nil {
		t.Fatalf("small hash error: %v", err)
	}
	if s1 != 18 || len(h1) != 16 {
		t.Fatalf("unexpected small hash=%q size=%d", h1, s1)
	}

	// 2. Large file (> 128KB): head 64KB + tail 64KB + size
	largeData := bytes.Repeat([]byte("A"), 64*1024)
	largeData = append(largeData, bytes.Repeat([]byte("M"), 100*1024)...)
	largeData = append(largeData, bytes.Repeat([]byte("Z"), 64*1024)...)
	largePath := filepath.Join(dir, "large.mkv")
	if err := os.WriteFile(largePath, largeData, 0o644); err != nil {
		t.Fatal(err)
	}
	hLarge1, sLarge1, err := ComputePartialXXHash64(largePath)
	if err != nil {
		t.Fatalf("large hash error: %v", err)
	}
	if sLarge1 != int64(len(largeData)) {
		t.Fatalf("large size = %d, want %d", sLarge1, len(largeData))
	}

	// Rename invariance (move/rename detection)
	movedPath := filepath.Join(dir, "renamed.mkv")
	if err := os.Rename(largePath, movedPath); err != nil {
		t.Fatal(err)
	}
	hLarge2, sLarge2, err := ComputePartialXXHash64(movedPath)
	if err != nil {
		t.Fatalf("moved hash error: %v", err)
	}
	if hLarge1 != hLarge2 || sLarge1 != sLarge2 {
		t.Fatalf("hash changed across rename: %s != %s", hLarge1, hLarge2)
	}

	// Tail mutation must change hash
	largeData[len(largeData)-1] = '!'
	mutatedPath := filepath.Join(dir, "mutated.mkv")
	if err := os.WriteFile(mutatedPath, largeData, 0o644); err != nil {
		t.Fatal(err)
	}
	hMut, _, err := ComputePartialXXHash64(mutatedPath)
	if err != nil {
		t.Fatal(err)
	}
	if hMut == hLarge1 {
		t.Fatalf("expected hash to change when tail bytes differ")
	}
}
