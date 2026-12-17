package handler

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	identity "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/domain"
	"github.com/qtuanph-devops/qlnt-platform/services/identity/internal/httpx"
)

// HeaderActorSubject names the authenticated admin that authorizes an
// internal mutation. Internal reads do not require it.
const HeaderActorSubject = "X-Actor-Subject"

// InternalUserHandler serves /internal/v1/users/**.
type InternalUserHandler struct {
	service InternalService
	logger  *slog.Logger
}

// NewInternalUserHandler creates the internal user handler.
func NewInternalUserHandler(service InternalService, logger *slog.Logger) *InternalUserHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &InternalUserHandler{service: service, logger: logger}
}

// GetByID handles GET /internal/v1/users/{id}.
func (h *InternalUserHandler) GetByID(c *gin.Context) {
	id, ok := parseInternalID(c, "id")
	if !ok {
		httpx.AbortWithError(c, http.StatusNotFound, "not found")
		return
	}
	account, err := h.service.GetAccountByID(c.Request.Context(), id)
	if err != nil {
		writeInternalError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, toInternalAccountResponse(account))
}

// GetByUsername handles GET /internal/v1/users/by-username/{name}.
func (h *InternalUserHandler) GetByUsername(c *gin.Context) {
	account, err := h.service.GetAccountByUsername(c.Request.Context(), c.Param("name"))
	if err != nil {
		writeInternalError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, toInternalAccountResponse(account))
}

// List handles GET /internal/v1/users.
func (h *InternalUserHandler) List(c *gin.Context) {
	accounts, err := h.service.ListAccounts(c.Request.Context())
	if err != nil {
		writeInternalError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, toInternalAccountResponses(accounts))
}

// Create handles POST /internal/v1/users.
func (h *InternalUserHandler) Create(c *gin.Context) {
	actor, ok := requireInternalActor(c)
	if !ok {
		return
	}
	var request internalUserRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		httpx.AbortWithError(c, http.StatusBadRequest, "invalid request")
		return
	}
	account, err := h.service.CreateUserAs(c.Request.Context(), actor, request.createInput())
	if err != nil {
		writeInternalError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusCreated, toInternalAccountResponse(account))
}

// Update handles PUT /internal/v1/users/{id}.
func (h *InternalUserHandler) Update(c *gin.Context) {
	actor, ok := requireInternalActor(c)
	if !ok {
		return
	}
	id, ok := parseInternalID(c, "id")
	if !ok {
		httpx.AbortWithError(c, http.StatusBadRequest, "invalid user id")
		return
	}
	var request internalUserRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		httpx.AbortWithError(c, http.StatusBadRequest, "invalid request")
		return
	}
	account, err := h.service.UpdateUserAs(c.Request.Context(), actor, id, request.updateInput())
	if err != nil {
		writeInternalError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, toInternalAccountResponse(account))
}

// Delete handles DELETE /internal/v1/users/{id}.
func (h *InternalUserHandler) Delete(c *gin.Context) {
	actor, ok := requireInternalActor(c)
	if !ok {
		return
	}
	id, ok := parseInternalID(c, "id")
	if !ok {
		httpx.AbortWithError(c, http.StatusNotFound, "not found")
		return
	}
	if err := h.service.DeleteOwnedUserAs(c.Request.Context(), actor, id); err != nil {
		writeInternalError(c, h.logger, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// Activate handles POST /internal/v1/users/{id}/activate.
func (h *InternalUserHandler) Activate(c *gin.Context) {
	h.setActivation(c, true)
}

// Deactivate handles POST /internal/v1/users/{id}/deactivate.
func (h *InternalUserHandler) Deactivate(c *gin.Context) {
	h.setActivation(c, false)
}

func (h *InternalUserHandler) setActivation(c *gin.Context, active bool) {
	actor, ok := requireInternalActor(c)
	if !ok {
		return
	}
	id, ok := parseInternalID(c, "id")
	if !ok {
		httpx.AbortWithError(c, http.StatusBadRequest, "invalid user id")
		return
	}
	if err := h.service.SetActivationAs(c.Request.Context(), actor, id, active); err != nil {
		writeInternalError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": id, "activation": active})
}

// requireInternalActor rejects an internal mutation without an explicit actor.
// There is deliberately no fallback to an unauthenticated mutation.
func requireInternalActor(c *gin.Context) (string, bool) {
	actor := strings.TrimSpace(c.GetHeader(HeaderActorSubject))
	if actor == "" {
		httpx.AbortWithError(c, http.StatusForbidden, "forbidden")
		return "", false
	}
	return actor, true
}

func parseInternalID(c *gin.Context, name string) (int64, bool) {
	value, err := strconv.ParseInt(c.Param(name), 10, 64)
	if err != nil || value <= 0 {
		return 0, false
	}
	return value, true
}

func writeInternalError(c *gin.Context, logger *slog.Logger, err error) {
	if errs, ok := validationErrors(err); ok {
		httpx.AbortWithError(c, http.StatusBadRequest, errs.Error())
		return
	}
	switch {
	case errors.Is(err, identity.ErrNotFound):
		httpx.AbortWithError(c, http.StatusNotFound, "not found")
	case errors.Is(err, identity.ErrUsernameTaken):
		httpx.AbortWithError(c, http.StatusConflict, "username already exists")
	case errors.Is(err, identity.ErrEmailTaken):
		httpx.AbortWithError(c, http.StatusConflict, "email already exists")
	case errors.Is(err, identity.ErrForbidden):
		httpx.AbortWithError(c, http.StatusForbidden, "forbidden")
	default:
		logger.Error("internal identity request failed",
			"path", c.FullPath(),
			"error", err,
		)
		httpx.InternalError(c)
	}
}
