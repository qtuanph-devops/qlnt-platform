package handler

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	domain "github.com/qtuanph-devops/qlnt-platform/services/property/internal/domain/occupancy"
	"github.com/qtuanph-devops/qlnt-platform/services/property/internal/platform"
)

// InternalApartmentHandler serves /internal/v1/apartments/**. These routes are
// only mounted behind the X-Internal-Token middleware.
type InternalApartmentHandler struct {
	service *domain.Service
	logger  *slog.Logger
}

// NewInternalApartmentHandler creates the internal apartment handler.
func NewInternalApartmentHandler(service *domain.Service, logger *slog.Logger) *InternalApartmentHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &InternalApartmentHandler{service: service, logger: logger}
}

// InternalApartment is the internal apartment snapshot DTO.
type InternalApartment struct {
	ID              int64      `json:"id"`
	ApartmentNumber string     `json:"apartmentNumber"`
	RoomNumber      string     `json:"roomNumber"`
	Floor           *int32     `json:"floor"`
	Area            *JSONFloat `json:"area"`
	Status          *string    `json:"status"`
	Type            *string    `json:"type"`
}

// InternalOccupant is an ACTIVE occupant DTO enriched from
// resident_projection.
type InternalOccupant struct {
	ResidentID int64   `json:"residentId"`
	FullName   string  `json:"fullName"`
	Email      *string `json:"email"`
	Phone      *string `json:"phone"`
	Age        *int64  `json:"age"`
	Gender     *string `json:"gender"`
	Status     *string `json:"status"`
	Role       *string `json:"role"`
}

// AssignOccupantRequest is the body of POST
// /internal/v1/apartments/{id}/occupants.
type AssignOccupantRequest struct {
	ResidentID int64   `json:"residentId"`
	RequestID  *string `json:"requestId"`
}

// AssignOccupantResponse is the result of assigning an occupant.
type AssignOccupantResponse struct {
	FirstOccupancy  bool    `json:"firstOccupancy"`
	ApartmentStatus *string `json:"apartmentStatus"`
}

// RemoveOccupantResponse is the result of ending an occupancy.
type RemoveOccupantResponse struct {
	BecameVacant    bool    `json:"becameVacant"`
	ApartmentStatus *string `json:"apartmentStatus"`
}

// GetApartment handles GET /internal/v1/apartments/{id}.
func (h *InternalApartmentHandler) GetApartment(c *gin.Context) {
	id, ok := parseInternalID(c, "id")
	if !ok {
		platform.AbortWithError(c, http.StatusNotFound, "not found")
		return
	}

	apartment, err := h.service.GetApartment(c.Request.Context(), id)
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, toInternalApartment(apartment))
}

// GetApartmentByNumber handles GET /internal/v1/apartments/by-number/{number}.
func (h *InternalApartmentHandler) GetApartmentByNumber(c *gin.Context) {
	apartment, err := h.service.GetApartmentByNumber(c.Request.Context(), c.Param("number"))
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, toInternalApartment(apartment))
}

// ListApartments handles GET /internal/v1/apartments.
func (h *InternalApartmentHandler) ListApartments(c *gin.Context) {
	apartments, err := h.service.ListApartments(c.Request.Context())
	if err != nil {
		h.writeError(c, err)
		return
	}

	items := make([]InternalApartment, 0, len(apartments))
	for i := range apartments {
		items = append(items, toInternalApartment(&apartments[i]))
	}
	c.JSON(http.StatusOK, items)
}

// ListByFloors handles GET /internal/v1/apartments/by-floor?floors=1,2.
// Invalid or missing floors are rejected with 400 so a caller never silently
// receives an unfiltered apartment list.
func (h *InternalApartmentHandler) ListByFloors(c *gin.Context) {
	raw := strings.TrimSpace(c.Query("floors"))
	if raw == "" {
		platform.AbortWithError(c, http.StatusBadRequest, "invalid floors")
		return
	}

	parts := strings.Split(raw, ",")
	floors := make([]int32, 0, len(parts))
	for _, part := range parts {
		value, err := strconv.ParseInt(strings.TrimSpace(part), 10, 32)
		if err != nil {
			platform.AbortWithError(c, http.StatusBadRequest, "invalid floors")
			return
		}
		floors = append(floors, int32(value))
	}

	apartments, err := h.service.ListApartmentsByFloors(c.Request.Context(), floors)
	if err != nil {
		h.writeError(c, err)
		return
	}

	items := make([]InternalApartment, 0, len(apartments))
	for i := range apartments {
		items = append(items, toInternalApartment(&apartments[i]))
	}
	c.JSON(http.StatusOK, items)
}

