// Package router wires the BFF middleware and routes.
package router

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/client/transport"
	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/config"
	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/http/handler"
	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/http/middleware"
	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/httpx"
	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/jwtutil"
)

// Dependencies are the runtime dependencies required by the HTTP layer.
type Dependencies struct {
	Config  *config.Config
	Service handler.Service
	JWTKey  []byte
	Logger  *slog.Logger
}

// New builds the Gin engine with platform middleware and route groups.
func New(deps Dependencies) *gin.Engine {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}

	engine := gin.New()
	_ = engine.SetTrustedProxies(nil)
	engine.HandleMethodNotAllowed = true
	engine.Use(middleware.RequestID())
	engine.Use(propagateRequestID())
	engine.Use(middleware.RequestLogger(logger))
	engine.Use(middleware.Recovery(logger))
	engine.Use(middleware.CORS(deps.Config.CORSAllowedOrigins))

	engine.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	engine.GET("/readyz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	userHandler := handler.NewUserHandler(deps.Service, logger)
	adminHandler := handler.NewAdminHandler(deps.Service, logger)

	api := engine.Group("/api")
	api.Use(middleware.Auth(deps.JWTKey))
	api.GET("/user/apartment-detail", userHandler.ApartmentDetail)
	// Admin-only deviation: only admin pages use the resident filters.
	api.GET("/residents/filter", middleware.RequireRole(jwtutil.RoleAdmin), userHandler.FilterResidents)

	admin := engine.Group("/api")
	admin.Use(middleware.Auth(deps.JWTKey), middleware.RequireRole(jwtutil.RoleAdmin))
	admin.GET("/residents/admin/filter", adminHandler.FilterResidents)
	admin.POST("/admin/users/add", adminHandler.AddUser)
	admin.POST("/admin/users/edit/:id", adminHandler.EditUser)
	admin.POST("/admin/users/activate/:id", adminHandler.ActivateUser)
	admin.POST("/admin/users/deactivate/:id", adminHandler.DeactivateUser)
	admin.POST("/admin/users/delete/:id", adminHandler.DeleteUser)
	admin.POST("/admin/users/batch/activate", adminHandler.BatchActivate)
	admin.POST("/admin/users/batch/delete", adminHandler.BatchDelete)
	admin.GET("/export/users", adminHandler.ExportUsers)

	engine.NoRoute(func(c *gin.Context) {
		httpx.AbortWithError(c, http.StatusNotFound, "not found")
	})
	engine.NoMethod(func(c *gin.Context) {
		httpx.AbortWithError(c, http.StatusMethodNotAllowed, "method not allowed")
	})

	return engine
}

// propagateRequestID copies the Gin request ID into the standard request
// context so downstream clients can forward X-Request-ID.
func propagateRequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		requestID := c.GetString(middleware.ContextKeyRequestID)
		c.Request = c.Request.WithContext(transport.WithRequestID(c.Request.Context(), requestID))
		c.Next()
	}
}
