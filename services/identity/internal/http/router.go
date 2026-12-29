// Package httpapi wires the identity Gin router.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/qtuanph-devops/qlnt-platform/services/identity/internal/config"
	"github.com/qtuanph-devops/qlnt-platform/services/identity/internal/http/handler"
	"github.com/qtuanph-devops/qlnt-platform/services/identity/internal/http/middleware"
	"github.com/qtuanph-devops/qlnt-platform/services/identity/internal/httpx"
	"github.com/qtuanph-devops/qlnt-platform/services/identity/internal/jwtutil"
)

// ReadyCheck verifies downstream dependencies for /readyz.
type ReadyCheck func(ctx context.Context) error

// Services are the application ports required by the router.
type Services struct {
	Auth     handler.AuthService
	User     handler.UserService
	Admin    handler.AdminService
	Internal handler.InternalService
}

// Dependencies are the runtime dependencies of the HTTP layer.
type Dependencies struct {
	Config   *config.Config
	Logger   *slog.Logger
	JWTKey   []byte
	Ready    ReadyCheck
	Services Services
}

// NewRouter builds the Gin engine with shared middleware and all routes.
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
		if deps.Ready != nil {
			if err := deps.Ready(c.Request.Context()); err != nil {
				logger.Warn("readiness check failed",
					"request_id", c.GetString(middleware.ContextKeyRequestID),
					"error", err,
				)
				httpx.AbortWithError(c, http.StatusServiceUnavailable, "not ready")
				return
			}
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	authHandler := handler.NewAuthHandler(deps.Services.Auth, logger, cfg.RegistrationCookieSecure)
	userHandler := handler.NewUserHandler(deps.Services.User, logger)
	adminHandler := handler.NewAdminHandler(deps.Services.Admin, logger)
	internalUserHandler := handler.NewInternalUserHandler(deps.Services.Internal, logger)
	internalResidentHandler := handler.NewInternalResidentHandler(deps.Services.Internal, logger)

	api := router.Group("/api")
	registerAuthRoutes(api.Group("/auth"), authHandler)

	user := api.Group("/user")
	user.Use(middleware.Auth(deps.JWTKey))
	registerUserRoutes(user, userHandler)

	// /admin/** (home and change-password included) is administrative only;
	// regular users use /api/user/**.
	adminRoot := router.Group("/admin")
	adminRoot.Use(middleware.Auth(deps.JWTKey), middleware.RequireRole(jwtutil.RoleAdmin))
	registerAdminHomeRoutes(adminRoot, adminHandler)

	adminUsers := api.Group("/admin/users")
	adminUsers.Use(middleware.Auth(deps.JWTKey), middleware.RequireRole(jwtutil.RoleAdmin))
	registerAdminUserRoutes(adminUsers, adminHandler)

	internal := router.Group("/internal/v1")
	internal.Use(middleware.InternalToken(cfg.InternalToken))
	registerInternalRoutes(internal, internalUserHandler, internalResidentHandler)

	router.NoRoute(func(c *gin.Context) {
		httpx.AbortWithError(c, http.StatusNotFound, "not found")
	})
	router.NoMethod(func(c *gin.Context) {
		httpx.AbortWithError(c, http.StatusMethodNotAllowed, "method not allowed")
	})
	return router
}
