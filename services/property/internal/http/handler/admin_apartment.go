package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sort"
	"strconv"

	"github.com/gin-gonic/gin"

	domain "github.com/qtuanph-devops/qlnt-platform/services/property/internal/domain/apartment"
)

// AdminApartmentService is the subset of the apartment domain service used by
// the admin endpoints. *domain.Service satisfies it; tests provide a fake.
type AdminApartmentService interface {
	ListAll(ctx context.Context) ([]domain.Apartment, error)
	Create(ctx context.Context, input domain.CreateInput) (*domain.Apartment, error)
	Update(ctx context.Context, input domain.UpdateInput) error
	Delete(ctx context.Context, id int64) error
	GetByID(ctx context.Context, id int64) (*domain.Apartment, error)
	ListResidents(ctx context.Context, apartmentID int64) ([]domain.ResidentView, error)
}

// AdminApartmentHandler serves the admin apartment CRUD endpoints.
type AdminApartmentHandler struct {
	service AdminApartmentService
	logger  *slog.Logger
}

// NewAdminApartmentHandler creates an admin apartment HTTP handler.
func NewAdminApartmentHandler(service AdminApartmentService, logger *slog.Logger) *AdminApartmentHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &AdminApartmentHandler{service: service, logger: logger}
}

// AdminApartment is the raw Apartment entity shape returned by the admin list
// and edit endpoints. Status and Type stay pointers because the core returns
// the raw entity and does not call .name() on this path.
type AdminApartment struct {
	ID              int64      `json:"id"`
	ApartmentNumber string     `json:"apartmentNumber"`
	RoomNumber      string     `json:"roomNumber"`
	Floor           *int32     `json:"floor"`
	Area            *JSONFloat `json:"area"`
	Status          *string    `json:"status"`
	// IsActive is a frontend compatibility extension used by the batch bill
	// form. It is derived from status and is not a stored column.
	IsActive bool `json:"isActive"`
	// BillIDs is always an empty array: bills belong to billing and property
	// v1 does not read them (D2).
	BillIDs     []int64 `json:"billIds"`
	ResidentIDs []int64 `json:"residentIds"`
	Type        *string `json:"type"`
}

// AdminApartmentResident is the resident shape of GET
// /api/admin/apartment-list/residents/{apartmentId}. Nullable projection
// columns stay pointers so JSON nulls survive.
type AdminApartmentResident struct {
	ID               int64    `json:"id"`
	FullName         string   `json:"fullName"`
	Email            *string  `json:"email"`
	Phone            *string  `json:"phone"`
	Age              *int64   `json:"age"`
	Gender           *string  `json:"gender"`
	ApartmentNumbers []string `json:"apartmentNumbers"`
	Role             *string  `json:"role"`
	Status           *string  `json:"status"`
}

// AdminApartmentCreateRequest is the body of POST
// /api/admin/apartment-list/add-apartment.
//
// Status is decoded but intentionally ignored: the core never applies it and
// new apartments are always VACANT (D5). There is no validation on purpose.
type AdminApartmentCreateRequest struct {
	ApartmentNumber *string  `json:"apartmentNumber"`
	RoomNumber      *string  `json:"roomNumber"`
	Floor           *int32   `json:"floor"`
	Area            *float64 `json:"area"`
	Status          *string  `json:"status"`
	Type            *string  `json:"type"`
}

// AdminApartmentUpdateRequest is the body of POST
// /api/admin/apartment-list/edit-apartment. The core treats apartmentNumber
// as the lookup key and ignores id and type.
type AdminApartmentUpdateRequest struct {
	ID              int64    `json:"id"`
	ApartmentNumber string   `json:"apartmentNumber"`
	RoomNumber      *string  `json:"roomNumber"`
	Floor           *int32   `json:"floor"`
	Area            *float64 `json:"area"`
	Status          *string  `json:"status"`
	Type            *string  `json:"type"`
}

// List handles GET /api/admin/apartment-list.
func (h *AdminApartmentHandler) List(c *gin.Context) {
	apartments, err := h.service.ListAll(c.Request.Context())
	if err != nil {
		h.writeRuntimeError(c, err)
		return
	}

	items := make([]AdminApartment, 0, len(apartments))
	for _, item := range apartments {
		items = append(items, toAdminApartment(item))
	}
	c.JSON(http.StatusOK, items)
}

// Create handles POST /api/admin/apartment-list/add-apartment.
//
// The request is deliberately not validated (D5); database failures surface as
// the core-style 500 plain text response.
func (h *AdminApartmentHandler) Create(c *gin.Context) {
	var request AdminApartmentCreateRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		// The core has no dedicated binding-error handler for this path; a
		// malformed body falls through to GlobalExceptionHandler as 500 text.
		h.writeRuntimeError(c, err)
		return
	}

	input := domain.CreateInput{
		ApartmentNumber: request.ApartmentNumber,
		RoomNumber:      request.RoomNumber,
		Floor:           request.Floor,
		Area:            request.Area,
		Type:            request.Type,
	}
	if _, err := h.service.Create(c.Request.Context(), input); err != nil {
		h.writeRuntimeError(c, err)
		return
	}

	c.String(http.StatusCreated, "Apartment created successfully")
}

