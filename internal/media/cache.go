package media

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// Cache manages content-addressed local storage for thumbnails, trickplay sprites,
// VTT files, resized artwork, and extracted subtitles under data/cache/.
type Cache struct {
	RootDir string
}

func NewCache(rootDir string) (*Cache, error) {
	if rootDir == "" {
		rootDir = filepath.Join("data", "cache")
	}
	if err := os.MkdirAll(rootDir, 0o755); err != nil {
		return nil, fmt.Errorf("create cache dir: %w", err)
	}
	return &Cache{RootDir: rootDir}, nil
}

// PutBytes stores data under a content-addressed key: "<category>/<h0:2>/<h2:4>/<hash>.<ext>".
func (c *Cache) PutBytes(category, ext string, data []byte) (string, string, error) {
	ext = strings.TrimPrefix(strings.ToLower(ext), ".")
	if ext == "" {
		ext = "bin"
	}
	sum := sha256.Sum256(data)
	h := hex.EncodeToString(sum[:])
	key := filepath.ToSlash(filepath.Join(category, h[:2], h[2:4], h+"."+ext))
	fullPath := c.Path(key)

	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		return "", "", err
	}
	if _, err := os.Stat(fullPath); err == nil {
		return key, fullPath, nil
	}

	tmp, err := os.CreateTemp(filepath.Dir(fullPath), ".tmp-*")
	if err != nil {
		return "", "", err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return "", "", err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return "", "", err
	}
	if err := os.Rename(tmpName, fullPath); err != nil {
		_ = os.Remove(tmpName)
		return "", "", err
	}
	return key, fullPath, nil
}

// ReservePath returns a deterministic key and filesystem path for a category, identifier, and extension.
func (c *Cache) ReservePath(category, id, ext string) (string, string, error) {
	ext = strings.TrimPrefix(strings.ToLower(ext), ".")
	sum := sha256.Sum256([]byte(category + ":" + id))
	h := hex.EncodeToString(sum[:])
	key := filepath.ToSlash(filepath.Join(category, h[:2], h[2:4], h+"."+ext))
	fullPath := c.Path(key)
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		return "", "", err
	}
	return key, fullPath, nil
}

// Path resolves a cache key to a safe path inside RootDir.
func (c *Cache) Path(key string) string {
	clean := filepath.Clean(filepath.FromSlash(strings.TrimPrefix(key, "/")))
	if strings.HasPrefix(clean, "..") {
		return ""
	}
	return filepath.Join(c.RootDir, clean)
}

// PurgeOrphans removes cached files not present in referencedKeys.
func (c *Cache) PurgeOrphans(referencedKeys map[string]struct{}) (int, error) {
	removed := 0
	err := filepath.WalkDir(c.RootDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(c.RootDir, path)
		if err != nil {
			return nil
		}
		key := filepath.ToSlash(rel)
		if _, ok := referencedKeys[key]; !ok {
			if rmErr := os.Remove(path); rmErr == nil {
				removed++
			}
		}
		return nil
	})
	return removed, err
}

// ExtractAccentColor computes a dominant vibrant hex color from raw JPEG/PNG image bytes
// to drive the Silky Rail AMOLED localized card underglow.
func ExtractAccentColor(imgBytes []byte) string {
	img, _, err := image.Decode(bytes.NewReader(imgBytes))
	if err != nil {
		return "#FFFFFF"
	}
	bounds := img.Bounds()
	stepX := max(1, bounds.Dx()/48)
	stepY := max(1, bounds.Dy()/48)

	var bestR, bestG, bestB float64
	var bestScore float64 = -1
	var sumR, sumG, sumB, count float64

	for y := bounds.Min.Y; y < bounds.Max.Y; y += stepY {
		for x := bounds.Min.X; x < bounds.Max.X; x += stepX {
			r16, g16, b16, a16 := img.At(x, y).RGBA()
			if a16 < 0x8000 {
				continue
			}
			r := float64(r16>>8) / 255.0
			g := float64(g16>>8) / 255.0
			b := float64(b16>>8) / 255.0

			sumR += r
			sumG += g
			sumB += b
			count++

			maxC := math.Max(r, math.Max(g, b))
			minC := math.Min(r, math.Min(g, b))
			delta := maxC - minC
			lum := (maxC + minC) / 2.0
			var sat float64
			if delta > 0 {
				sat = delta / (1.0 - math.Abs(2.0*lum-1.0))
			}

			// Prefer vibrant, mid-bright colors that glow nicely on pure #000000 OLED.
			if lum < 0.18 || lum > 0.88 {
				continue
			}
			score := sat*0.75 + (1.0-math.Abs(lum-0.55))*0.25
			if score > bestScore {
				bestScore = score
				bestR, bestG, bestB = r, g, b
			}
		}
	}

	if bestScore > 0.25 {
		return fmt.Sprintf("#%02X%02X%02X", clampByte(bestR*255), clampByte(bestG*255), clampByte(bestB*255))
	}
	if count > 0 {
		return fmt.Sprintf("#%02X%02X%02X", clampByte((sumR/count)*255), clampByte((sumG/count)*255), clampByte((sumB/count)*255))
	}
	return "#FFFFFF"
}

func clampByte(v float64) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(math.Round(v))
}
