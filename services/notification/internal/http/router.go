// Package httpapi wires the notification HTTP API.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/config"
	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/http/handler"
	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/http/middleware"
	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/httpx"
	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/jwtutil"
)

// Dependencies are the runtime dependencies required by the HTTP layer.
type Dependencies struct {
	Config   *config.Config
	Logger   *slog.Logger
	JWTKey   []byte
	Admin    handler.AdminService
	User     handler.UserService
	Internal handler.InternalService
	Ready    func(ctx context.Context) error
}

// NewRouter builds the Gin engine with platform middleware and route groups.
func NewRouter(deps Dependencies) *gin.Engine {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}
	cfg := deps.Config
	if cfg == nil {
		cfg = &config.Config{}
	}

	router := gin.New()
	_ = router.SetTrustedProxies(nil)
	router.HandleMethodNotAllowed = true
	router.Use(middleware.RequestID())
	router.Use(middleware.RequestLogger(logger))
	router.Use(middleware.Recovery(logger))
	router.Use(middleware.CORS(cfg.CORSAllowedOrigins))

	router.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	router.GET("/readyz", func(c *gin.Context) {
		if deps.Ready == nil {
			c.JSON(http.StatusOK, gin.H{"status": "ok"})
			return
		}
		if err := deps.Ready(c.Request.Context()); err != nil {
			logger.Warn("readiness check failed",
				"request_id", c.GetString(middleware.ContextKeyRequestID),
				"error", err,
			)
			httpx.AbortWithError(c, http.StatusServiceUnavailable, "not ready")
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	adminHandler := handler.NewAdminHandler(deps.Admin, logger)
	userHandler := handler.NewUserHandler(deps.User, logger)
	internalHandler := handler.NewInternalHandler(deps.Internal, logger)

	admin := router.Group("/api/admin")
	admin.Use(middleware.Auth(deps.JWTKey), middleware.RequireRole(jwtutil.RoleAdmin))
	{
		admin.POST("/send-noti", adminHandler.Send)
		admin.GET("/notifications/manual", adminHandler.ListManual)
		admin.POST("/notifications/prepare-batch", adminHandler.PrepareBatch)
		admin.POST("/notifications/batch/send", adminHandler.SendBatch)
		admin.POST("/users/batch/notify", adminHandler.BatchNotifyUsers)
	}

	notifications := router.Group("/api/notifications")
	notifications.Use(middleware.Auth(deps.JWTKey))
	{
		notifications.GET("/check", userHandler.Check)
		notifications.POST("/mark-as-read", userHandler.MarkAllRead)
		notifications.PUT("/mark-as-read/:id", userHandler.MarkRead)
		notifications.DELETE("/delete/:id", userHandler.Delete)
	}

	internal := router.Group("/internal/v1")
	internal.Use(middleware.InternalToken(cfg.InternalToken))
	{
		internal.POST("/notifications", internalHandler.Create)
	}

	router.NoRoute(func(c *gin.Context) {
		httpx.AbortWithError(c, http.StatusNotFound, "not found")
	})
	router.NoMethod(func(c *gin.Context) {
		httpx.AbortWithError(c, http.StatusMethodNotAllowed, "method not allowed")
	})

	return router
}
