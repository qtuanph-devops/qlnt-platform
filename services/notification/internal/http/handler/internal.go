package handler

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	domain "github.com/qtuanph-devops/qlnt-platform/services/notification/internal/domain"
	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/httpx"
)

// InternalService is the internal create use case port.
type InternalService interface {
	CreateInternal(ctx context.Context, input domain.CreateNotificationInput) (domain.Notification, bool, error)
}

// InternalHandler serves /internal/v1 notifications.
type InternalHandler struct {
	service InternalService
	logger  *slog.Logger
}

// NewInternalHandler creates an internal notification handler.
func NewInternalHandler(service InternalService, logger *slog.Logger) *InternalHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &InternalHandler{service: service, logger: logger}
}

type internalCreateRequest struct {
	ResidentID    int64   `json:"residentId"`
	Message       string  `json:"message"`
	LinkHeader    *string `json:"linkHeader"`
	LinkAPI       *string `json:"linkAPI"`
	SourceEventID string  `json:"sourceEventId"`
}

// Create handles POST /internal/v1/notifications. It returns 201 for a new
// row and 200 for an idempotent replay.
func (h *InternalHandler) Create(c *gin.Context) {
	var request internalCreateRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		httpx.AbortWithError(c, http.StatusBadRequest, "invalid request")
		return
	}

	input := domain.CreateNotificationInput{
		ResidentID:    request.ResidentID,
		Message:       request.Message,
		LinkHeader:    request.LinkHeader,
		LinkAPI:       request.LinkAPI,
		SourceEventID: &request.SourceEventID,
	}
	item, created, err := h.service.CreateInternal(c.Request.Context(), input)
	if err != nil {
		writeServiceError(c, h.logger, err)
		return
	}

	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	c.JSON(status, toNotificationResponse(item))
}
