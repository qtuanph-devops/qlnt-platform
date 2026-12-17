package httpapi

import (
	"github.com/gin-gonic/gin"

	"github.com/qtuanph-devops/qlnt-platform/services/property/internal/http/handler"
)

// RegisterAdminRoutes registers the admin apartment APIs on the /api/admin
// group. The group already enforces authentication and ROLE_ADMIN.
func RegisterAdminRoutes(admin *gin.RouterGroup, h *handler.AdminApartmentHandler) {
	apartments := admin.Group("/apartment-list")
	apartments.GET("", h.List)
	apartments.POST("/add-apartment", h.Create)
	apartments.GET("/residents/:apartmentId", h.Residents)
	apartments.GET("/edit-apartment/:id", h.GetForEdit)
	apartments.POST("/edit-apartment", h.Update)
	apartments.DELETE("/delete/:id", h.Delete)
}
