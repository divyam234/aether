package debrid

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	gendb "github.com/divyam234/aether/gen/db"
)

type resolvedCacheEntry struct {
	file      ResolvedFile
	expiresAt time.Time
}

type inflightResolve struct {
	done chan struct{}
	file *ResolvedFile
	err  error
}

type Manager struct {
	queries   *gendb.Queries
	cipher    *KeyCipher
	providers map[string]Provider
	cacheTTL  time.Duration

	mu       sync.RWMutex
	cache    map[string]resolvedCacheEntry
	inflight map[string]*inflightResolve
}

func NewManager(queries *gendb.Queries, secret string) (*Manager, error) {
	cipher, err := NewKeyCipher(secret)
	if err != nil {
		return nil, err
	}
	return &Manager{
		queries:   queries,
		cipher:    cipher,
		providers: DefaultProviders(),
		cacheTTL:  30 * time.Minute,
		cache:     make(map[string]resolvedCacheEntry),
		inflight:  make(map[string]*inflightResolve),
	}, nil
}

// NewManagerWithProviders creates a Manager with custom providers (used in tests).
func NewManagerWithProviders(queries *gendb.Queries, secret string, providers map[string]Provider) (*Manager, error) {
	m, err := NewManager(queries, secret)
	if err != nil {
		return nil, err
	}
	m.providers = providers
	return m, nil
}

func (m *Manager) EncryptKey(apiKey string) ([]byte, string, error) {
	trimmed := strings.TrimSpace(apiKey)
	if trimmed == "" {
		return nil, "", errors.New("apiKey cannot be empty")
	}
	enc, err := m.cipher.Encrypt(trimmed)
	if err != nil {
		return nil, "", err
	}
	return enc, MaskKey(trimmed), nil
}

func (m *Manager) EncryptProxyURL(raw string) ([]byte, string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, "", nil
	}
	if _, err := ValidateAndParseProxyURL(trimmed); err != nil {
		return nil, "", err
	}
	enc, err := m.cipher.Encrypt(trimmed)
	if err != nil {
		return nil, "", err
	}
	return enc, MaskProxyURL(trimmed), nil
}

func (m *Manager) contextWithAccountProxy(ctx context.Context, acct gendb.DebridAccount) (context.Context, string, error) {
	if len(acct.ProxyUrlEncrypted) == 0 {
		return ctx, "", nil
	}
	raw, err := m.cipher.Decrypt(acct.ProxyUrlEncrypted)
	if err != nil {
		return ctx, "", errors.New("proxy decrypt failed")
	}
	parsed, err := ValidateAndParseProxyURL(raw)
	if err != nil {
		return ctx, "", err
	}
	if parsed == nil {
		return ctx, "", nil
	}
	return WithProxyURL(ctx, parsed), strings.TrimSpace(raw), nil
}

func (m *Manager) InvalidateCache() {
	m.mu.Lock()
	m.cache = make(map[string]resolvedCacheEntry)
	m.mu.Unlock()
}

func (m *Manager) HasEnabledAccounts(ctx context.Context) (bool, []gendb.DebridAccount) {
	if m.queries == nil {
		return false, nil
	}
	rows, err := m.queries.ListEnabledDebridAccounts(ctx)
	if err != nil || len(rows) == 0 {
		return false, nil
	}
	return true, rows
}

func (m *Manager) TestAccount(ctx context.Context, acct gendb.DebridAccount) (*AccountInfo, error) {
	provider, ok := m.providers[acct.Provider]
	if !ok {
		return nil, fmt.Errorf("unsupported debrid provider: %s", acct.Provider)
	}
	apiKey, err := m.cipher.Decrypt(acct.ApiKeyEncrypted)
	if err != nil {
		return nil, err
	}
	pctx, _, err := m.contextWithAccountProxy(ctx, acct)
	if err != nil {
		return nil, err
	}
	return provider.CheckAccount(pctx, apiKey)
}

