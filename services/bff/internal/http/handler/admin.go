package handler

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/http/middleware"
	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/httpx"
	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/service"
)

// UserHandler serves authenticated user-facing aggregation endpoints.
type UserHandler struct {
	service Service
	logger  *slog.Logger
}

// NewUserHandler creates the user handler.
func NewUserHandler(service Service, logger *slog.Logger) *UserHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &UserHandler{service: service, logger: logger}
}

// ApartmentDetail handles GET /api/user/apartment-detail. The JWT subject is
// used by the service to enforce apartment ownership.
func (h *UserHandler) ApartmentDetail(c *gin.Context) {
	subject := c.GetString(middleware.ContextKeySubject)
	if subject == "" {
		httpx.AbortWithError(c, http.StatusUnauthorized, "unauthorized")
		return
	}
	detail, err := h.service.ApartmentDetail(c.Request.Context(), subject, c.Query("apartmentNumber"))
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, detail)
}

// FilterResidents handles GET /api/residents/filter.
func (h *UserHandler) FilterResidents(c *gin.Context) {
	filter, err := parseResidentFilter(c)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	residents, err := h.service.FilterResidents(c.Request.Context(), filter)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, residents)
}

// AdminHandler serves the admin filters, cross-domain user commands and the
// XLSX export.
type AdminHandler struct {
	service Service
	logger  *slog.Logger
}

// NewAdminHandler creates the admin handler.
func NewAdminHandler(service Service, logger *slog.Logger) *AdminHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &AdminHandler{service: service, logger: logger}
}

// FilterResidents handles GET /api/residents/admin/filter.
func (h *AdminHandler) FilterResidents(c *gin.Context) {
	filter, err := parseResidentFilter(c)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	residents, err := h.service.AdminFilterResidents(c.Request.Context(), filter)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, residents)
}

// requireActor returns the authenticated JWT subject used for Identity
// hierarchy checks. A valid token must always carry it.
func requireActor(c *gin.Context) (string, bool) {
	actor := strings.TrimSpace(c.GetString(middleware.ContextKeySubject))
	if actor == "" {
		httpx.AbortWithError(c, http.StatusUnauthorized, "unauthorized")
		return "", false
	}
	return actor, true
}

type manualUserRequest struct {
	Name             string         `json:"name"`
	Password         string         `json:"password"`
	Role             string         `json:"role"`
	FullName         string         `json:"fullName"`
	Age              *flexibleInt64 `json:"age"`
	Phone            *string        `json:"phone"`
	Email            string         `json:"email"`
	ApartmentNumbers []string       `json:"apartmentNumbers"`
	Status           *string        `json:"status"`
}

// AddUser handles POST /api/admin/users/add.
func (h *AdminHandler) AddUser(c *gin.Context) {
	actor, ok := requireActor(c)
	if !ok {
		return
	}
	var request manualUserRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		invalidRequest(c)
		return
	}
	if err := h.service.AddUser(c.Request.Context(), actor, service.ManualUserInput{
		Name:             request.Name,
		Password:         request.Password,
		Role:             request.Role,
		FullName:         request.FullName,
		Age:              request.Age.Int64(),
		Phone:            request.Phone,
		Email:            request.Email,
		ApartmentNumbers: request.ApartmentNumbers,
		Status:           request.Status,
	}); err != nil {
		writeError(c, h.logger, err)
		return
	}
	writeText(c, "User added successfully")
}

type residentUpdateRequest struct {
	FullName         string         `json:"fullName"`
	Age              *flexibleInt64 `json:"age"`
	Phone            *string        `json:"phone"`
	Role             string         `json:"role"`
	ApartmentNumbers []string       `json:"apartmentNumbers"`
	Status           *string        `json:"status"`
}

// EditUser handles POST /api/admin/users/edit/{id}.
func (h *AdminHandler) EditUser(c *gin.Context) {
	actor, ok := requireActor(c)
	if !ok {
		return
	}
	userID, err := parsePathID(c)
	if err != nil {
		invalidRequest(c)
		return
	}
	var request residentUpdateRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		invalidRequest(c)
		return
	}
	if err := h.service.EditUser(c.Request.Context(), actor, userID, service.ResidentUpdateInput{
		FullName:         request.FullName,
		Age:              request.Age.Int64(),
		Phone:            request.Phone,
		Role:             request.Role,
		ApartmentNumbers: request.ApartmentNumbers,
		Status:           request.Status,
	}); err != nil {
		writeError(c, h.logger, err)
		return
	}
	writeText(c, "updated")
}

// ActivateUser handles POST /api/admin/users/activate/{id}.
func (h *AdminHandler) ActivateUser(c *gin.Context) {
	actor, ok := requireActor(c)
	if !ok {
		return
	}
	userID, err := parsePathID(c)
	if err != nil {
		invalidRequest(c)
		return
	}
	if err := h.service.ActivateUser(c.Request.Context(), actor, userID); err != nil {
		writeError(c, h.logger, err)
		return
	}
	writeText(c, "success")
}

// DeactivateUser handles POST /api/admin/users/deactivate/{id}.
func (h *AdminHandler) DeactivateUser(c *gin.Context) {
	actor, ok := requireActor(c)
	if !ok {
		return
	}
	userID, err := parsePathID(c)
	if err != nil {
		invalidRequest(c)
		return
	}
	if err := h.service.DeactivateUser(c.Request.Context(), actor, userID); err != nil {
		writeError(c, h.logger, err)
		return
	}
	writeText(c, "success")
}

// DeleteUser handles POST /api/admin/users/delete/{id}.
func (h *AdminHandler) DeleteUser(c *gin.Context) {
	actor, ok := requireActor(c)
	if !ok {
		return
	}
	userID, err := parsePathID(c)
	if err != nil {
		invalidRequest(c)
		return
	}
	if err := h.service.DeleteUser(c.Request.Context(), actor, userID); err != nil {
		writeError(c, h.logger, err)
		return
	}
	writeText(c, "success")
}

type batchRequest struct {
	IDs []int64 `json:"ids"`
}

// BatchActivate handles POST /api/admin/users/batch/activate.
func (h *AdminHandler) BatchActivate(c *gin.Context) {
	actor, ok := requireActor(c)
	if !ok {
		return
	}
	var request batchRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		invalidRequest(c)
		return
	}
	if len(request.IDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "No users selected"})
		return
	}
	result, err := h.service.BatchActivate(c.Request.Context(), actor, request.IDs)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	if len(result.FailedIDs) > 0 {
		for _, id := range result.FailedIDs {
			h.logger.Warn("batch activate item failed",
				"request_id", c.GetString(middleware.ContextKeyRequestID),
				"actor", actor,
				"target", id,
				"reason", result.FailedReasons[id],
			)
		}
	}
	c.JSON(http.StatusOK, result)
}

// BatchDelete handles POST /api/admin/users/batch/delete.
func (h *AdminHandler) BatchDelete(c *gin.Context) {
	actor, ok := requireActor(c)
	if !ok {
		return
	}
	var request batchRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		invalidRequest(c)
		return
	}
	if len(request.IDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "No users selected"})
		return
	}
	result, err := h.service.BatchDelete(c.Request.Context(), actor, request.IDs)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	if len(result.FailedIDs) > 0 {
		for _, id := range result.FailedIDs {
			h.logger.Warn("batch delete item failed",
				"request_id", c.GetString(middleware.ContextKeyRequestID),
				"actor", actor,
				"target", id,
				"reason", result.FailedReasons[id],
			)
		}
	}
	c.JSON(http.StatusOK, result)
}