// Residents handles GET /api/admin/apartment-list/residents/{apartmentId}.
func (h *AdminApartmentHandler) Residents(c *gin.Context) {
	apartmentID, ok := h.parsePathID(c, "apartmentId")
	if !ok {
		return
	}

	residents, err := h.service.ListResidents(c.Request.Context(), apartmentID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			// Core returns 404 with an empty JSON array, not an error object.
			c.JSON(http.StatusNotFound, make([]AdminApartmentResident, 0))
			return
		}
		h.writeRuntimeError(c, err)
		return
	}

	c.JSON(http.StatusOK, toAdminApartmentResidents(residents))
}

// GetForEdit handles GET /api/admin/apartment-list/edit-apartment/{id}.
func (h *AdminApartmentHandler) GetForEdit(c *gin.Context) {
	id, ok := h.parsePathID(c, "id")
	if !ok {
		return
	}

	item, err := h.service.GetByID(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			// Core returns 404 with an empty body (ResponseEntity.build()).
			c.Status(http.StatusNotFound)
			return
		}
		h.writeRuntimeError(c, err)
		return
	}

	c.JSON(http.StatusOK, toAdminApartment(*item))
}

// Update handles POST /api/admin/apartment-list/edit-apartment.
//
// The apartment is looked up by apartmentNumber, not id. Only roomNumber,
// floor, area and status are applied; type is never updated (D5).
func (h *AdminApartmentHandler) Update(c *gin.Context) {
	var request AdminApartmentUpdateRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		h.writeRuntimeError(c, err)
		return
	}

	input := domain.UpdateInput{
		ApartmentNumber: request.ApartmentNumber,
		RoomNumber:      request.RoomNumber,
		Floor:           request.Floor,
		Area:            request.Area,
		Status:          request.Status,
	}
	if err := h.service.Update(c.Request.Context(), input); err != nil {
		// ErrNotFound maps to 500 here on purpose: the core dereferences a
		// null entity and returns a runtime error, not 404.
		h.writeRuntimeError(c, err)
		return
	}

	c.String(http.StatusOK, "Apartment updated successfully")
}

// Delete handles DELETE /api/admin/apartment-list/delete/{id}.
//
// Deletion is idempotent: a missing apartment still returns 204, matching the
// core deleteById behavior.
func (h *AdminApartmentHandler) Delete(c *gin.Context) {
	id, ok := h.parsePathID(c, "id")
	if !ok {
		return
	}

	if err := h.service.Delete(c.Request.Context(), id); err != nil && !errors.Is(err, domain.ErrNotFound) {
		h.writeRuntimeError(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

func (h *AdminApartmentHandler) writeRuntimeError(c *gin.Context, err error) {
	h.logger.Error("admin apartment request failed",
		"path", c.FullPath(),
		"error", err,
	)
	// Keep the core text prefix but do not leak SQL/driver details to clients.
	c.String(http.StatusInternalServerError, "Runtime Exception occurred: internal server error")
}

func (h *AdminApartmentHandler) parsePathID(c *gin.Context, parameter string) (int64, bool) {
	raw := c.Param(parameter)
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		// Core type-mismatch errors are reported through GlobalExceptionHandler
		// as 500 plain text, not 400.
		h.logger.Warn("invalid admin apartment id",
			"parameter", parameter,
			"value", raw,
			"error", err,
		)
		c.String(http.StatusInternalServerError, "Runtime Exception occurred: invalid %s %q", parameter, raw)
		return 0, false
	}
	return id, true
}

func toAdminApartment(item domain.Apartment) AdminApartment {
	dto := AdminApartment{
		ID:              item.ID,
		ApartmentNumber: item.ApartmentNumber,
		RoomNumber:      item.RoomNumber,
		BillIDs:         make([]int64, 0),
		ResidentIDs:     make([]int64, 0, len(item.ResidentIDs)),
	}
	dto.ResidentIDs = append(dto.ResidentIDs, item.ResidentIDs...)
	sort.Slice(dto.ResidentIDs, func(i, j int) bool {
		return dto.ResidentIDs[i] < dto.ResidentIDs[j]
	})

	if item.Floor != nil {
		floor := *item.Floor
		dto.Floor = &floor
	}
	if item.Area != nil {
		area := JSONFloat(*item.Area)
		dto.Area = &area
	}
	if item.Status != nil {
		status := *item.Status
		dto.Status = &status
		dto.IsActive = status != "VACANT"
	}
	if item.Type != nil {
		apartmentType := *item.Type
		dto.Type = &apartmentType
	}
	return dto
}

func toAdminApartmentResidents(residents []domain.ResidentView) []AdminApartmentResident {
	items := make([]AdminApartmentResident, 0, len(residents))
	for _, resident := range residents {
		dto := AdminApartmentResident{
			ID:               resident.ID,
			FullName:         resident.FullName,
			Email:            resident.Email,
			Phone:            resident.Phone,
			Age:              resident.Age,
			Gender:           resident.Gender,
			ApartmentNumbers: make([]string, 0, len(resident.ApartmentNumbers)),
			Role:             resident.Role,
			Status:           resident.Status,
		}
		dto.ApartmentNumbers = append(dto.ApartmentNumbers, resident.ApartmentNumbers...)
		items = append(items, dto)
	}
	return items
}
