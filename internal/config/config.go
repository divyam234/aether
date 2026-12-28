package config

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Addr              string
	DatabaseURL       string
	DBSchema          string
	JWTSecret         string
	AccessTokenTTL    time.Duration
	RefreshTokenTTL   time.Duration
	DataDir           string
	CacheDir          string
	TMDBAPIKey        string
	EmbeddingURL      string
	EmbeddingModel    string
	EmbeddingAPIKey   string
	CatalogBaseURL    string
	MissingGraceHours int
	AddonTimeout      time.Duration
	StreamCacheTTL    time.Duration
	AllowRegistration bool
	WebDir            string
}

func Load() Config {
	dataDir := getEnv("AETHER_DATA_DIR", "data")
	cacheDir := getEnv("AETHER_CACHE_DIR", filepath.Join(dataDir, "cache"))

	return Config{
		Addr:              getEnv("AETHER_ADDR", ":8096"),
		DatabaseURL:       getEnv("AETHER_DATABASE_URL", getEnv("DATABASE_URL", "postgres://aether:aether@127.0.0.1:5432/aether?sslmode=disable")),
		DBSchema:          getEnv("AETHER_DB_SCHEMA", "aether"),
		JWTSecret:         loadOrCreateJWTSecret(dataDir),
		AccessTokenTTL:    time.Duration(getEnvInt("AETHER_ACCESS_TTL_MIN", 60)) * time.Minute,
		RefreshTokenTTL:   time.Duration(getEnvInt("AETHER_REFRESH_TTL_HOURS", 24*30)) * time.Hour,
		DataDir:           dataDir,
		CacheDir:          cacheDir,
		TMDBAPIKey:        os.Getenv("AETHER_TMDB_API_KEY"),
		EmbeddingURL:      strings.TrimSpace(os.Getenv("AETHER_EMBEDDING_URL")),
		EmbeddingModel:    getEnv("AETHER_EMBEDDING_MODEL", "embeddinggemma-300m"),
		EmbeddingAPIKey:   strings.TrimSpace(os.Getenv("AETHER_EMBEDDING_API_KEY")),
		CatalogBaseURL:    getEnv("AETHER_CATALOG_URL", "https://github.com/divyam234/aether-catalog/releases/download/catalog-live"),
		MissingGraceHours: getEnvInt("AETHER_MISSING_GRACE_HOURS", 72),
		AddonTimeout:      time.Duration(getEnvInt("AETHER_ADDON_TIMEOUT_MS", 2500)) * time.Millisecond,
		StreamCacheTTL:    time.Duration(getEnvInt("AETHER_STREAM_CACHE_MIN", 10)) * time.Minute,
		AllowRegistration: getEnvBool("AETHER_ALLOW_REGISTRATION", false),
		WebDir:            os.Getenv("AETHER_WEB_DIR"),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	if v := strings.TrimSpace(strings.ToLower(os.Getenv(key))); v != "" {
		switch v {
		case "1", "true", "yes", "on":
			return true
		case "0", "false", "no", "off":
			return false
		}
	}
	return fallback
}

// loadOrCreateJWTSecret returns AETHER_JWT_SECRET if set, otherwise loads or generates
// a cryptographically random 32-byte hex secret persisted at <dataDir>/jwt.secret (mode 0600).
func loadOrCreateJWTSecret(dataDir string) string {
	if v := strings.TrimSpace(os.Getenv("AETHER_JWT_SECRET")); v != "" {
		return v
	}
	secretPath := filepath.Join(dataDir, "jwt.secret")
	if raw, err := os.ReadFile(secretPath); err == nil {
		if s := strings.TrimSpace(string(raw)); len(s) >= 32 {
			return s
		}
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "aether-ephemeral-fallback-secret-32bytes"
	}
	secret := hex.EncodeToString(buf)
	if err := os.MkdirAll(dataDir, 0o700); err == nil {
		_ = os.WriteFile(secretPath, []byte(secret+"\n"), 0o600)
	}
	return secret
}
