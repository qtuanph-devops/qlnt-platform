package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"

	domain "github.com/qtuanph-devops/qlnt-platform/services/billing/internal/domain"
	"github.com/qtuanph-devops/qlnt-platform/services/billing/internal/http/middleware"
	"github.com/qtuanph-devops/qlnt-platform/services/billing/internal/platform"
)

// BatchBillHandler serves admin batch creation and status updates.
type BatchBillHandler struct {
	service *domain.Service
	logger  *slog.Logger
}

// NewBatchBillHandler creates a batch bill handler.
func NewBatchBillHandler(service *domain.Service, logger *slog.Logger) *BatchBillHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &BatchBillHandler{service: service, logger: logger}
}

// BatchBillRequest is the POST /api/bills/batch body.
type BatchBillRequest struct {
	BillType   string                 `json:"billType"`
	DueDate    *string                `json:"dueDate"`
	Apartments []BatchBillItemRequest `json:"apartments"`
}

// BatchBillItemRequest is one apartment in a batch request.
type BatchBillItemRequest struct {
	ApartmentID  *int64           `json:"apartmentId"`
	MeterReading *decimal.Decimal `json:"meterReading"`
}

// BatchStatusRequest is the POST /api/bills/batch-update-status body.
type BatchStatusRequest struct {
	IDs    []int64 `json:"ids"`
	Status string  `json:"status"`
}

// Create handles POST /api/bills/batch.
func (h *BatchBillHandler) Create(c *gin.Context) {
	var request BatchBillRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		writeBatchServiceError(c, h.logger, &domain.ValidationError{Field: "body", Message: "must be valid JSON"})
		return
	}
	input, err := request.toInput()
	if err != nil {
		writeBatchServiceError(c, h.logger, err)
		return
	}
	bills, err := h.service.CreateBatch(c.Request.Context(), input)
	if err != nil {
		writeBatchServiceError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"created": toBillFullResponses(bills)})
}

// UpdateStatus handles POST /api/bills/batch-update-status.
func (h *BatchBillHandler) UpdateStatus(c *gin.Context) {
	var request BatchStatusRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		writeBatchServiceError(c, h.logger, &domain.ValidationError{Field: "body", Message: "must be valid JSON"})
		return
	}
	updated, err := h.service.UpdateStatuses(c.Request.Context(), domain.BatchStatusUpdateInput{
		IDs:         request.IDs,
		Status:      domain.BillStatus(request.Status),
		ConfirmedBy: c.GetString(middleware.ContextKeySubject),
	})
	if err != nil {
		writeBatchServiceError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"updated": updated})
}

func (r BatchBillRequest) toInput() (domain.BatchBillInput, error) {
	dueDate, err := requiredDate("dueDate", r.DueDate)
	if err != nil {
		return domain.BatchBillInput{}, err
	}
	items := make([]domain.BatchBillItem, 0, len(r.Apartments))
	for index, item := range r.Apartments {
		if item.ApartmentID == nil {
			return domain.BatchBillInput{}, &domain.ValidationError{
				Field:   fmt.Sprintf("apartments[%d].apartmentId", index),
				Message: "must not be null",
			}
		}
		items = append(items, domain.BatchBillItem{
			ApartmentID:  *item.ApartmentID,
			MeterReading: item.MeterReading,
		})
	}
	return domain.BatchBillInput{
		BillType:   domain.BillType(r.BillType),
		DueDate:    dueDate,
		Apartments: items,
	}, nil
}

// UtilityBillHandler serves the admin utility-bill form and generation API.
type UtilityBillHandler struct {
	service *domain.Service
	logger  *slog.Logger
}

// NewUtilityBillHandler creates a utility bill handler.
func NewUtilityBillHandler(service *domain.Service, logger *slog.Logger) *UtilityBillHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &UtilityBillHandler{service: service, logger: logger}
}

// UtilityApartmentResponse is one apartment row of the utility form.
type UtilityApartmentResponse struct {
	ID              int64        `json:"id"`
	ApartmentNumber string       `json:"apartmentNumber"`
	Floor           *int32       `json:"floor"`
	Area            *jsonDecimal `json:"area"`
	Status          *string      `json:"status"`
	Type            *string      `json:"type"`
}

