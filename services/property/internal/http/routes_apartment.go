package httpapi

import (
	"github.com/gin-gonic/gin"

	"github.com/qtuanph-devops/qlnt-platform/services/property/internal/http/handler"
	"github.com/qtuanph-devops/qlnt-platform/services/property/internal/http/middleware"
)

// RegisterApartmentRoutes registers the public apartment APIs on an already
// authenticated /api group.
//
// Security deviation: list and filter expose resident names, so they require
// ROLE_ADMIN even though the core allowed any authenticated user. Floors carry
// no resident PII and stays available to every authenticated user. The batch
// status endpoint is admin-only as well (the core's @PreAuthorize was not
// enforced because method security was disabled).
func RegisterApartmentRoutes(api *gin.RouterGroup, h *handler.ApartmentHandler) {
	apartments := api.Group("/apartments")
	adminOnly := middleware.RequireRole("ROLE_ADMIN")
	apartments.GET("/list", adminOnly, h.List)
	apartments.GET("/filter", adminOnly, h.Filter)
	apartments.GET("/floors", h.Floors)
	apartments.POST("/batch-update-status", adminOnly, h.BatchUpdateStatus)
}