// ListOccupants handles GET /internal/v1/apartments/{id}/occupants.
func (h *InternalApartmentHandler) ListOccupants(c *gin.Context) {
	id, ok := parseInternalID(c, "id")
	if !ok {
		platform.AbortWithError(c, http.StatusNotFound, "not found")
		return
	}

	occupants, err := h.service.ListOccupants(c.Request.Context(), id)
	if err != nil {
		h.writeError(c, err)
		return
	}

	items := make([]InternalOccupant, 0, len(occupants))
	for _, occupant := range occupants {
		items = append(items, toInternalOccupant(occupant))
	}
	c.JSON(http.StatusOK, items)
}

// AssignOccupant handles POST /internal/v1/apartments/{id}/occupants.
func (h *InternalApartmentHandler) AssignOccupant(c *gin.Context) {
	id, ok := parseInternalID(c, "id")
	if !ok {
		platform.AbortWithError(c, http.StatusBadRequest, "invalid apartment id")
		return
	}

	var request AssignOccupantRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		platform.AbortWithError(c, http.StatusBadRequest, "invalid request")
		return
	}

	requestID := ""
	if request.RequestID != nil {
		requestID = *request.RequestID
	}

	result, err := h.service.Assign(c.Request.Context(), id, request.ResidentID, requestID)
	if err != nil {
		h.writeError(c, err)
		return
	}

	c.JSON(http.StatusOK, AssignOccupantResponse{
		FirstOccupancy:  result.FirstOccupancy,
		ApartmentStatus: result.ApartmentStatus,
	})
}

// RemoveOccupant handles DELETE
// /internal/v1/apartments/{id}/occupants/{residentId}.
func (h *InternalApartmentHandler) RemoveOccupant(c *gin.Context) {
	id, ok := parseInternalID(c, "id")
	if !ok {
		platform.AbortWithError(c, http.StatusNotFound, "not found")
		return
	}
	residentID, ok := parseInternalID(c, "residentId")
	if !ok {
		platform.AbortWithError(c, http.StatusNotFound, "not found")
		return
	}

	result, err := h.service.Remove(c.Request.Context(), id, residentID)
	if err != nil {
		h.writeError(c, err)
		return
	}

	c.JSON(http.StatusOK, RemoveOccupantResponse{
		BecameVacant:    result.BecameVacant,
		ApartmentStatus: result.ApartmentStatus,
	})
}

func (h *InternalApartmentHandler) writeError(c *gin.Context, err error) {
	abortInternalServiceError(c, h.logger, err)
}

// abortInternalServiceError maps occupancy domain errors to the internal JSON
// error contract. Unknown errors never leak their message.
func abortInternalServiceError(c *gin.Context, logger *slog.Logger, err error) {
	switch {
	case errors.Is(err, domain.ErrApartmentNotFound), errors.Is(err, domain.ErrResidentNotFound),
		errors.Is(err, domain.ErrOccupancyNotFound):
		platform.AbortWithError(c, http.StatusNotFound, "not found")
	case errors.Is(err, domain.ErrInvalidResidentID), errors.Is(err, domain.ErrResidentIDMismatch), errors.Is(err, domain.ErrInvalidProjection):
		platform.AbortWithError(c, http.StatusBadRequest, err.Error())
	default:
		logger.Error("internal request failed",
			"path", c.FullPath(),
			"error", err,
		)
		platform.InternalError(c)
	}
}

// parseInternalID parses a positive int64 path parameter.
func parseInternalID(c *gin.Context, name string) (int64, bool) {
	value, err := strconv.ParseInt(c.Param(name), 10, 64)
	if err != nil || value <= 0 {
		return 0, false
	}
	return value, true
}

func toInternalApartment(apartment *domain.Apartment) InternalApartment {
	dto := InternalApartment{
		ID:              apartment.ID,
		ApartmentNumber: apartment.ApartmentNumber,
		RoomNumber:      apartment.RoomNumber,
		Floor:           apartment.Floor,
		Status:          apartment.Status,
		Type:            apartment.Type,
	}
	if apartment.Area != nil {
		area := JSONFloat(*apartment.Area)
		dto.Area = &area
	}
	return dto
}

func toInternalOccupant(occupant domain.Occupant) InternalOccupant {
	return InternalOccupant{
		ResidentID: occupant.ResidentID,
		FullName:   occupant.FullName,
		Email:      occupant.Email,
		Phone:      occupant.Phone,
		Age:        occupant.Age,
		Gender:     occupant.Gender,
		Status:     occupant.Status,
		Role:       occupant.Role,
	}
}
