package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/divyam234/aether/gen/oas"
)

type session = oas.AuthResponse

type cacheEntry struct {
	value   any
	expires time.Time
}
type apiState struct {
	mu         sync.Mutex
	refresh    sync.Mutex
	persist    sync.Mutex
	current    session
	generation uint64
	revision   uint64
	cache      map[string]cacheEntry
}

func (a *app) credentials() (session, uint64) {
	a.api.mu.Lock()
	defer a.api.mu.Unlock()
	return a.api.current, a.api.generation
}

func (a *app) setSession(v *oas.AuthResponse) {
	var next session
	if v != nil {
		next = *v
	}
	a.api.mu.Lock()
	a.api.current = next
	a.api.generation++
	clear(a.api.cache)
	a.api.mu.Unlock()
	a.user.Set(next)
	if v != nil {
		a.router.Reset(defaultInitialRoute())
	} else {
		a.router.Reset("/")
	}
	a.persistSession()
}

func (a *app) isAdmin() bool { return a.user.Get().User.Role == oas.UserRoleAdmin }

func (a *app) assetURL(path string) string {
	if path == "" {
		return ""
	}
	ref, err := url.Parse(path)
	if err != nil {
		return ""
	}
	target := a.base.ResolveReference(ref)
	if target.Scheme != "http" && target.Scheme != "https" {
		return ""
	}
	return target.String()
}

type responseError struct{ Result any }

var envelopeType = reflect.TypeFor[*oas.ErrorEnvelope]()

func (e *responseError) Error() string {
	v := reflect.ValueOf(e.Result)
	// Ogen emits a distinct named ErrorEnvelope type for each operation/status.
	if v.IsValid() && v.CanConvert(envelopeType) {
		if envelope := v.Convert(envelopeType).Interface().(*oas.ErrorEnvelope); envelope != nil && envelope.Error.Message != "" {
			return envelope.Error.Message
		}
	}
	return fmt.Sprintf("unexpected Aether response: %T", e.Result)
}

func expect[T any](res any, err error) (T, error) {
	var zero T
	if err != nil {
		return zero, err
	}
	if v, ok := res.(T); ok {
		return v, nil
	}
	return zero, &responseError{Result: res}
}

type tokenOverride struct{}

func (a *app) BearerAuth(ctx context.Context, _ oas.OperationName) (oas.BearerAuth, error) {
	if token, ok := ctx.Value(tokenOverride{}).(string); ok {
		return oas.BearerAuth{Token: token}, nil
	}
	v, _ := a.credentials()
	return oas.BearerAuth{Token: v.AccessToken}, nil
}

type authHTTP struct{ a *app }

func (h authHTTP) Do(req *http.Request) (*http.Response, error) {
	a := h.a
	v, generation := a.credentials()
	res, err := a.http.Do(req)
	if err != nil || res.StatusCode != http.StatusUnauthorized || v.RefreshToken == "" || req.Header.Get("Authorization") != "Bearer "+v.AccessToken || req.Context().Value(tokenOverride{}) != nil || (req.Body != nil && req.Body != http.NoBody && req.GetBody == nil) {
		return res, err
	}
	token, refreshErr := a.refreshToken(req.Context(), v, generation)
	if refreshErr != nil {
		return res, nil
	}
	retry := req.Clone(req.Context())
	if req.Body != nil && req.Body != http.NoBody {
		retry.Body, err = req.GetBody()
		if err != nil {
			return res, nil
		}
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	_ = res.Body.Close()
	retry.Header.Set("Authorization", "Bearer "+token)
	return a.http.Do(retry)
}

func (a *app) revoke(ctx context.Context, leaving session) {
	ctx = context.WithValue(ctx, tokenOverride{}, leaving.AccessToken)
	_, _ = a.client.LogoutUser(ctx, &oas.LogoutRequest{RefreshToken: leaving.RefreshToken})
}

func (a *app) refreshToken(ctx context.Context, previous session, generation uint64) (string, error) {
	a.api.refresh.Lock()
	defer a.api.refresh.Unlock()
	current, now := a.credentials()
	if now != generation {
		return "", context.Canceled
	}
	if current.AccessToken != previous.AccessToken {
		return current.AccessToken, nil
	}
	res, err := a.client.RefreshToken(ctx, &oas.RefreshTokenRequest{RefreshToken: current.RefreshToken})
	if _, unauthorized := res.(*oas.RefreshTokenUnauthorized); unauthorized && a.sessionExpired != nil {
		a.sessionExpired(generation)
	}
	next, err := expect[*oas.AuthResponse](res, err)
	if err != nil {
		return "", err
	}
	a.api.mu.Lock()
	if a.api.generation != generation {
		a.api.mu.Unlock()
		return "", context.Canceled
	}
	a.api.current = *next
	a.api.mu.Unlock()
	a.persistSession()
	return next.AccessToken, nil
}

func (a *app) invalidate() {
	a.api.mu.Lock()
	defer a.api.mu.Unlock()
	a.api.revision++
	clear(a.api.cache)
}

func cached[T any](ctx context.Context, a *app, key string, fetch func(context.Context) (T, error)) (T, error) {
	var zero T
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	a.api.mu.Lock()
	entry := a.api.cache[key]
	generation, revision := a.api.generation, a.api.revision
	a.api.mu.Unlock()
	if value, ok := entry.value.(T); ok && time.Now().Before(entry.expires) {
		return value, nil
	}
	value, err := fetch(ctx)
	if err != nil {
		return zero, err
	}
	a.api.mu.Lock()
	defer a.api.mu.Unlock()
	if a.api.generation != generation {
		return zero, context.Canceled
	}
	if revision == a.api.revision {
		if a.api.cache == nil {
			a.api.cache = make(map[string]cacheEntry)
		}
		if len(a.api.cache) >= 128 {
			oldest := key
			expires := time.Now().Add(15 * time.Second)
			for k, v := range a.api.cache {
				if v.expires.Before(expires) {
					oldest, expires = k, v.expires
				}
			}
			delete(a.api.cache, oldest)
		}
		a.api.cache[key] = cacheEntry{value, time.Now().Add(15 * time.Second)}
	}
	return value, nil
}

func catalogQuery(ctx context.Context, a *app, q string) (*oas.CatalogBrowseResponse, error) {
	q = strings.TrimSpace(q)
	return cached(ctx, a, "catalog:search:"+q, func(ctx context.Context) (*oas.CatalogBrowseResponse, error) {
		return expect[*oas.CatalogBrowseResponse](a.client.BrowseCatalogs(ctx, oas.BrowseCatalogsParams{Search: oas.NewOptString(q)}))
	})
}
