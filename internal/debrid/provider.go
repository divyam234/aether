package debrid

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

const (
	ProviderRealDebrid = "realdebrid"
	ProviderTorBox     = "torbox"
	ProviderAllDebrid  = "alldebrid"
	ProviderPremiumize = "premiumize"
	ProviderDebridLink = "debridlink"
	ProviderOffcloud   = "offcloud"
	ProviderEasyDebrid = "easydebrid"
)

var AllProviders = []string{
	ProviderRealDebrid,
	ProviderTorBox,
	ProviderAllDebrid,
	ProviderPremiumize,
	ProviderDebridLink,
	ProviderOffcloud,
	ProviderEasyDebrid,
}

func IsValidProvider(name string) bool {
	for _, p := range AllProviders {
		if p == name {
			return true
		}
	}
	return false
}

type AccountInfo struct {
	Status    string
	Username  string
	ExpiresAt *time.Time
	Message   string
}

type ResolvedFile struct {
	URL      string
	Filename string
	Size     int64
	Provider string
	ProxyURL string
}

type CandidateFile struct {
	Index int
	Name  string
	Size  int64
	URL   string
	ID    string
}

type Provider interface {
	Name() string
	CheckAccount(ctx context.Context, apiKey string) (*AccountInfo, error)
	CheckCached(ctx context.Context, apiKey string, infoHashes []string) (map[string]bool, error)
	ResolveInfoHash(ctx context.Context, apiKey, infoHash string, fileIdx int, filename string) (*ResolvedFile, error)
}

func MagnetURI(infoHash string) string {
	return fmt.Sprintf("magnet:?xt=urn:btih:%s", strings.ToLower(strings.TrimSpace(infoHash)))
}

func isVideoFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".mkv", ".mp4", ".m4v", ".webm", ".mov", ".ts", ".m2ts", ".avi":
		return true
	default:
		return false
	}
}

func isSampleFile(name string) bool {
	lower := strings.ToLower(filepath.Base(name))
	return strings.Contains(lower, "sample")
}

// SelectVideoFile picks the best matching playable video file from a torrent file listing.
func SelectVideoFile(files []CandidateFile, fileIdx int, filename string) (*CandidateFile, bool) {
	if len(files) == 0 {
		return nil, false
	}
	if fileIdx >= 0 {
		for i := range files {
			if files[i].Index == fileIdx && (isVideoFile(files[i].Name) || files[i].Name == "") {
				return &files[i], true
			}
		}
		if fileIdx < len(files) && (isVideoFile(files[fileIdx].Name) || files[fileIdx].Name == "") {
			return &files[fileIdx], true
		}
	}

	target := strings.TrimSpace(strings.ToLower(filename))
	if target != "" {
		base := filepath.Base(target)
		for i := range files {
			nameLower := strings.ToLower(files[i].Name)
			if nameLower == target || strings.ToLower(filepath.Base(nameLower)) == base {
				return &files[i], true
			}
		}
	}

	var best *CandidateFile
	var bestFallback *CandidateFile
	for i := range files {
		f := &files[i]
		if !isVideoFile(f.Name) {
			continue
		}
		if bestFallback == nil || f.Size > bestFallback.Size {
			bestFallback = f
		}
		if !isSampleFile(f.Name) && (best == nil || f.Size > best.Size) {
			best = f
		}
	}
	if best != nil {
		return best, true
	}
	if bestFallback != nil {
		return bestFallback, true
	}
	return &files[0], true
}
