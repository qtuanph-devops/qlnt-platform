package httpapi

import (
	"github.com/gin-gonic/gin"

	"github.com/qtuanph-devops/qlnt-platform/services/property/internal/http/handler"
	"github.com/qtuanph-devops/qlnt-platform/services/property/internal/http/middleware"
)

// RegisterApartmentRoutes registers the public apartment APIs on an already
// authenticated /api group. The batch status endpoint additionally requires
// ROLE_ADMIN (intentional deviation from the core, whose @PreAuthorize is not
// enforced because method security is disabled).
func RegisterApartmentRoutes(api *gin.RouterGroup, h *handler.ApartmentHandler) {
	apartments := api.Group("/apartments")
	apartments.GET("/list", h.List)
	apartments.GET("/filter", h.Filter)
	apartments.GET("/floors", h.Floors)
	apartments.POST("/batch-update-status",
		middleware.RequireRole("ROLE_ADMIN"),
		h.BatchUpdateStatus,
	)
}
