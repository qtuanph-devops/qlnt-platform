package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/qtuanph-devops/qlnt-platform/services/billing/internal/config"
	domain "github.com/qtuanph-devops/qlnt-platform/services/billing/internal/domain"
	"github.com/qtuanph-devops/qlnt-platform/services/billing/internal/http/handler"
	"github.com/qtuanph-devops/qlnt-platform/services/billing/internal/http/middleware"
	"github.com/qtuanph-devops/qlnt-platform/services/billing/internal/platform"
	"github.com/qtuanph-devops/qlnt-platform/services/billing/internal/repository/postgres"
)

// Dependencies are the runtime dependencies required by the HTTP layer.
type Dependencies struct {
	Config     *config.Config
	DB         *pgxpool.Pool
	Logger     *slog.Logger
	JWTKey     []byte
	Property   domain.PropertyClient
	Repository domain.Repository
}

// NewRouter builds the Gin engine with platform middleware and route groups.
func NewRouter(deps Dependencies) *gin.Engine {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}

	router := gin.New()
	router.HandleMethodNotAllowed = true
	router.Use(middleware.RequestID())
	router.Use(middleware.Recovery(logger))
	router.Use(middleware.CORS(deps.Config.CORSAllowedOrigins))

	router.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	router.GET("/readyz", func(c *gin.Context) {
		if err := platform.PingDB(c.Request.Context(), deps.DB); err != nil {
			logger.Warn("readiness check failed",
				"request_id", c.GetString(middleware.ContextKeyRequestID),
				"error", err,
			)
			platform.AbortWithError(c, http.StatusServiceUnavailable, "not ready")
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	repository := deps.Repository
	if repository == nil {
		repository = postgres.New(deps.DB, logger, deps.Config.QRBaseURL)
	}
	service := domain.NewService(repository, deps.Property, deps.Config.QRBaseURL)
	billHandler := handler.NewBillHandler(service, logger)
	adminHandler := handler.NewAdminBillHandler(service, logger)
	internalHandler := handler.NewInternalBillHandler(service, logger)

	api := router.Group("/api")
	api.Use(middleware.Auth(deps.JWTKey))
	{
		bills := api.Group("/bills")
		bills.GET("/list", billHandler.List)
		bills.GET("/filter", billHandler.Filter)
		bills.GET("/:id", billHandler.Get)
		bills.POST("/:id/mark-paid", middleware.RequireRole("ROLE_ADMIN"), billHandler.MarkPaid)
		bills.DELETE("/:id", billHandler.Delete)
	}

	admin := router.Group("/api/admin")
	admin.Use(middleware.Auth(deps.JWTKey), middleware.RequireRole("ROLE_ADMIN"))
	{
		bills := admin.Group("/bills")
		bills.GET("", adminHandler.List)
		bills.POST("", adminHandler.Create)
		bills.GET("/:id", adminHandler.Get)
		bills.PUT("/edit/:id", adminHandler.Edit)
		bills.DELETE("/:id", adminHandler.Delete)
		bills.POST("/:id/confirm-payment", adminHandler.ConfirmPayment)
	}

	internal := router.Group("/internal/v1")
	internal.Use(middleware.InternalToken(deps.Config.InternalToken))
	{
		bills := internal.Group("/bills")
		bills.POST("/first-occupancy", internalHandler.FirstOccupancy)
		bills.GET("", internalHandler.ListByApartment)
		bills.GET("/by-reference/:code", internalHandler.ByReference)
		bills.GET("/:id", internalHandler.Get)
		bills.POST("/:id/payments/manual", internalHandler.ManualPayment)
		internal.GET("/fee-units", internalHandler.FeeUnit)
	}

	router.NoRoute(func(c *gin.Context) {
		platform.AbortWithError(c, http.StatusNotFound, "not found")
	})
	router.NoMethod(func(c *gin.Context) {
		platform.AbortWithError(c, http.StatusMethodNotAllowed, "method not allowed")
	})

	return router
}