// UtilityOverviewResponse is the GET /api/utility-bills body.
type UtilityOverviewResponse struct {
	Apartments           []UtilityApartmentResponse `json:"apartments"`
	WaterFeePerM3        int64                      `json:"waterFeePerM3"`
	ElectricityFeePerKWh int64                      `json:"electricityFeePerKWh"`
	DefaultDueDate       string                     `json:"defaultDueDate"`
}

// UtilityReadings accepts numbers or numeric strings and silently drops empty
// strings, because the admin form clears a reading by sending "".
type UtilityReadings map[string]decimal.Decimal

// UnmarshalJSON implements json.Unmarshaler.
func (r *UtilityReadings) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	readings := make(UtilityReadings, len(raw))
	for key, value := range raw {
		text := strings.TrimSpace(string(value))
		if text == "" || text == "null" || text == `""` {
			continue
		}
		text = strings.Trim(text, `"`)
		parsed, err := decimal.NewFromString(text)
		if err != nil {
			return fmt.Errorf("reading %q: %w", key, err)
		}
		readings[key] = parsed
	}
	*r = readings
	return nil
}

// UtilityGenerateRequest is the POST /api/utility-bills/generate body.
type UtilityGenerateRequest struct {
	FormData UtilityReadings `json:"formData"`
	DueDate  *string         `json:"dueDate"`
}

// Overview handles GET /api/utility-bills.
func (h *UtilityBillHandler) Overview(c *gin.Context) {
	overview, err := h.service.UtilityOverview(c.Request.Context())
	if err != nil {
		writeServiceError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, UtilityOverviewResponse{
		Apartments:           toUtilityApartmentResponses(overview.Apartments),
		WaterFeePerM3:        overview.FeeUnit.WaterFeePerM3,
		ElectricityFeePerKWh: overview.FeeUnit.ElectricityFeePerKWh,
		DefaultDueDate:       platform.FormatDate(overview.DefaultDueDate),
	})
}

// Generate handles POST /api/utility-bills/generate.
func (h *UtilityBillHandler) Generate(c *gin.Context) {
	var request UtilityGenerateRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		writeBatchServiceError(c, h.logger, &domain.ValidationError{Field: "body", Message: "must be valid JSON"})
		return
	}
	dueDate, err := requiredDate("dueDate", request.DueDate)
	if err != nil {
		writeBatchServiceError(c, h.logger, err)
		return
	}
	result, err := h.service.GenerateUtilityBills(c.Request.Context(), domain.UtilityGenerationInput{
		Readings: request.FormData,
		DueDate:  dueDate,
	})
	if err != nil {
		writeBatchServiceError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"created": len(result.Bills),
		"bills":   toBillFullResponses(result.Bills),
	})
}

func toUtilityApartmentResponses(apartments []domain.ApartmentSnapshot) []UtilityApartmentResponse {
	items := make([]UtilityApartmentResponse, 0, len(apartments))
	for _, apartment := range apartments {
		var area *jsonDecimal
		if apartment.Area != nil {
			value := jsonDecimal(*apartment.Area)
			area = &value
		}
		items = append(items, UtilityApartmentResponse{
			ID:              apartment.ID,
			ApartmentNumber: apartment.ApartmentNumber,
			Floor:           apartment.Floor,
			Area:            area,
			Status:          apartment.Status,
			Type:            apartment.Type,
		})
	}
	return items
}

// writeBatchServiceError renders batch validation failures with a readable
// message so a wrong billType tells the admin which values are accepted.
func writeBatchServiceError(c *gin.Context, logger *slog.Logger, err error) {
	var validation *domain.ValidationError
	if errors.As(err, &validation) {
		platform.AbortWithError(c, http.StatusBadRequest, validation.Error())
		return
	}
	writeServiceError(c, logger, err)
}

func requiredDate(field string, raw *string) (*time.Time, error) {
	if raw == nil {
		return nil, &domain.ValidationError{Field: field, Message: "must not be null"}
	}
	parsed, err := platform.ParseDate(strings.TrimSpace(*raw))
	if err != nil {
		return nil, &domain.ValidationError{Field: field, Message: "must be an ISO date"}
	}
	return &parsed, nil
}
