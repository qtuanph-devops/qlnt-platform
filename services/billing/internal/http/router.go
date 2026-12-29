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
	// Service is optional; when nil the router builds one from Repository.
	Service *domain.Service
}

// NewRouter builds the Gin engine with platform middleware and route groups.
func NewRouter(deps Dependencies) *gin.Engine {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}

	router := gin.New()
	_ = router.SetTrustedProxies(nil)
	router.HandleMethodNotAllowed = true
	router.Use(middleware.RequestID())
	router.Use(middleware.RequestLogger(logger))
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
	service := deps.Service
	if service == nil {
		service = domain.NewService(repository, deps.Property, deps.Config.QRBaseURL)
	}
	billHandler := handler.NewBillHandler(service, logger)
	adminHandler := handler.NewAdminBillHandler(service, logger)
	internalHandler := handler.NewInternalBillHandler(service, logger)
	feeUnitHandler := handler.NewFeeUnitHandler(service, logger)
	batchHandler := handler.NewBatchBillHandler(service, logger)
	utilityHandler := handler.NewUtilityBillHandler(service, logger)
	exportHandler := handler.NewExportHandler(service, logger)
	outboxHandler := handler.NewOutboxHandler(service, logger)

	api := router.Group("/api")
	api.Use(middleware.Auth(deps.JWTKey))
	{
		bills := api.Group("/bills")
		bills.GET("/list", middleware.RequireRole("ROLE_ADMIN"), billHandler.List)
		bills.GET("/filter", middleware.RequireRole("ROLE_ADMIN"), billHandler.Filter)
		bills.GET("/:id", middleware.RequireRole("ROLE_ADMIN"), billHandler.Get)
		bills.POST("/:id/mark-paid", middleware.RequireRole("ROLE_ADMIN"), billHandler.MarkPaid)
		bills.DELETE("/:id", middleware.RequireRole("ROLE_ADMIN"), billHandler.Delete)
		bills.POST("/batch", middleware.RequireRole("ROLE_ADMIN"), batchHandler.Create)
		bills.POST("/batch-update-status", middleware.RequireRole("ROLE_ADMIN"), batchHandler.UpdateStatus)

		api.GET("/fee-units", middleware.RequireRole("ROLE_ADMIN"), feeUnitHandler.List)
		api.PUT("/fee-units", middleware.RequireRole("ROLE_ADMIN"), feeUnitHandler.Update)

		api.GET("/utility-bills", middleware.RequireRole("ROLE_ADMIN"), utilityHandler.Overview)
		api.POST("/utility-bills/generate", middleware.RequireRole("ROLE_ADMIN"), utilityHandler.Generate)
		api.POST("/payments/process", billHandler.ProcessPayment)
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
		admin.GET("/export/bills", exportHandler.Bills)
	}

	internal := router.Group("/internal/v1")
	internal.Use(middleware.InternalToken(deps.Config.InternalToken))
	{
		bills := internal.Group("/bills")
		bills.POST("/first-occupancy", internalHandler.FirstOccupancy)
		bills.GET("/all", internalHandler.ListAll)
		bills.GET("", internalHandler.ListByApartment)
		bills.GET("/by-reference/:code", internalHandler.ByReference)
		bills.GET("/:id", internalHandler.Get)
		bills.POST("/:id/payments/manual", internalHandler.ManualPayment)
		internal.GET("/fee-units", internalHandler.FeeUnit)
		internal.GET("/outbox", outboxHandler.List)
		internal.POST("/outbox/:id/ack", outboxHandler.Ack)
	}

	router.NoRoute(func(c *gin.Context) {
		platform.AbortWithError(c, http.StatusNotFound, "not found")
	})
	router.NoMethod(func(c *gin.Context) {
		platform.AbortWithError(c, http.StatusMethodNotAllowed, "method not allowed")
	})

	return router
}
