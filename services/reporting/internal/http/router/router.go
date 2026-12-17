// Package router wires the reporting HTTP middleware and routes.
package router

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/client"
	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/config"
	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/http/handler"
	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/http/middleware"
	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/httpx"
	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/jwtutil"
)

// Dependencies are the runtime dependencies required by the HTTP layer.
type Dependencies struct {
	Config  *config.Config
	Service handler.ReportingService
	JWTKey  []byte
	Logger  *slog.Logger
}

// New builds the Gin engine with middleware and admin reporting/export routes.
func New(deps Dependencies) *gin.Engine {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}
	var allowedOrigins []string
	if deps.Config != nil {
		allowedOrigins = deps.Config.CORSAllowedOrigins
	}

	engine := gin.New()
	_ = engine.SetTrustedProxies(nil)
	engine.HandleMethodNotAllowed = true
	engine.Use(middleware.RequestID())
	engine.Use(propagateRequestID())
	engine.Use(middleware.RequestLogger(logger))
	engine.Use(middleware.Recovery(logger))
	engine.Use(middleware.CORS(allowedOrigins))

	engine.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	engine.GET("/readyz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	h := handler.NewReportingHandler(deps.Service, logger)

	admin := engine.Group("/api")
	admin.Use(middleware.Auth(deps.JWTKey), middleware.RequireRole(jwtutil.RoleAdmin))
	{
		admin.GET("/reports/revenue", h.Revenue)
		admin.GET("/reports/apartments", h.Apartments)
		admin.GET("/reports/overview", h.Overview)
		admin.GET("/admin/export/bills", h.ExportBills)
		admin.GET("/export/apartments", h.ExportApartments)
		admin.GET("/export/users", h.ExportUsers)
	}

	engine.NoRoute(func(c *gin.Context) {
		httpx.AbortWithError(c, http.StatusNotFound, "not found")
	})
	engine.NoMethod(func(c *gin.Context) {
		httpx.AbortWithError(c, http.StatusMethodNotAllowed, "method not allowed")
	})

	return engine
}

func propagateRequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		requestID := c.GetString(middleware.ContextKeyRequestID)
		c.Request = c.Request.WithContext(client.WithRequestID(c.Request.Context(), requestID))
		c.Next()
	}
}
