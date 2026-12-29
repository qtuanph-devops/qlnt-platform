package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	redisOpTimeout       = 400 * time.Millisecond
	redisPingTimeout     = 2 * time.Second
	maxCachePayloadBytes = 256 * 1024
)

// NewRedisClient creates a fail-open Redis client. Returns (nil, nil) when REDIS_URL is empty.
func NewRedisClient(ctx context.Context, rawURL string, logger *slog.Logger) (*redis.Client, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil, nil
	}
	options, err := redis.ParseURL(rawURL)
	if err != nil {
		return nil, fmt.Errorf("parse REDIS_URL: %w", err)
	}
	options.DialTimeout = 2 * time.Second
	options.ReadTimeout = 500 * time.Millisecond
	options.WriteTimeout = 500 * time.Millisecond
	options.PoolSize = 20
	options.MinIdleConns = 2
	options.MaxRetries = 1

	client := redis.NewClient(options)
	pingCtx, cancel := context.WithTimeout(ctx, redisPingTimeout)
	defer cancel()
	if err := client.Ping(pingCtx).Err(); err != nil && logger != nil {
		logger.Warn("redis ping failed on startup; continuing in fail-open mode", "error", err)
	}
	return client, nil
}

// RedisCache provides fail-open epoch-versioned caching and distributed locking.
type RedisCache struct {
	client *redis.Client
	prefix string
	logger *slog.Logger
}

// NewRedisCache creates a namespaced RedisCache. Returns nil when client is nil.
func NewRedisCache(client *redis.Client, prefix string, logger *slog.Logger) *RedisCache {
	if client == nil {
		return nil
	}
	prefix = strings.Trim(strings.TrimSpace(prefix), ":")
	if prefix == "" {
		prefix = "billing"
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &RedisCache{client: client, prefix: prefix, logger: logger}
}

func (c *RedisCache) key(suffix string) string {
	return c.prefix + ":" + suffix
}

func (c *RedisCache) epochKey() string {
	return c.prefix + ":ver"
}

// Epoch returns the current billing cache epoch, defaulting to "0".
func (c *RedisCache) Epoch(ctx context.Context) string {
	if c == nil || c.client == nil {
		return "0"
	}
	opCtx, cancel := context.WithTimeout(ctx, redisOpTimeout)
	defer cancel()
	val, err := c.client.Get(opCtx, c.epochKey()).Result()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			c.logger.Warn("redis epoch read failed", "key", c.epochKey(), "error", err)
		}
		return "0"
	}
	if val == "" {
		return "0"
	}
	return val
}

// BumpEpoch increments the billing epoch counter in O(1).
func (c *RedisCache) BumpEpoch(ctx context.Context) {
	if c == nil || c.client == nil {
		return
	}
	opCtx, cancel := context.WithTimeout(ctx, redisOpTimeout)
	defer cancel()
	if err := c.client.Incr(opCtx, c.epochKey()).Err(); err != nil {
		c.logger.Warn("redis epoch bump failed", "key", c.epochKey(), "error", err)
	}
}

// Get decodes a JSON cache entry into dst. Returns false on miss or error.
func (c *RedisCache) Get(ctx context.Context, key string, dst any) bool {
	if c == nil || c.client == nil {
		return false
	}
	opCtx, cancel := context.WithTimeout(ctx, redisOpTimeout)
	defer cancel()
	payload, err := c.client.Get(opCtx, c.key(key)).Bytes()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			c.logger.Warn("redis cache get failed", "key", c.key(key), "error", err)
		}
		return false
	}
	if err := json.Unmarshal(payload, dst); err != nil {
		c.logger.Warn("redis cache decode failed", "key", c.key(key), "error", err)
		return false
	}
	return true
}

// Set JSON-encodes and saves val with ttl.
func (c *RedisCache) Set(ctx context.Context, key string, val any, ttl time.Duration) {
	if c == nil || c.client == nil || ttl <= 0 {
		return
	}
	payload, err := json.Marshal(val)
	if err != nil {
		c.logger.Warn("redis cache encode failed", "key", c.key(key), "error", err)
		return
	}
	if len(payload) > maxCachePayloadBytes {
		c.logger.Warn("redis cache entry skipped: payload exceeds cap", "key", c.key(key), "bytes", len(payload), "cap", maxCachePayloadBytes)
		return
	}
	opCtx, cancel := context.WithTimeout(ctx, redisOpTimeout)
	defer cancel()
	if err := c.client.Set(opCtx, c.key(key), payload, ttl).Err(); err != nil {
		c.logger.Warn("redis cache set failed", "key", c.key(key), "error", err)
	}
}

// Del removes one or more namespaced keys immediately (fail-open).
func (c *RedisCache) Del(ctx context.Context, keys ...string) {
	if c == nil || c.client == nil || len(keys) == 0 {
		return
	}
	fullKeys := make([]string, len(keys))
	for i, k := range keys {
		fullKeys[i] = c.key(k)
	}
	opCtx, cancel := context.WithTimeout(ctx, redisOpTimeout)
	defer cancel()
	if err := c.client.Del(opCtx, fullKeys...).Err(); err != nil {
		c.logger.Warn("redis cache del failed", "keys", fullKeys, "error", err)
	}
}

// TryLock acquires a short-lived distributed lock via SET NX EX. On Redis errors
// it fails open (returns true) because DB reminder_sent_on guards idempotency.
func (c *RedisCache) TryLock(ctx context.Context, key string, ttl time.Duration) bool {
	if c == nil || c.client == nil || ttl <= 0 {
		return true
	}
	opCtx, cancel := context.WithTimeout(ctx, redisOpTimeout)
	defer cancel()
	ok, err := c.client.SetNX(opCtx, c.key(key), "1", ttl).Result()
	if err != nil {
		c.logger.Warn("redis trylock failed; failing open", "key", c.key(key), "error", err)
		return true
	}
	return ok
}
