package httpapi

import (
	"github.com/gin-gonic/gin"

	"github.com/qtuanph-devops/qlnt-platform/services/property/internal/http/handler"
)

// RegisterInternalRoutes registers the service-to-service API on the
// /internal/v1 group. The group already carries the X-Internal-Token
// middleware in router.go; no user authentication is applied here.
func RegisterInternalRoutes(
	internal *gin.RouterGroup,
	apartmentHandler *handler.InternalApartmentHandler,
	residentHandler *handler.InternalResidentHandler,
) {
	apartments := internal.Group("/apartments")
	apartments.GET("", apartmentHandler.ListApartments)
	apartments.GET("/by-floor", apartmentHandler.ListByFloors)
	apartments.GET("/by-number/:number", apartmentHandler.GetApartmentByNumber)
	apartments.GET("/:id", apartmentHandler.GetApartment)
	apartments.GET("/:id/occupants", apartmentHandler.ListOccupants)
	apartments.POST("/:id/occupants", apartmentHandler.AssignOccupant)
	apartments.DELETE("/:id/occupants/:residentId", apartmentHandler.RemoveOccupant)

	residents := internal.Group("/residents")
	residents.GET("/:id/apartments", residentHandler.ListApartments)
	residents.PUT("/:id/apartments", residentHandler.SyncApartments)
	residents.POST("/:id/apartments/:apartmentNumber/billing-complete", residentHandler.CompleteBilling)
	residents.PUT("/:id/projection", residentHandler.UpsertProjection)
	residents.DELETE("/:id/projection", residentHandler.DeleteProjection)
}
