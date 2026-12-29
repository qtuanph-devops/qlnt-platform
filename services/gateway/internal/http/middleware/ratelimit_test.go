package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

type fakeRateLimiter struct {
	counts map[string]int
	err    error
	lastIP string
}

func newFakeRateLimiter() *fakeRateLimiter {
	return &fakeRateLimiter{counts: make(map[string]int)}
}

func (f *fakeRateLimiter) Allow(_ context.Context, key string, limit int, window time.Duration) (bool, int, time.Duration, error) {
	if f.err != nil {
		return true, limit, 0, f.err
	}
	f.lastIP = key
	f.counts[key]++
	remaining := limit - f.counts[key]
	if remaining < 0 {
		remaining = 0
	}
	return f.counts[key] <= limit, remaining, window, nil
}

func TestRateLimitBucketsHeadersAndALBIP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	limiter := newFakeRateLimiter()
	router := gin.New()
	router.Use(RateLimit(limiter, RateLimitConfig{
		APILimit:  2,
		AuthLimit: 1,
		Window:    30 * time.Second,
	}, nil))
	router.GET("/healthz", func(c *gin.Context) { c.Status(http.StatusOK) })
	router.POST("/api/auth/login", func(c *gin.Context) { c.Status(http.StatusOK) })
	router.GET("/api/apartments/list", func(c *gin.Context) { c.Status(http.StatusOK) })

	// Health check is skipped.
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK || len(limiter.counts) != 0 {
		t.Fatalf("expected healthz skipped, code=%d counts=%v", w.Code, limiter.counts)
	}

	// First login allowed with auth bucket using leftmost X-Forwarded-For IP.
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	req.Header.Set("X-Forwarded-For", "203.0.113.10, 10.0.0.1")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("first login got %d", w.Code)
	}
	if w.Header().Get("X-RateLimit-Limit") != "1" || w.Header().Get("X-RateLimit-Remaining") != "0" {
		t.Fatalf("unexpected headers: limit=%q rem=%q", w.Header().Get("X-RateLimit-Limit"), w.Header().Get("X-RateLimit-Remaining"))
	}
	if limiter.lastIP != "gateway:rl:auth:203.0.113.10" {
		t.Fatalf("unexpected key %q", limiter.lastIP)
	}

	// Second login rejected with 429 and Retry-After.
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	req.Header.Set("X-Forwarded-For", "203.0.113.10, 10.0.0.1")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Fatalf("expected 429 with Retry-After, got %d retry=%q", w.Code, w.Header().Get("Retry-After"))
	}

	// API route uses separate bucket.
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/apartments/list", nil)
	req.Header.Set("X-Forwarded-For", "203.0.113.10")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK || w.Header().Get("X-RateLimit-Limit") != "2" {
		t.Fatalf("expected API allowed with limit 2, got %d limit=%q", w.Code, w.Header().Get("X-RateLimit-Limit"))
	}
}

func TestRateLimitFailOpenOnRedisError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	limiter := &fakeRateLimiter{err: errors.New("redis down")}
	router := gin.New()
	router.Use(RateLimit(limiter, RateLimitConfig{APILimit: 1, AuthLimit: 1, Window: time.Minute}, nil))
	router.GET("/api/apartments/list", func(c *gin.Context) { c.Status(http.StatusOK) })

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/apartments/list", nil)
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected fail-open 200, got %d", w.Code)
	}
}
