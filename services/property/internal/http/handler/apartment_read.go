package handler

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	domain "github.com/qtuanph-devops/qlnt-platform/services/property/internal/domain/apartment"
)

// ApartmentHandler serves the public apartment read endpoints and the
// admin-only batch status update.
type ApartmentHandler struct {
	service *domain.Service
	logger  *slog.Logger
}

// NewApartmentHandler creates an apartment HTTP handler.
func NewApartmentHandler(service *domain.Service, logger *slog.Logger) *ApartmentHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &ApartmentHandler{service: service, logger: logger}
}

// List handles GET /api/apartments/list.
func (h *ApartmentHandler) List(c *gin.Context) {
	apartments, err := h.service.List(c.Request.Context())
	if err != nil {
		h.writeRuntimeError(c, err)
		return
	}

	items, ok := toApartmentListItems(apartments)
	if !ok {
		h.writeNullEnumError(c)
		return
	}
	c.JSON(http.StatusOK, items)
}

// Filter handles GET /api/apartments/filter.
func (h *ApartmentHandler) Filter(c *gin.Context) {
	filter := domain.Filter{
		ApartmentNumber: c.Query("apartmentNumber"),
		RoomNumber:      c.Query("roomNumber"),
		Floors:          parseFloors(c.Query("floors")),
		MinArea:         h.parseArea(c.Query("minArea"), "minArea"),
		MaxArea:         h.parseArea(c.Query("maxArea"), "maxArea"),
		Statuses:        parseStatuses(c.Query("status")),
		Types:           parseTypes(c.Query("type")),
		Logic:           parseFilterLogic(c.Query("filterLogic")),
	}

	apartments, err := h.service.Filter(c.Request.Context(), filter)
	if err != nil {
		h.writeRuntimeError(c, err)
		return
	}

	items, ok := toApartmentListItems(apartments)
	if !ok {
		h.writeNullEnumError(c)
		return
	}
	c.JSON(http.StatusOK, items)
}

// Floors handles GET /api/apartments/floors.
func (h *ApartmentHandler) Floors(c *gin.Context) {
	floors, err := h.service.Floors(c.Request.Context())
	if err != nil {
		h.writeRuntimeError(c, err)
		return
	}
	if floors == nil {
		floors = make([]int32, 0)
	}
	c.JSON(http.StatusOK, floors)
}

// BatchUpdateStatus handles POST /api/apartments/batch-update-status.
//
// Error bodies are plain text to match the core handler; do not switch to the
// platform JSON error format here.
func (h *ApartmentHandler) BatchUpdateStatus(c *gin.Context) {
	var request BatchUpdateStatusRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		h.logger.Warn("invalid batch update status body",
			"path", c.FullPath(),
			"error", err,
		)
		c.String(http.StatusBadRequest, "Lỗi khi cập nhật trạng thái: %s", err.Error())
		return
	}

	if len(request.IDs) == 0 {
		c.String(http.StatusBadRequest, "Danh sách ID căn hộ không được trống")
		return
	}
	if request.Status == "" {
		c.String(http.StatusBadRequest, "Trạng thái không được trống")
		return
	}

	updated, err := h.service.BatchUpdateStatus(c.Request.Context(), request.IDs, request.Status)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrEmptyIDs):
			c.String(http.StatusBadRequest, "Danh sách ID căn hộ không được trống")
		case errors.Is(err, domain.ErrEmptyStatus):
			c.String(http.StatusBadRequest, "Trạng thái không được trống")
		case errors.Is(err, domain.ErrInvalidStatus):
			c.String(http.StatusBadRequest, "Trạng thái không hợp lệ")
		default:
			c.String(http.StatusBadRequest, "Lỗi khi cập nhật trạng thái: %s", err.Error())
		}
		return
	}

	c.JSON(http.StatusOK, BatchUpdateStatusResponse{
		Success:      true,
		Message:      fmt.Sprintf("Đã cập nhật trạng thái cho %d căn hộ", updated),
		UpdatedCount: updated,
	})
}

func (h *ApartmentHandler) writeRuntimeError(c *gin.Context, err error) {
	h.logger.Error("apartment request failed",
		"path", c.FullPath(),
		"error", err,
	)
	// Keep the core text prefix but do not leak SQL/driver details to clients.
	c.String(http.StatusInternalServerError, "Runtime Exception occurred: internal server error")
}

func (h *ApartmentHandler) writeNullEnumError(c *gin.Context) {
	h.logger.Error("apartment has a null status or type", "path", c.FullPath())
	c.String(http.StatusInternalServerError, "Runtime Exception occurred: null")
}

func (h *ApartmentHandler) parseArea(raw, parameter string) *float64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		// Core behavior for non-numeric minArea/maxArea is unverified and may
		// be a 500 conversion error. Property ignores the invalid value and
		// logs it, consistent with floors/status/type parsing. Documented
		// deviation.
		h.logger.Warn("ignoring invalid area filter",
			"parameter", parameter,
			"value", raw,
			"error", err,
		)
		return nil
	}
	return &value
}

// splitFilterValues splits a pipe-separated query value. Empty segments are
// dropped before trimming, matching the core's split/parse order.
func splitFilterValues(raw string) []string {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, "|")
	values := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" {
			continue
		}
		values = append(values, part)
	}
	return values
}

func parseFloors(raw string) []int32 {
	floors := make([]int32, 0)
	for _, segment := range splitFilterValues(raw) {
		value, err := strconv.ParseInt(strings.TrimSpace(segment), 10, 32)
		if err != nil {
			continue
		}
		floors = append(floors, int32(value))
	}
	return floors
}

func parseStatuses(raw string) []string {
	statuses := make([]string, 0)
	for _, segment := range splitFilterValues(raw) {
		value := strings.TrimSpace(segment)
		if domain.IsValidStatus(value) {
			statuses = append(statuses, value)
		}
	}
	return statuses
}

func parseTypes(raw string) []string {
	types := make([]string, 0)
	for _, segment := range splitFilterValues(raw) {
		value := strings.TrimSpace(segment)
		if domain.IsValidType(value) {
			types = append(types, value)
		}
	}
	return types
}

func parseFilterLogic(raw string) domain.FilterLogic {
	if strings.EqualFold(raw, string(domain.FilterLogicOr)) {
		return domain.FilterLogicOr
	}
	return domain.FilterLogicAnd
}
