package stream

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"
)

type ProxyTokenPayload struct {
	Kind     string            `json:"k"` // "url" | "debrid" | "sub"
	URL      string            `json:"u,omitempty"`
	Headers  map[string]string `json:"h,omitempty"`
	InfoHash string            `json:"ih,omitempty"`
	FileIdx  int               `json:"fi,omitempty"`
	Filename string            `json:"fn,omitempty"`
	Title    string            `json:"t,omitempty"`
	Exp      int64             `json:"e"`
}

// TokenSigner creates and verifies HMAC-SHA256 signed proxy tokens
// so /stream/proxy/* and /stream/sub-proxy/* cannot be abused as open SSRF relays.
type TokenSigner struct {
	key []byte
}

func NewTokenSigner(secret string) *TokenSigner {
	sum := sha256.Sum256([]byte("aether-proxy-v1:" + secret))
	return &TokenSigner{key: sum[:]}
}

func (s *TokenSigner) Sign(p ProxyTokenPayload, ttl time.Duration) (string, error) {
	if ttl <= 0 {
		ttl = 6 * time.Hour
	}
	if p.Kind == "url" || p.Kind == "sub" {
		if err := validateHTTPURL(p.URL); err != nil {
			return "", err
		}
	}
	p.Exp = time.Now().Add(ttl).Unix()
	body, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	payloadB64 := base64.RawURLEncoding.EncodeToString(body)
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte(payloadB64))
	sigB64 := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return payloadB64 + "." + sigB64, nil
}

func (s *TokenSigner) Verify(token string) (*ProxyTokenPayload, error) {
	payloadB64, sigB64, ok := strings.Cut(token, ".")
	if !ok || payloadB64 == "" || sigB64 == "" {
		return nil, errors.New("malformed proxy token")
	}
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte(payloadB64))
	expected := mac.Sum(nil)
	got, err := base64.RawURLEncoding.DecodeString(sigB64)
	if err != nil || !hmac.Equal(got, expected) {
		return nil, errors.New("invalid proxy token signature")
	}
	raw, err := base64.RawURLEncoding.DecodeString(payloadB64)
	if err != nil {
		return nil, errors.New("invalid proxy token payload")
	}
	var p ProxyTokenPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	if p.Exp <= time.Now().Unix() {
		return nil, errors.New("proxy token expired")
	}
	if p.Kind == "url" || p.Kind == "sub" {
		if err := validateHTTPURL(p.URL); err != nil {
			return nil, err
		}
	}
	return &p, nil
}

func validateHTTPURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return errors.New("invalid proxy url")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("only http(s) proxy urls allowed")
	}
	if u.Host == "" {
		return errors.New("missing proxy url host")
	}
	return nil
}
