package scanner

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type ParsedFilename struct {
	Kind           string // "movie" or "series"
	Title          string
	Year           int
	Season         int
	Episode        int
	AbsoluteNumber int
	Edition        string
	Resolution     string
	HDRFormat      string
}

var (
	reSeasonEp     = regexp.MustCompile(`(?i)[.\s_-]S(\d{1,2})E(\d{1,3})(?:[.\s_-]|$)`)
	reAltSeasonEp  = regexp.MustCompile(`(?i)[.\s_-](\d{1,2})x(\d{1,3})(?:[.\s_-]|$)`)
	reAnimeBracket = regexp.MustCompile(`^\s*\[([^\]]+)\]\s*(.+?)\s*-\s*(\d{1,4})(?:v\d+)?(?:\s*[\[\(]|$)`)
	reYear         = regexp.MustCompile(`\b((?:19|20)\d{2})\b`)
	reResolution   = regexp.MustCompile(`(?i)\b(2160p|4K|1080p|720p|480p)\b`)
	reEdition      = regexp.MustCompile(`(?i)\b(Director'?s?[\s.]Cut|Extended(?:[\s.]Cut)?|IMAX|Remastered|Unrated|Theatrical|Final[\s.]Cut)\b`)
	reJunkTokens   = regexp.MustCompile(`(?i)\b(2160p|4k|1080p|720p|480p|bluray|bdrip|remux|web-dl|webdl|webrip|hdtv|x264|x265|h264|h265|hevc|av1|10bit|hdr10\+?|hdr|dv|dovi|atmos|truehd|dts-hd|aac|ac3|eac3|proper|repack)\b.*`)
	reBrackets     = regexp.MustCompile(`\[[^\]]*\]|\([^\)]*\)`)
	reMultiSpace   = regexp.MustCompile(`\s+`)
)

var videoExtensions = map[string]struct{}{
	".mkv":  {},
	".mp4":  {},
	".m4v":  {},
	".webm": {},
	".mov":  {},
	".avi":  {},
	".ts":   {},
	".m2ts": {},
}

func IsVideoFile(path string) bool {
	_, ok := videoExtensions[strings.ToLower(filepath.Ext(path))]
	return ok
}

// ParseFilename extracts structured movie, series (SxxExx / NxNN), anime absolute episode,
// year, edition, resolution, and HDR tags from a media filename.
func ParseFilename(path string, libraryKind string) ParsedFilename {
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	out := ParsedFilename{Kind: "movie"}

	if m := reResolution.FindStringSubmatch(base); len(m) > 1 {
		res := strings.ToLower(m[1])
		if res == "4k" {
			res = "2160p"
		}
		out.Resolution = res
	}
	if m := reEdition.FindStringSubmatch(base); len(m) > 1 {
		out.Edition = strings.ReplaceAll(m[1], ".", " ")
	}
	out.HDRFormat = detectHDRTag(base)

	// 1. Anime fansub absolute numbering: [Group] Title - 14 (1080p)
	if m := reAnimeBracket.FindStringSubmatch(base); len(m) > 3 {
		out.Kind = "series"
		out.Season = 1
		if ep, err := strconv.Atoi(m[3]); err == nil {
			out.Episode = ep
			out.AbsoluteNumber = ep
		}
		out.Title = cleanTitle(m[2])
		return out
	}

	// 2. Standard TV S01E02
	if loc := reSeasonEp.FindStringSubmatchIndex(base); loc != nil {
		out.Kind = "series"
		out.Season, _ = strconv.Atoi(base[loc[2]:loc[3]])
		out.Episode, _ = strconv.Atoi(base[loc[4]:loc[5]])
		out.Title = cleanTitle(base[:loc[0]])
		if y := extractYear(out.Title); y > 0 {
			out.Year = y
			out.Title = cleanTitle(strings.Replace(out.Title, strconv.Itoa(y), "", 1))
		}
		return out
	}

	// 3. Alternate TV 1x02
	if loc := reAltSeasonEp.FindStringSubmatchIndex(base); loc != nil {
		out.Kind = "series"
		out.Season, _ = strconv.Atoi(base[loc[2]:loc[3]])
		out.Episode, _ = strconv.Atoi(base[loc[4]:loc[5]])
		out.Title = cleanTitle(base[:loc[0]])
		return out
	}

	// 4. Movie (or fallback to series if libraryKind == "series"|"anime")
	if libraryKind == "series" || libraryKind == "anime" {
		out.Kind = "series"
		out.Season = 1
		out.Episode = 1
	}

	titlePart := base
	if matches := reYear.FindAllStringSubmatchIndex(base, -1); len(matches) > 0 {
		// Pick the last valid year token so titles containing years (e.g. "Blade Runner 2049 2017")
		// keep the title year and extract the actual release year.
		for i := len(matches) - 1; i >= 0; i-- {
			loc := matches[i]
			if y, err := strconv.Atoi(base[loc[2]:loc[3]]); err == nil && y >= 1900 && y <= 2100 {
				out.Year = y
				titlePart = strings.TrimRight(base[:loc[0]], " ([.-_")
				break
			}
		}
	}
	out.Title = cleanTitle(titlePart)
	if out.Title == "" {
		out.Title = cleanTitle(base)
	}
	return out
}

func extractYear(s string) int {
	if m := reYear.FindStringSubmatch(s); len(m) > 1 {
		if y, err := strconv.Atoi(m[1]); err == nil && y >= 1900 && y <= 2100 {
			return y
		}
	}
	return 0
}

func cleanTitle(raw string) string {
	s := strings.ReplaceAll(raw, ".", " ")
	s = strings.ReplaceAll(s, "_", " ")
	s = reJunkTokens.ReplaceAllString(s, "")
	s = reBrackets.ReplaceAllString(s, "")
	s = reEdition.ReplaceAllString(s, "")
	s = strings.Trim(s, " -_")
	s = reMultiSpace.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

func detectHDRTag(name string) string {
	u := strings.ToUpper(name)
	switch {
	case strings.Contains(u, "DOVI") || strings.Contains(u, "DOLBY VISION") || strings.Contains(u, ".DV."):
		return "Dolby Vision"
	case strings.Contains(u, "HDR10+") || strings.Contains(u, "HDR10PLUS"):
		return "HDR10+"
	case strings.Contains(u, "HDR10") || strings.Contains(u, "HDR"):
		return "HDR10"
	case strings.Contains(u, "HLG"):
		return "HLG"
	default:
		return ""
	}
}
