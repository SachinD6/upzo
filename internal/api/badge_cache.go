package api

import (
	"crypto/sha256"
	"encoding/hex"
	"sync"
	"time"
)

// BadgeCacheTTL and DefaultBadgeCacheMaxEntries bound the in-memory SVG
// badge cache. Badges are embedded in high-traffic READMEs, so a short TTL
// with a hard size cap serves nearly all requests without touching the DB.
const (
	BadgeCacheTTL               = 15 * time.Second
	DefaultBadgeCacheMaxEntries = 2000
)

type badgeCacheEntry struct {
	svg       []byte
	etag      string
	expiresAt time.Time
	cachedAt  time.Time
}

// BadgeCache is a small TTL + ETag cache for rendered monitor badges.
// Loader errors (including not-found) are never cached.
type BadgeCache struct {
	mu         sync.RWMutex
	entries    map[string]*badgeCacheEntry
	ttl        time.Duration
	maxEntries int
	nowFn      func() time.Time
}

func NewBadgeCache() *BadgeCache {
	return &BadgeCache{
		entries:    make(map[string]*badgeCacheEntry),
		ttl:        BadgeCacheTTL,
		maxEntries: DefaultBadgeCacheMaxEntries,
		nowFn:      func() time.Time { return time.Now().UTC() },
	}
}

// Get returns svg, etag, and hit=true when a fresh entry exists.
func (c *BadgeCache) Get(slug string) (svg []byte, etag string, hit bool) {
	now := c.nowFn()
	c.mu.RLock()
	defer c.mu.RUnlock()
	e, ok := c.entries[slug]
	if !ok || !now.Before(e.expiresAt) {
		return nil, "", false
	}
	return append([]byte(nil), e.svg...), e.etag, true
}

// Put stores svg for slug, computing its ETag, evicting expired then oldest
// entries to stay within the bound. Returns the ETag.
func (c *BadgeCache) Put(slug string, svg []byte) string {
	sum := sha256.Sum256(svg)
	etag := `"` + hex.EncodeToString(sum[:8]) + `"`
	now := c.nowFn()
	stored := append([]byte(nil), svg...)

	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.entries[slug]; !exists {
		c.evictLocked(now)
	}
	c.entries[slug] = &badgeCacheEntry{
		svg:       stored,
		etag:      etag,
		expiresAt: now.Add(c.ttl),
		cachedAt:  now,
	}
	return etag
}

// Invalidate removes one slug, or every entry when slug is empty.
func (c *BadgeCache) Invalidate(slug string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if slug == "" {
		clear(c.entries)
		return
	}
	delete(c.entries, slug)
}

func (c *BadgeCache) evictLocked(now time.Time) {
	max := c.maxEntries
	if max <= 0 {
		max = DefaultBadgeCacheMaxEntries
	}
	for len(c.entries) >= max {
		evicted := false
		for slug, e := range c.entries {
			if !now.Before(e.expiresAt) {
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
