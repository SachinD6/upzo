package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sync"
	"time"

	"github.com/SachinD6/upzo/internal/model"
)

// CacheState represents the X-Upzo-Cache header value.
type CacheState string

const (
	CacheHit   CacheState = "HIT"
	CacheMiss  CacheState = "MISS"
	CacheStale CacheState = "STALE"
)

type cacheEntry struct {
	payload    model.PublicStatusPayload
	rawJSON    []byte
	etag       string
	cachedAt   time.Time
	expiresAt  time.Time
	refreshing bool
}

// DefaultStatusCacheMaxEntries bounds the slug cache so random 404 probes
// and bot scans cannot grow it without limit.
const DefaultStatusCacheMaxEntries = 1000

// StatusCache provides an in-memory stale-while-revalidate cache for public status pages.
// When the origin loader fails (e.g. database restart or outage), stale entries are served
// gracefully with Stale=true and X-Upzo-Cache: STALE.
type StatusCache struct {
	mu         sync.RWMutex
	entries    map[string]*cacheEntry
	ttl        time.Duration
	maxEntries int
	nowFn      func() time.Time
}

// NewStatusCache creates a StatusCache with the given fresh TTL.
func NewStatusCache(ttl time.Duration) *StatusCache {
	if ttl <= 0 {
		ttl = 15 * time.Second
	}
	return &StatusCache{
		entries:    make(map[string]*cacheEntry),
		ttl:        ttl,
		maxEntries: DefaultStatusCacheMaxEntries,
		nowFn:      func() time.Time { return time.Now().UTC() },
	}
}

// GetOrLoad returns cached JSON bytes, ETag, and cache state for the given slug.
// If an entry is expired, it serves stale immediately and triggers a background refresh;
// if no entry exists yet, it loads synchronously.
func (c *StatusCache) GetOrLoad(
	ctx context.Context,
	slug string,
	loader func(context.Context) (model.PublicStatusPayload, error),
) (raw []byte, etag string, state CacheState, err error) {
	now := c.nowFn()

	c.mu.RLock()
	entry, exists := c.entries[slug]
	var hitRaw []byte
	var hitETag string
	var fresh bool
	var stalePayload model.PublicStatusPayload
	if exists {
		hitRaw = entry.rawJSON
		hitETag = entry.etag
		fresh = now.Before(entry.expiresAt)
		stalePayload = entry.payload
	}
	c.mu.RUnlock()

	if exists && fresh {
		return hitRaw, hitETag, CacheHit, nil
	}

	if exists && !fresh {
		// Stale-while-revalidate: trigger one async refresh if none is running.
		c.triggerRefresh(slug, loader)
		stalePayload.Stale = true
		staleBytes, mErr := json.Marshal(stalePayload)
		if mErr == nil {
			return staleBytes, hitETag, CacheStale, nil
		}
		return hitRaw, hitETag, CacheStale, nil
	}

	// Cache miss: load synchronously. Errors (including 404/not-found from
	// the store) are never cached, so probes for random slugs cannot fill
	// the cache or pin a negative result.
	payload, loadErr := loader(ctx)
	if loadErr != nil {
		return nil, "", CacheMiss, loadErr
	}
	return c.store(slug, payload), c.etagOf(slug), CacheMiss, nil
}

// Invalidate removes a slug from the cache so the next request reloads fresh data.
func (c *StatusCache) Invalidate(slug string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if slug == "" {
		clear(c.entries)
		return
	}
	delete(c.entries, slug)
}

func (c *StatusCache) triggerRefresh(slug string, loader func(context.Context) (model.PublicStatusPayload, error)) {
	c.mu.Lock()
	entry, exists := c.entries[slug]
	if !exists || entry.refreshing {
		c.mu.Unlock()
		return
	}
	entry.refreshing = true
	c.mu.Unlock()

	go func() {
		defer func() {
			c.mu.Lock()
			if e, ok := c.entries[slug]; ok {
				e.refreshing = false
			}
			c.mu.Unlock()
		}()

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		payload, err := loader(ctx)
		if err != nil {
			// Keep stale entry alive so we keep serving during DB blips.
			return
		}
		c.store(slug, payload)
	}()
}

func (c *StatusCache) store(slug string, payload model.PublicStatusPayload) []byte {
	now := c.nowFn()
	if payload.CachedAt.IsZero() {
		payload.CachedAt = now
	}
	payload.Stale = false

	raw, err := json.Marshal(payload)
	if err != nil {
		raw = []byte("{}")
	}
	sum := sha256.Sum256(raw)
	etag := `"` + hex.EncodeToString(sum[:8]) + `"`

	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.entries[slug]; !exists {
		c.evictLocked(now)
	}
	c.entries[slug] = &cacheEntry{
		payload:   payload,
		rawJSON:   raw,
		etag:      etag,
		cachedAt:  now,
		expiresAt: now.Add(c.ttl),
	}
	return raw
}

// evictLocked makes room for a new slug: expired entries first, then the
// oldest cachedAt entries until under the bound. Caller holds mu.
func (c *StatusCache) evictLocked(now time.Time) {
	max := c.maxEntries
	if max <= 0 {
		max = DefaultStatusCacheMaxEntries
	}
	for len(c.entries) >= max {
		evicted := false
		for slug, e := range c.entries {
			if !now.Before(e.expiresAt) && !e.refreshing {
				delete(c.entries, slug)
				evicted = true
				break
			}
		}
		if evicted {
			continue
		}
		var oldestSlug string
		var oldest time.Time
		for slug, e := range c.entries {
			if oldestSlug == "" || e.cachedAt.Before(oldest) {
				oldestSlug, oldest = slug, e.cachedAt
			}
		}
		if oldestSlug == "" {
			return
		}
		delete(c.entries, oldestSlug)
	}
}

func (c *StatusCache) etagOf(slug string) string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if e, ok := c.entries[slug]; ok {
		return e.etag
	}
	return ""
}
