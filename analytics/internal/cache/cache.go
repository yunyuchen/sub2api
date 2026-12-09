package cache

import (
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

type entry struct {
	value     any
	expiresAt time.Time
}

// Cache is a thread-safe in-memory TTL cache with singleflight deduplication and refresh cooldown.
type Cache struct {
	mu           sync.RWMutex
	items        map[string]entry
	lastRefresh  map[string]time.Time
	group        singleflight.Group
	cooldown     time.Duration
	nowFn        func() time.Time
}

// New creates a Cache with the given manual-refresh cooldown duration.
func New(refreshCooldown time.Duration) *Cache {
	if refreshCooldown <= 0 {
		refreshCooldown = 10 * time.Second
	}
	return &Cache{
		items:       make(map[string]entry),
		lastRefresh: make(map[string]time.Time),
		cooldown:    refreshCooldown,
		nowFn:       time.Now,
	}
}

// GetOrLoad returns a cached item if fresh; otherwise runs loader once via singleflight.
// When forceRefresh is true, the cache is bypassed if the per-key cooldown has elapsed.
func GetOrLoad[T any](c *Cache, key string, ttl time.Duration, forceRefresh bool, loader func() (T, error)) (T, bool, error) {
	now := c.nowFn()

	if forceRefresh {
		c.mu.Lock()
		last, ok := c.lastRefresh[key]
		if !ok || now.Sub(last) >= c.cooldown {
			c.lastRefresh[key] = now
			delete(c.items, key)
		} else {
			forceRefresh = false
		}
		c.mu.Unlock()
	}

	if !forceRefresh {
		c.mu.RLock()
		it, ok := c.items[key]
		c.mu.RUnlock()
		if ok && now.Before(it.expiresAt) {
			if typed, ok := it.value.(T); ok {
				return typed, true, nil
			}
		}
	}

	v, err, _ := c.group.Do(key, func() (any, error) {
		val, err := loader()
		if err != nil {
			return nil, err
		}
		c.mu.Lock()
		c.items[key] = entry{
			value:     val,
			expiresAt: c.nowFn().Add(ttl),
		}
		c.mu.Unlock()
		return val, nil
	})
	if err != nil {
		var zero T
		return zero, false, err
	}
	return v.(T), false, nil
}
