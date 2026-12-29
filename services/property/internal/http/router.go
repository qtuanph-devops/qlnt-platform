package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/qtuanph-devops/qlnt-platform/services/property/internal/config"
	apartmentdomain "github.com/qtuanph-devops/qlnt-platform/services/property/internal/domain/apartment"
	occupancydomain "github.com/qtuanph-devops/qlnt-platform/services/property/internal/domain/occupancy"
	"github.com/qtuanph-devops/qlnt-platform/services/property/internal/http/handler"
	"github.com/qtuanph-devops/qlnt-platform/services/property/internal/http/middleware"
	"github.com/qtuanph-devops/qlnt-platform/services/property/internal/platform"
	apartmentrepo "github.com/qtuanph-devops/qlnt-platform/services/property/internal/repository/apartment"
	occupancyrepo "github.com/qtuanph-devops/qlnt-platform/services/property/internal/repository/occupancy"
)

// Dependencies are the runtime dependencies required by the HTTP layer.
type Dependencies struct {
	Config    *config.Config
	DB        *pgxpool.Pool
	Logger    *slog.Logger
	JWTKey    []byte
	Validator *validator.Validate
	Cache     *platform.RedisCache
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

	// Public API. Authentication only; the batch status endpoint additionally
	// enforces ROLE_ADMIN inside the route group.
	apartmentRepo := apartmentrepo.NewPostgresRepository(deps.DB, logger)
	apartmentService := apartmentdomain.NewService(apartmentRepo)
	if deps.Cache != nil {
		apartmentService.SetCache(deps.Cache)
	}
	apartmentHandler := handler.NewApartmentHandler(apartmentService, logger)
	adminHandler := handler.NewAdminApartmentHandler(apartmentService, logger)

	occupancyRepo := occupancyrepo.NewPostgresRepository(deps.DB, logger)
	occupancyService := occupancydomain.NewService(occupancyRepo)
	if deps.Cache != nil {
		occupancyService.SetCache(deps.Cache)
	}
	internalApartmentHandler := handler.NewInternalApartmentHandler(occupancyService, logger)
	internalResidentHandler := handler.NewInternalResidentHandler(occupancyService, logger)

	api := router.Group("/api")
	api.Use(middleware.Auth(deps.JWTKey))
	RegisterApartmentRoutes(api, apartmentHandler)

	// Admin API. Authentication plus ROLE_ADMIN.
	admin := router.Group("/api/admin")
	admin.Use(middleware.Auth(deps.JWTKey), middleware.RequireRole("ROLE_ADMIN"))
	RegisterAdminRoutes(admin, adminHandler)

	// Internal service-to-service API guarded by X-Internal-Token.
	internal := router.Group("/internal/v1")
	internal.Use(middleware.InternalToken(deps.Config.InternalToken))
	RegisterInternalRoutes(internal, internalApartmentHandler, internalResidentHandler)

	router.NoRoute(func(c *gin.Context) {
		platform.AbortWithError(c, http.StatusNotFound, "not found")
	})
	router.NoMethod(func(c *gin.Context) {
		platform.AbortWithError(c, http.StatusMethodNotAllowed, "method not allowed")
	})

	return router
}
