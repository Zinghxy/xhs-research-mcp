package main

import (
	"crypto/sha256"
	"encoding/json"
	"sync"
	"time"
)

type cacheEntry struct {
	data    []byte
	expires time.Time
}

type ResultCache struct {
	mu      sync.Mutex
	entries map[[32]byte]cacheEntry
}

func cacheKey(parts ...any) [32]byte {
	data, err := json.Marshal(parts)
	if err != nil {
		panic(err)
	}
	return sha256.Sum256(data)
}

func (c *ResultCache) get(key [32]byte, target any) bool {
	c.mu.Lock()
	entry, ok := c.entries[key]
	if ok && !time.Now().Before(entry.expires) {
		delete(c.entries, key)
		ok = false
	}
	c.mu.Unlock()
	return ok && json.Unmarshal(entry.data, target) == nil
}

func (c *ResultCache) put(key [32]byte, result any, ttl time.Duration) {
	data, err := json.Marshal(result)
	if err != nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[[32]byte]cacheEntry)
	}
	now := time.Now()
	for k, entry := range c.entries {
		if !now.Before(entry.expires) {
			delete(c.entries, k)
		}
	}
	if len(c.entries) >= 512 {
		var oldest [32]byte
		var expiry time.Time
		for k, entry := range c.entries {
			if expiry.IsZero() || entry.expires.Before(expiry) {
				oldest, expiry = k, entry.expires
			}
		}
		delete(c.entries, oldest)
	}
	c.entries[key] = cacheEntry{data: data, expires: now.Add(ttl)}
}

func (c *ResultCache) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.entries)
}
