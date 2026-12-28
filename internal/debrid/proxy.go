package debrid

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

type proxyURLContextKey struct{}

// ValidateAndParseProxyURL validates and parses an optional HTTP, HTTPS, or SOCKS5 proxy URL.
// Empty input returns (nil, nil). Returned errors never include raw credentials.
func ValidateAndParseProxyURL(raw string) (*url.URL, error) {
	if strings.ContainsAny(raw, "\r\n") {
		return nil, errors.New("proxy URL must not contain newlines")
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	if strings.ContainsAny(trimmed, " \t") {
		return nil, errors.New("proxy URL must not contain whitespace")
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, errors.New("invalid proxy URL")
	}
	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "http", "https", "socks5", "socks5h":
	default:
		return nil, errors.New("proxy URL scheme must be http, https, socks5, or socks5h")
	}
	if u.Host == "" || u.Hostname() == "" {
		return nil, errors.New("proxy URL must include a host")
	}
	u.Scheme = scheme
	return u, nil
}

// MaskProxyURL returns a redacted display preview of a valid proxy URL with any password masked.
func MaskProxyURL(raw string) string {
	u, err := ValidateAndParseProxyURL(raw)
	if err != nil || u == nil {
		return ""
	}
	if u.User == nil {
		return fmt.Sprintf("%s://%s", u.Scheme, u.Host)
	}
	user := u.User.Username()
	_, hasPass := u.User.Password()
	switch {
	case hasPass:
		return fmt.Sprintf("%s://%s:••••@%s", u.Scheme, user, u.Host)
	case user != "":
		return fmt.Sprintf("%s://%s@%s", u.Scheme, user, u.Host)
	default:
		return fmt.Sprintf("%s://%s", u.Scheme, u.Host)
	}
}

// WithProxyURL attaches a per-request proxy URL to ctx.
func WithProxyURL(ctx context.Context, proxyURL *url.URL) context.Context {
	if proxyURL == nil {
		return ctx
	}
	return context.WithValue(ctx, proxyURLContextKey{}, proxyURL)
}

// ProxyURLFromContext retrieves the per-request proxy URL from ctx, if any.
func ProxyURLFromContext(ctx context.Context) *url.URL {
	if ctx == nil {
		return nil
	}
	u, _ := ctx.Value(proxyURLContextKey{}).(*url.URL)
	return u
}

// ProxyFunc routes requests through the context proxy URL when present, otherwise http.ProxyFromEnvironment.
func ProxyFunc(req *http.Request) (*url.URL, error) {
	if u := ProxyURLFromContext(req.Context()); u != nil {
		return u, nil
	}
	return http.ProxyFromEnvironment(req)
}

// NewProxyAwareTransport clones the default HTTP transport configured with ProxyFunc.
func NewProxyAwareTransport() *http.Transport {
	if base, ok := http.DefaultTransport.(*http.Transport); ok {
		tr := base.Clone()
		tr.Proxy = ProxyFunc
		return tr
	}
	return &http.Transport{Proxy: ProxyFunc}
}