// CheckCachedAny checks cache availability across enabled providers within a 1.5s budget.
// Returns infoHash(lowercase) -> providerName for confirmed cached entries.
func (m *Manager) CheckCachedAny(ctx context.Context, infoHashes []string) map[string]string {
	out := make(map[string]string)
	if len(infoHashes) == 0 || m.queries == nil {
		return out
	}
	accounts, err := m.queries.ListEnabledDebridAccounts(ctx)
	if err != nil || len(accounts) == 0 {
		return out
	}

	checkCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()

	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, acct := range accounts {
		provider, ok := m.providers[acct.Provider]
		if !ok {
			continue
		}
		apiKey, err := m.cipher.Decrypt(acct.ApiKeyEncrypted)
		if err != nil {
			continue
		}
		pctx, _, err := m.contextWithAccountProxy(checkCtx, acct)
		if err != nil {
			continue
		}
		wg.Add(1)
		go func(ctx context.Context, p Provider, key string) {
			defer wg.Done()
			hits, err := p.CheckCached(ctx, key, infoHashes)
			if err != nil {
				return
			}
			mu.Lock()
			for h, cached := range hits {
				if cached {
					lh := strings.ToLower(h)
					if _, exists := out[lh]; !exists {
						out[lh] = p.Name()
					}
				}
			}
			mu.Unlock()
		}(pctx, provider, apiKey)
	}
	wg.Wait()
	return out
}

// Resolve resolves an infoHash through enabled debrid accounts in priority order with fallback.
func (m *Manager) Resolve(ctx context.Context, infoHash string, fileIdx int, filename string) (*ResolvedFile, error) {
	hash := strings.ToLower(strings.TrimSpace(infoHash))
	if hash == "" {
		return nil, errors.New("empty infoHash")
	}
	cacheKey := fmt.Sprintf("%s:%d:%s", hash, fileIdx, strings.ToLower(strings.TrimSpace(filename)))

	m.mu.Lock()
	if entry, ok := m.cache[cacheKey]; ok && time.Now().Before(entry.expiresAt) {
		cp := entry.file
		m.mu.Unlock()
		return &cp, nil
	}
	if m.queries == nil {
		m.mu.Unlock()
		return nil, errors.New("debrid store not configured")
	}
	if call, ok := m.inflight[cacheKey]; ok {
		m.mu.Unlock()
		select {
		case <-call.done:
			if call.err != nil {
				return nil, call.err
			}
			cp := *call.file
			return &cp, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	call := &inflightResolve{done: make(chan struct{})}
	m.inflight[cacheKey] = call
	m.mu.Unlock()

	resolveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer cancel()

	var (
		resolved *ResolvedFile
		err      error
	)
	accounts, accErr := m.queries.ListEnabledDebridAccounts(resolveCtx)
	if accErr != nil {
		err = accErr
	} else {
		resolved, err = m.ResolveWithAccounts(resolveCtx, accounts, hash, fileIdx, filename, cacheKey)
	}

	m.mu.Lock()
	call.file = resolved
	call.err = err
	delete(m.inflight, cacheKey)
	close(call.done)
	m.mu.Unlock()

	if err != nil {
		return nil, err
	}
	cp := *resolved
	return &cp, nil
}

// ResolveWithAccounts resolves using an explicit ordered slice of accounts (also used in tests).
func (m *Manager) ResolveWithAccounts(ctx context.Context, accounts []gendb.DebridAccount, hash string, fileIdx int, filename, cacheKey string) (*ResolvedFile, error) {
	if len(accounts) == 0 {
		return nil, errors.New("no enabled debrid accounts configured")
	}
	var errs []string
	for _, acct := range accounts {
		provider, ok := m.providers[acct.Provider]
		if !ok {
			errs = append(errs, fmt.Sprintf("%s: unsupported", acct.Provider))
			continue
		}
		apiKey, err := m.cipher.Decrypt(acct.ApiKeyEncrypted)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: decrypt failed", acct.Provider))
			continue
		}
		pctx, proxyRaw, err := m.contextWithAccountProxy(ctx, acct)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", acct.Provider, err))
			continue
		}
		resolved, err := provider.ResolveInfoHash(pctx, apiKey, hash, fileIdx, filename)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", acct.Provider, err))
			continue
		}
		resolved.ProxyURL = proxyRaw
		if cacheKey != "" {
			m.mu.Lock()
			m.cache[cacheKey] = resolvedCacheEntry{
				file:      *resolved,
				expiresAt: time.Now().Add(m.cacheTTL),
			}
			m.mu.Unlock()
		}
		return resolved, nil
	}
	return nil, fmt.Errorf("all debrid providers failed: %s", strings.Join(errs, "; "))
}
