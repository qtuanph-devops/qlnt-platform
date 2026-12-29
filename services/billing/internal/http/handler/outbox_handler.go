package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	domain "github.com/qtuanph-devops/qlnt-platform/services/billing/internal/domain"
	"github.com/qtuanph-devops/qlnt-platform/services/billing/internal/platform"
)

const (
	defaultOutboxLimit = 50
	maxOutboxLimit     = 500
)

// OutboxHandler serves the internal outbox polling API.
type OutboxHandler struct {
	service *domain.Service
	logger  *slog.Logger
}

// NewOutboxHandler creates an outbox handler.
func NewOutboxHandler(service *domain.Service, logger *slog.Logger) *OutboxHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &OutboxHandler{service: service, logger: logger}
}

// OutboxEventResponse is one event returned by GET /internal/v1/outbox.
type OutboxEventResponse struct {
	ID            int64           `json:"id"`
	AggregateType string          `json:"aggregateType"`
	AggregateID   int64           `json:"aggregateId"`
	Type          string          `json:"type"`
	Payload       json.RawMessage `json:"payload"`
	CreatedAt     string          `json:"createdAt"`
}

// List handles GET /internal/v1/outbox?limit=50.
func (h *OutboxHandler) List(c *gin.Context) {
	limit, err := parseOutboxLimit(c.Query("limit"))
	if err != nil {
		writeInternalError(c, h.logger, err)
		return
	}
	events, err := h.service.PendingOutbox(c.Request.Context(), limit)
	if err != nil {
		writeInternalError(c, h.logger, err)
		return
	}
	items := make([]OutboxEventResponse, 0, len(events))
	for _, event := range events {
		items = append(items, OutboxEventResponse{
			ID:            event.ID,
			AggregateType: event.AggregateType,
			AggregateID:   event.AggregateID,
			Type:          event.Type,
			Payload:       json.RawMessage(event.Payload),
			CreatedAt:     platform.FormatDateTime(event.CreatedAt),
		})
	}
	c.JSON(http.StatusOK, items)
}

// Ack handles POST /internal/v1/outbox/{id}/ack.
func (h *OutboxHandler) Ack(c *gin.Context) {
	id, ok := parsePathID(c)
	if !ok {
		platform.AbortWithError(c, http.StatusNotFound, "not found")
		return
	}
	if err := h.service.AckOutbox(c.Request.Context(), id); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			platform.AbortWithError(c, http.StatusNotFound, "not found")
			return
		}
		writeInternalError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"acknowledged": true})
}

func parseOutboxLimit(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return defaultOutboxLimit, nil
	}
	limit, err := strconv.Atoi(raw)
	if err != nil || limit <= 0 {
		return 0, &domain.ValidationError{Field: "limit", Message: "must be a positive integer"}
	}
	if limit > maxOutboxLimit {
		limit = maxOutboxLimit
	}
	return limit, nil
}
