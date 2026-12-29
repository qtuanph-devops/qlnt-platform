// Package httpapi wires the gateway middleware and HTTP routes.
package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/qtuanph-devops/qlnt-platform/services/gateway/internal/config"
	"github.com/qtuanph-devops/qlnt-platform/services/gateway/internal/http/middleware"
	"github.com/qtuanph-devops/qlnt-platform/services/gateway/internal/httpx"
)

// Dependencies are the runtime dependencies required by the HTTP layer.
type Dependencies struct {
	Config      *config.Config
	Logger      *slog.Logger
	Upstream    http.Handler
	RateLimiter middleware.RateLimiter
}

// NewRouter builds the Gin engine with platform middleware and the proxy fallback.
func NewRouter(deps Dependencies) *gin.Engine {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}

	router := gin.New()
	_ = router.SetTrustedProxies(nil)
	router.Use(middleware.RequestID())
	router.Use(middleware.RequestLogger(logger))
	router.Use(middleware.Recovery(logger))
	router.Use(middleware.CORS(deps.Config.CORSAllowedOrigins))
	if deps.RateLimiter != nil {
		router.Use(middleware.RateLimit(deps.RateLimiter, middleware.RateLimitConfig{
			APILimit:  deps.Config.RateLimitAPI,
			AuthLimit: deps.Config.RateLimitAuth,
			Window:    deps.Config.RateLimitWindow,
		}, logger))
	}

	// The gateway owns these endpoints. Upstream health and readiness paths are
	// deliberately never proxied.
	router.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	router.GET("/readyz", func(c *gin.Context) {
		if deps.Upstream == nil {
			httpx.AbortWithError(c, http.StatusServiceUnavailable, "not ready")
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	router.NoRoute(func(c *gin.Context) {
		// RequestID middleware generates the ID when the client omitted it;
		// copy it onto the inbound request so the proxy forwards it upstream.
		if requestID := c.GetString(middleware.ContextKeyRequestID); requestID != "" {
			c.Request.Header.Set(middleware.HeaderRequestID, requestID)
		}
		deps.Upstream.ServeHTTP(c.Writer, c.Request)
	})

	return router
}
