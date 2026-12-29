package middleware

import (
	"context"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/qtuanph-devops/qlnt-platform/services/gateway/internal/httpx"
)

// RateLimiter checks distributed rate limits for a single key.
type RateLimiter interface {
	Allow(ctx context.Context, key string, limit int, window time.Duration) (allowed bool, remaining int, retryAfter time.Duration, err error)
}

// RateLimitConfig controls gateway rate-limit buckets.
type RateLimitConfig struct {
	APILimit  int
	AuthLimit int
	Window    time.Duration
}

var authPaths = map[string]struct{}{
	"/api/auth/login":           {},
	"/api/auth/register":        {},
	"/api/auth/send-otp":        {},
	"/api/auth/resend-otp":      {},
	"/api/auth/verify-otp":      {},
	"/api/auth/forgot-password": {},
	"/api/auth/reset-password":  {},
}

// RateLimit enforces fail-open Redis-backed rate limits behind AWS ALB.
func RateLimit(limiter RateLimiter, cfg RateLimitConfig, logger *slog.Logger) gin.HandlerFunc {
	if logger == nil {
		logger = slog.Default()
	}
	apiLimit := cfg.APILimit
	if apiLimit <= 0 {
		apiLimit = 300
	}
	authLimit := cfg.AuthLimit
	if authLimit <= 0 {
		authLimit = 60
	}
	window := cfg.Window
	if window <= 0 {
		window = 60 * time.Second
	}

	return func(c *gin.Context) {
		if limiter == nil || c.Request.Method == http.MethodOptions {
			c.Next()
			return
		}
		path := c.Request.URL.Path
		if path == "/healthz" || path == "/readyz" {
			c.Next()
			return
		}

		bucket := "api"
		limit := apiLimit
		if _, isAuth := authPaths[path]; isAuth {
			bucket = "auth"
			limit = authLimit
		}

		clientIP := extractClientIP(c)
		key := "gateway:rl:" + bucket + ":" + clientIP

		allowed, remaining, retryAfter, err := limiter.Allow(c.Request.Context(), key, limit, window)
		if err != nil {
			logger.Warn("rate limit check failed; failing open", "key", key, "error", err)
			c.Next()
			return
		}

		c.Header("X-RateLimit-Limit", strconv.Itoa(limit))
		c.Header("X-RateLimit-Remaining", strconv.Itoa(remaining))
		if !allowed {
			secs := int(math.Ceil(retryAfter.Seconds()))
			if secs < 1 {
				secs = 1
			}
			c.Header("Retry-After", strconv.Itoa(secs))
			httpx.AbortWithError(c, http.StatusTooManyRequests, "too many requests")
			return
		}
		c.Next()
	}
}

// extractClientIP prefers the leftmost IP in X-Forwarded-For (set by AWS ALB)
// and falls back to Gin's ClientIP when the header is absent.
func extractClientIP(c *gin.Context) string {
	if xff := c.GetHeader("X-Forwarded-For"); xff != "" {
		for _, part := range strings.Split(xff, ",") {
			ip := strings.TrimSpace(part)
			if ip != "" {
				return ip
			}
		}
	}
	if ip := strings.TrimSpace(c.ClientIP()); ip != "" {
		return ip
	}
	return "unknown"
}
