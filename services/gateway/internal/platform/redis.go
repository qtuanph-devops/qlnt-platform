package platform

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	redisOpTimeout   = 400 * time.Millisecond
	redisPingTimeout = 2 * time.Second
)

var rateLimitScript = redis.NewScript(`
local current = redis.call('INCR', KEYS[1])
if current == 1 then
  redis.call('PEXPIRE', KEYS[1], ARGV[1])
end
local pttl = redis.call('PTTL', KEYS[1])
return {current, pttl}
`)

// NewRedisClient creates a fail-open Redis client. It logs a warning instead of
// failing startup if the initial ping fails, so Redis recovers automatically.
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

// RedisRateLimiter executes atomic fixed-window rate limits in Redis.
type RedisRateLimiter struct {
	client *redis.Client
}

// NewRedisRateLimiter wraps a Redis client as a RateLimiter.
func NewRedisRateLimiter(client *redis.Client) *RedisRateLimiter {
	if client == nil {
		return nil
	}
	return &RedisRateLimiter{client: client}
}

// Allow increments key within window and returns whether the request is allowed,
// remaining quota, and the remaining TTL for Retry-After.
func (l *RedisRateLimiter) Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, int, time.Duration, error) {
	if l == nil || l.client == nil || limit <= 0 || window <= 0 {
		return true, limit, 0, nil
	}
	opCtx, cancel := context.WithTimeout(ctx, redisOpTimeout)
	defer cancel()

	res, err := rateLimitScript.Run(opCtx, l.client, []string{key}, window.Milliseconds()).Slice()
	if err != nil {
		return true, limit, 0, err
	}
	if len(res) != 2 {
		return true, limit, 0, fmt.Errorf("unexpected redis rate-limit script result length %d", len(res))
	}
	count, ok := res[0].(int64)
	if !ok {
		return true, limit, 0, fmt.Errorf("unexpected redis count type %T", res[0])
	}
	pttlMs, _ := res[1].(int64)
	var retryAfter time.Duration
	if pttlMs > 0 {
		retryAfter = time.Duration(pttlMs) * time.Millisecond
	} else {
		retryAfter = window
	}
	remaining := limit - int(count)
	if remaining < 0 {
		remaining = 0
	}
	return count <= int64(limit), remaining, retryAfter, nil
}
