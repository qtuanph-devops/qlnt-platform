package redisstore

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	cacheTimeout         = 400 * time.Millisecond
	maxCachePayloadBytes = 256 * 1024
)

// Cache implements fail-open epoch-versioned read-through caching for identity.
type Cache struct {
	client *redis.Client
	keys   keys
}

func (c *Cache) epochKey() string {
	return c.keys.key("ver")
}

// Epoch returns the current identity cache epoch, defaulting to "0" on miss or error.
func (c *Cache) Epoch(ctx context.Context) string {
	if c == nil || c.client == nil {
		return "0"
	}
	opCtx, cancel := context.WithTimeout(ctx, cacheTimeout)
	defer cancel()
	val, err := c.client.Get(opCtx, c.epochKey()).Result()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			slog.Warn("redis cache epoch read failed", "key", c.epochKey(), "error", err)
		}
		return "0"
	}
	if val == "" {
		return "0"
	}
	return val
}

// BumpEpoch increments the identity cache epoch in O(1), invalidating dependent caches.
func (c *Cache) BumpEpoch(ctx context.Context) {
	if c == nil || c.client == nil {
		return
	}
	opCtx, cancel := context.WithTimeout(ctx, cacheTimeout)
	defer cancel()
	if err := c.client.Incr(opCtx, c.epochKey()).Err(); err != nil {
		slog.Warn("redis cache epoch bump failed", "key", c.epochKey(), "error", err)
	}
}

// Get decodes a cached JSON value into dst. It fails open and returns false on miss/error.
func (c *Cache) Get(ctx context.Context, key string, dst any) bool {
	if c == nil || c.client == nil {
		return false
	}
	opCtx, cancel := context.WithTimeout(ctx, cacheTimeout)
	defer cancel()
	payload, err := c.client.Get(opCtx, c.keys.key(key)).Bytes()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			slog.Warn("redis cache get failed", "key", c.keys.key(key), "error", err)
		}
		return false
	}
	if err := json.Unmarshal(payload, dst); err != nil {
		slog.Warn("redis cache decode failed", "key", c.keys.key(key), "error", err)
		return false
	}
	return true
}

// Set JSON-encodes and stores val with ttl. Errors are logged and ignored (fail-open).
func (c *Cache) Set(ctx context.Context, key string, val any, ttl time.Duration) {
	if c == nil || c.client == nil || ttl <= 0 {
		return
	}
	payload, err := json.Marshal(val)
	if err != nil {
		slog.Warn("redis cache encode failed", "key", c.keys.key(key), "error", err)
		return
	}
	if len(payload) > maxCachePayloadBytes {
		slog.Warn("redis cache entry skipped: payload exceeds cap", "key", c.keys.key(key), "bytes", len(payload), "cap", maxCachePayloadBytes)
		return
	}
	opCtx, cancel := context.WithTimeout(ctx, cacheTimeout)
	defer cancel()
	if err := c.client.Set(opCtx, c.keys.key(key), payload, ttl).Err(); err != nil {
		slog.Warn("redis cache set failed", "key", c.keys.key(key), "error", err)
	}
}

// Del removes one or more namespaced keys immediately (fail-open).
func (c *Cache) Del(ctx context.Context, keys ...string) {
	if c == nil || c.client == nil || len(keys) == 0 {
		return
	}
	fullKeys := make([]string, len(keys))
	for i, k := range keys {
		fullKeys[i] = c.keys.key(k)
	}
	opCtx, cancel := context.WithTimeout(ctx, cacheTimeout)
	defer cancel()
	if err := c.client.Del(opCtx, fullKeys...).Err(); err != nil {
		slog.Warn("redis cache del failed", "keys", fullKeys, "error", err)
	}
}
