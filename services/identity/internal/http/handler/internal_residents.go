package handler

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	identity "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/domain"
	"github.com/qtuanph-devops/qlnt-platform/services/identity/internal/httpx"
)

// InternalResidentHandler serves /internal/v1/residents/**.
type InternalResidentHandler struct {
	service InternalService
	logger  *slog.Logger
}

// NewInternalResidentHandler creates the internal resident handler.
func NewInternalResidentHandler(service InternalService, logger *slog.Logger) *InternalResidentHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &InternalResidentHandler{service: service, logger: logger}
}

// GetByID handles GET /internal/v1/residents/{id}.
func (h *InternalResidentHandler) GetByID(c *gin.Context) {
	id, ok := parseInternalID(c, "id")
	if !ok {
		httpx.AbortWithError(c, http.StatusNotFound, "not found")
		return
	}
	resident, err := h.service.ResidentByID(c.Request.Context(), id)
	if err != nil {
		writeInternalError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, toResidentResponse(resident))
}

// GetByUser handles GET /internal/v1/residents/by-user/{userId}.
func (h *InternalResidentHandler) GetByUser(c *gin.Context) {
	userID, ok := parseInternalID(c, "userId")
	if !ok {
		httpx.AbortWithError(c, http.StatusNotFound, "not found")
		return
	}
	resident, err := h.service.ResidentForUser(c.Request.Context(), userID)
	if err != nil {
		writeInternalError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, toResidentResponse(resident))
}

// List handles GET /internal/v1/residents with the contract filters.
func (h *InternalResidentHandler) List(c *gin.Context) {
	filter := identity.ResidentFilter{
		FullName: c.Query("fullName"),
		Username: c.Query("username"),
		Role:     c.Query("role"),
		Status:   c.Query("status"),
		Logic:    strings.ToUpper(strings.TrimSpace(c.DefaultQuery("filterLogic", "AND"))),
	}
	if filter.Logic != "AND" && filter.Logic != "OR" {
		httpx.AbortWithError(c, http.StatusBadRequest, "invalid filterLogic")
		return
	}
	if raw := strings.TrimSpace(c.Query("activation")); raw != "" {
		value, err := strconv.ParseBool(raw)
		if err != nil {
			httpx.AbortWithError(c, http.StatusBadRequest, "invalid activation")
			return
		}
		filter.Activation = &value
	}

	items, err := h.service.ListResidents(c.Request.Context(), filter)
	if err != nil {
		writeInternalError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, toInternalResidentResponses(items))
}

// BatchGet handles POST /internal/v1/residents/batch-get.
func (h *InternalResidentHandler) BatchGet(c *gin.Context) {
	var request batchRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		httpx.AbortWithError(c, http.StatusBadRequest, "invalid request")
		return
	}
	residents, err := h.service.ResidentsByIDs(c.Request.Context(), request.IDs)
	if err != nil {
		writeInternalError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, toResidentResponses(residents))
}
