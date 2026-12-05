package handler

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	domain "github.com/qtuanph-devops/qlnt-platform/services/property/internal/domain/occupancy"
	"github.com/qtuanph-devops/qlnt-platform/services/property/internal/platform"
)

// InternalResidentHandler serves /internal/v1/residents/**. These routes are
// only mounted behind the X-Internal-Token middleware.
type InternalResidentHandler struct {
	service *domain.Service
	logger  *slog.Logger
}

// NewInternalResidentHandler creates the internal resident handler.
func NewInternalResidentHandler(service *domain.Service, logger *slog.Logger) *InternalResidentHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &InternalResidentHandler{service: service, logger: logger}
}

// InternalResidentApartment is one apartment where the resident is active.
type InternalResidentApartment struct {
	ApartmentID     int64   `json:"apartmentId"`
	ApartmentNumber string  `json:"apartmentNumber"`
	Status          *string `json:"status"`
}

// SyncResidentApartmentsRequest is the full-set target of PUT
// /internal/v1/residents/{id}/apartments.
type SyncResidentApartmentsRequest struct {
	ApartmentNumbers []string `json:"apartmentNumbers"`
}

// SyncResidentApartmentsResponse reports the applied diff.
type SyncResidentApartmentsResponse struct {
	Added                          []string `json:"added"`
	Removed                        []string `json:"removed"`
	FirstOccupancyApartmentNumbers []string `json:"firstOccupancyApartmentNumbers"`
}

// ResidentProjectionUpsert is the body of PUT
// /internal/v1/residents/{id}/projection.
type ResidentProjectionUpsert struct {
	ResidentID int64   `json:"residentId"`
	FullName   string  `json:"fullName"`
	Email      *string `json:"email"`
	Phone      *string `json:"phone"`
	Age        *int64  `json:"age"`
	Gender     *string `json:"gender"`
	Status     *string `json:"status"`
	Role       *string `json:"role"`
}

// ListApartments handles GET /internal/v1/residents/{id}/apartments.
func (h *InternalResidentHandler) ListApartments(c *gin.Context) {
	residentID, ok := parseInternalID(c, "id")
	if !ok {
		platform.AbortWithError(c, http.StatusNotFound, "not found")
		return
	}

	apartments, err := h.service.ListResidentApartments(c.Request.Context(), residentID)
	if err != nil {
		h.writeError(c, err)
		return
	}

	items := make([]InternalResidentApartment, 0, len(apartments))
	for _, apartment := range apartments {
		items = append(items, InternalResidentApartment{
			ApartmentID:     apartment.ApartmentID,
			ApartmentNumber: apartment.ApartmentNumber,
			Status:          apartment.Status,
		})
	}
	c.JSON(http.StatusOK, items)
}

// SyncApartments handles PUT /internal/v1/residents/{id}/apartments.
func (h *InternalResidentHandler) SyncApartments(c *gin.Context) {
	residentID, ok := parseInternalID(c, "id")
	if !ok {
		platform.AbortWithError(c, http.StatusBadRequest, "invalid resident id")
		return
	}

	var request SyncResidentApartmentsRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		platform.AbortWithError(c, http.StatusBadRequest, "invalid request")
		return
	}

	result, err := h.service.SyncResidentApartments(c.Request.Context(), residentID, request.ApartmentNumbers)
	if err != nil {
		var numberNotFound *domain.ApartmentNumberNotFoundError
		if errors.As(err, &numberNotFound) {
			platform.AbortWithError(c, http.StatusBadRequest, numberNotFound.Error())
			return
		}
		h.writeError(c, err)
		return
	}

	c.JSON(http.StatusOK, SyncResidentApartmentsResponse{
		Added:                          nonNilStrings(result.Added),
		Removed:                        nonNilStrings(result.Removed),
		FirstOccupancyApartmentNumbers: nonNilStrings(result.FirstOccupancyApartmentNumbers),
	})
}

// UpsertProjection handles PUT /internal/v1/residents/{id}/projection.
func (h *InternalResidentHandler) UpsertProjection(c *gin.Context) {
	residentID, ok := parseInternalID(c, "id")
	if !ok {
		platform.AbortWithError(c, http.StatusBadRequest, "invalid resident id")
		return
	}

	var request ResidentProjectionUpsert
	if err := c.ShouldBindJSON(&request); err != nil {
		platform.AbortWithError(c, http.StatusBadRequest, "invalid request")
		return
	}

	projection := domain.Projection{
		ResidentID: request.ResidentID,
		FullName:   request.FullName,
		Email:      request.Email,
		Phone:      request.Phone,
		Age:        request.Age,
		Gender:     request.Gender,
		Status:     request.Status,
		Role:       request.Role,
	}
	if err := h.service.UpsertProjection(c.Request.Context(), residentID, projection); err != nil {
		h.writeError(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

// DeleteProjection handles DELETE /internal/v1/residents/{id}/projection. It
// is idempotent and always returns 204 for a valid path ID.
func (h *InternalResidentHandler) DeleteProjection(c *gin.Context) {
	residentID, ok := parseInternalID(c, "id")
	if !ok {
		platform.AbortWithError(c, http.StatusBadRequest, "invalid resident id")
		return
	}

	if err := h.service.DeleteProjection(c.Request.Context(), residentID); err != nil {
		h.writeError(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

func (h *InternalResidentHandler) writeError(c *gin.Context, err error) {
	abortInternalServiceError(c, h.logger, err)
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return make([]string, 0)
	}
	return values
}
