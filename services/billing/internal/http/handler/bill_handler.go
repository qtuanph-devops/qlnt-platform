package handler

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	domain "github.com/qtuanph-devops/qlnt-platform/services/billing/internal/domain"
	"github.com/qtuanph-devops/qlnt-platform/services/billing/internal/http/middleware"
	"github.com/qtuanph-devops/qlnt-platform/services/billing/internal/platform"
)

// BillHandler serves the authenticated public bill API.
type BillHandler struct {
	service *domain.Service
	logger  *slog.Logger
}

// NewBillHandler creates a public bill handler.
func NewBillHandler(service *domain.Service, logger *slog.Logger) *BillHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &BillHandler{service: service, logger: logger}
}

// List handles GET /api/bills/list.
func (h *BillHandler) List(c *gin.Context) {
	bills, err := h.service.List(c.Request.Context())
	if err != nil {
		writeServiceError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, toBillListResponses(bills))
}

// Filter handles GET /api/bills/filter.
func (h *BillHandler) Filter(c *gin.Context) {
	filter, err := parseFilter(c)
	if err != nil {
		writeFilterError(c, err)
		return
	}
	bills, err := h.service.Filter(c.Request.Context(), filter)
	if err != nil {
		writeServiceError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, toBillListResponses(bills))
}

// Get handles GET /api/bills/{id}.
func (h *BillHandler) Get(c *gin.Context) {
	id, ok := parsePathID(c)
	if !ok {
		platform.AbortWithSpringError(c, http.StatusBadRequest, "Bad Request")
		return
	}
	bill, err := h.service.Get(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			c.Status(http.StatusNotFound)
			return
		}
		writeServiceError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, toBillFullResponse(*bill))
}

// MarkPaid handles POST /api/bills/{id}/mark-paid.
func (h *BillHandler) MarkPaid(c *gin.Context) {
	id, ok := parsePathID(c)
	if !ok {
		platform.AbortWithSpringError(c, http.StatusBadRequest, "Bad Request")
		return
	}
	if _, err := h.service.MarkPaid(c.Request.Context(), id); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			platform.AbortWithError(c, http.StatusNotFound, "not found")
			return
		}
		writeServiceError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Bill marked as paid successfully",
	})
}

// Delete handles DELETE /api/bills/{id}.
func (h *BillHandler) Delete(c *gin.Context) {
	id, ok := parsePathID(c)
	if !ok {
		platform.AbortWithSpringError(c, http.StatusBadRequest, "Bad Request")
		return
	}
	if err := h.service.Delete(c.Request.Context(), id); err != nil {
		writeServiceError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Bill deleted successfully",
	})
}

// ProcessPayment handles POST /api/payments/process.
func (h *BillHandler) ProcessPayment(c *gin.Context) {
	var request ProcessPaymentRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Invalid payment request"})
		return
	}

	var billID int64
	switch {
	case request.BillID != nil:
		billID = *request.BillID
	case request.ID != nil:
		billID = *request.ID
	}
	if billID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Invalid billId"})
		return
	}

	var (
		bill *domain.Bill
		err  error
	)
	if c.GetString(middleware.ContextKeyRole) == "ROLE_ADMIN" {
		confirmedBy := c.GetString(middleware.ContextKeySubject)
		idempotencyKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
		if idempotencyKey == "" {
			idempotencyKey = strings.TrimSpace(request.Reference)
		}
		bill, err = h.service.ConfirmPayment(c.Request.Context(), billID, confirmedBy, idempotencyKey)
	} else {
		bill, err = h.service.MarkPaid(c.Request.Context(), billID)
	}
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrNotFound):
			c.JSON(http.StatusNotFound, gin.H{"message": "Bill not found"})
		case errors.Is(err, domain.ErrAlreadyPaid):
			c.JSON(http.StatusConflict, gin.H{"message": "Bill is already paid"})
		default:
			writeServiceError(c, h.logger, err)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Payment submitted successfully",
		"bill":    toBillFullResponse(*bill),
	})
}

// AdminBillHandler serves /api/admin/bills.
type AdminBillHandler struct {
	service *domain.Service
	logger  *slog.Logger
}

// NewAdminBillHandler creates an admin bill handler.
func NewAdminBillHandler(service *domain.Service, logger *slog.Logger) *AdminBillHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &AdminBillHandler{service: service, logger: logger}
}

// List handles GET /api/admin/bills.
func (h *AdminBillHandler) List(c *gin.Context) {
	bills, err := h.service.List(c.Request.Context())
	if err != nil {
		writeServiceError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, toBillFullResponses(bills))
}

// Get handles GET /api/admin/bills/{id}.
func (h *AdminBillHandler) Get(c *gin.Context) {
	id, ok := parsePathID(c)
	if !ok {
		platform.AbortWithSpringError(c, http.StatusBadRequest, "Bad Request")
		return
	}
	bill, err := h.service.Get(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			c.Status(http.StatusNotFound)
			return
		}
		writeServiceError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, toBillFullResponse(*bill))
}

// Create handles POST /api/admin/bills.
func (h *AdminBillHandler) Create(c *gin.Context) {
	var dto BillDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		platform.AbortWithSpringError(c, http.StatusBadRequest, "Bad Request")
		return
	}
	billType, amount, dueDate, description, apartmentNumber, err := parseBillDTO(dto)
	if err != nil {
		writeServiceError(c, h.logger, err)
		return
	}
	if _, err := h.service.Create(c.Request.Context(), domain.CreateBillInput{
		ApartmentNumber: apartmentNumber,
		BillType:        billType,
		Amount:          amount,
		DueDate:         dueDate,
		Description:     description,
	}); err != nil {
		writeServiceError(c, h.logger, err)
		return
	}
	platform.Text(c, http.StatusOK, "Bill added successfully")
}

// Edit handles PUT /api/admin/bills/edit/{id}.
func (h *AdminBillHandler) Edit(c *gin.Context) {
	id, ok := parsePathID(c)
	if !ok {
		platform.AbortWithSpringError(c, http.StatusBadRequest, "Bad Request")
		return
	}
	var dto BillDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		platform.AbortWithSpringError(c, http.StatusBadRequest, "Bad Request")
		return
	}
	billType, amount, dueDate, description, apartmentNumber, err := parseBillDTO(dto)
	if err != nil {
		writeServiceError(c, h.logger, err)
		return
	}
	if _, err := h.service.Update(c.Request.Context(), id, domain.UpdateBillInput{
		ApartmentNumber: apartmentNumber,
		BillType:        billType,
		Amount:          amount,
		DueDate:         dueDate,
		Description:     description,
	}); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			c.Status(http.StatusNotFound)
			return
		}
		writeServiceError(c, h.logger, err)
		return
	}
	platform.Text(c, http.StatusOK, "Bill updated successfully")
}

// Delete handles DELETE /api/admin/bills/{id}.
func (h *AdminBillHandler) Delete(c *gin.Context) {
	id, ok := parsePathID(c)
	if !ok {
		platform.AbortWithSpringError(c, http.StatusBadRequest, "Bad Request")
		return
	}
	if err := h.service.Delete(c.Request.Context(), id); err != nil {
		writeServiceError(c, h.logger, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ConfirmPayment handles POST /api/admin/bills/{id}/confirm-payment.
func (h *AdminBillHandler) ConfirmPayment(c *gin.Context) {
	id, ok := parsePathID(c)
	if !ok {
		platform.AbortWithSpringError(c, http.StatusBadRequest, "Bad Request")
		return
	}
	confirmedBy := c.GetString(middleware.ContextKeySubject)
	requestID := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	bill, err := h.service.ConfirmPayment(c.Request.Context(), id, confirmedBy, requestID)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrNotFound):
			platform.Text(c, http.StatusBadRequest, "Không tìm thấy hóa đơn")
		case errors.Is(err, domain.ErrAlreadyPaid):
			platform.Text(c, http.StatusBadRequest, "Hóa đơn đã được thanh toán")
		default:
			writeServiceError(c, h.logger, err)
		}
		return
	}
	c.JSON(http.StatusOK, toBillFullResponse(*bill))
}

// InternalBillHandler serves /internal/v1 bills.
type InternalBillHandler struct {
	service *domain.Service
	logger  *slog.Logger
}

// NewInternalBillHandler creates an internal bill handler.
func NewInternalBillHandler(service *domain.Service, logger *slog.Logger) *InternalBillHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &InternalBillHandler{service: service, logger: logger}
}

// FirstOccupancy handles POST /internal/v1/bills/first-occupancy.
func (h *InternalBillHandler) FirstOccupancy(c *gin.Context) {
	var request FirstOccupancyRequest
	if err := c.ShouldBindJSON(&request); err != nil || strings.TrimSpace(request.ApartmentNumber) == "" || strings.TrimSpace(request.RequestID) == "" {
		platform.AbortWithError(c, http.StatusBadRequest, "invalid request")
		return
	}
	result, err := h.service.FirstOccupancy(c.Request.Context(), request.ApartmentNumber, request.RequestID)
	if err != nil {
		writeInternalError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"requestId": result.RequestID,
		"created":   result.Created,
		"bills":     toBillFullResponses(result.Bills),
	})
}

// ListAll handles GET /internal/v1/bills/all.
func (h *InternalBillHandler) ListAll(c *gin.Context) {
	bills, err := h.service.List(c.Request.Context())
	if err != nil {
		writeInternalError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, toBillFullResponses(bills))
}

// ListByApartment handles GET /internal/v1/bills?apartmentNumber=&status=.
func (h *InternalBillHandler) ListByApartment(c *gin.Context) {
	apartmentNumber := strings.TrimSpace(c.Query("apartmentNumber"))
	if apartmentNumber == "" {
		platform.AbortWithError(c, http.StatusBadRequest, "invalid request")
		return
	}
	statuses := parseEnumTokens(c.Query("status"), domain.IsValidBillStatus)
	bills, err := h.service.ListByApartment(c.Request.Context(), apartmentNumber, statuses)
	if err != nil {
		writeInternalError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, toBillFullResponses(bills))
}

// Get handles GET /internal/v1/bills/{id}.
func (h *InternalBillHandler) Get(c *gin.Context) {
	id, ok := parsePathID(c)
	if !ok {
		platform.AbortWithError(c, http.StatusNotFound, "not found")
		return
	}
	bill, err := h.service.Get(c.Request.Context(), id)
	if err != nil {
		writeInternalError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, toBillFullResponse(*bill))
}

// ByReference handles GET /internal/v1/bills/by-reference/{code}.
func (h *InternalBillHandler) ByReference(c *gin.Context) {
	code := strings.TrimSpace(c.Param("code"))
	if code == "" {
		platform.AbortWithError(c, http.StatusBadRequest, "invalid request")
		return
	}
	bills, err := h.service.ListByReference(c.Request.Context(), code)
	if err != nil {
		writeInternalError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, toBillFullResponses(bills))
}

// ManualPayment handles POST /internal/v1/bills/{id}/payments/manual.
func (h *InternalBillHandler) ManualPayment(c *gin.Context) {
	id, ok := parsePathID(c)
	if !ok {
		platform.AbortWithError(c, http.StatusNotFound, "not found")
		return
	}
	var request ManualPaymentRequest
	if err := c.ShouldBindJSON(&request); err != nil || strings.TrimSpace(request.RequestID) == "" {
		platform.AbortWithError(c, http.StatusBadRequest, "invalid request")
		return
	}
	confirmedBy := strings.TrimSpace(request.ConfirmedBy)
	if confirmedBy == "" {
		confirmedBy = "internal"
	}
	bill, err := h.service.ConfirmPayment(c.Request.Context(), id, confirmedBy, request.RequestID)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrNotFound):
			platform.AbortWithError(c, http.StatusNotFound, "not found")
		case errors.Is(err, domain.ErrAlreadyPaid):
			platform.AbortWithError(c, http.StatusConflict, "already paid")
		default:
			writeInternalError(c, h.logger, err)
		}
		return
	}
	c.JSON(http.StatusOK, toBillFullResponse(*bill))
}

// FeeUnit handles GET /internal/v1/fee-units.
func (h *InternalBillHandler) FeeUnit(c *gin.Context) {
	unit, err := h.service.FeeUnit(c.Request.Context())
	if err != nil {
		writeInternalError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, unit)
}

func writeServiceError(c *gin.Context, logger *slog.Logger, err error) {
	var validation *domain.ValidationError
	switch {
	case errors.As(err, &validation):
		platform.AbortWithSpringError(c, http.StatusBadRequest, "Bad Request")
	case errors.Is(err, domain.ErrPropertyUnavailable):
		platform.AbortWithError(c, http.StatusServiceUnavailable, "property service unavailable")
	case errors.Is(err, domain.ErrPropertyUnauthorized):
		platform.AbortWithError(c, http.StatusBadGateway, "property service unauthorized")
	case errors.Is(err, domain.ErrHasPayments):
		platform.AbortWithError(c, http.StatusConflict, "Không thể xóa hóa đơn đã có thanh toán")
	case errors.Is(err, domain.ErrPaidBillCannotDelete):
		platform.AbortWithError(c, http.StatusConflict, "Không thể xóa hóa đơn đã thanh toán")
	case errors.Is(err, domain.ErrPaidBillImmutable):
		platform.AbortWithError(c, http.StatusConflict, "Không thể thay đổi hóa đơn đã thanh toán")
	case errors.Is(err, domain.ErrRequestTypeMismatch):
		platform.AbortWithError(c, http.StatusConflict, "requestId đã được dùng cho thao tác khác")
	case errors.Is(err, domain.ErrRequestBillMismatch):
		platform.AbortWithError(c, http.StatusConflict, "requestId đã được dùng cho hóa đơn khác")
	default:
		logger.Error("billing request failed",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"error", err,
		)
		platform.InternalError(c)
	}
}

func writeInternalError(c *gin.Context, logger *slog.Logger, err error) {
	var validation *domain.ValidationError
	switch {
	case errors.As(err, &validation):
		platform.AbortWithError(c, http.StatusBadRequest, "invalid request")
	case errors.Is(err, domain.ErrNotFound):
		platform.AbortWithError(c, http.StatusNotFound, "not found")
	case errors.Is(err, domain.ErrApartmentNotFound):
		platform.AbortWithError(c, http.StatusNotFound, "apartment not found")
	case errors.Is(err, domain.ErrPropertyUnavailable):
		platform.AbortWithError(c, http.StatusServiceUnavailable, "property service unavailable")
	case errors.Is(err, domain.ErrPropertyUnauthorized):
		platform.AbortWithError(c, http.StatusBadGateway, "property service unauthorized")
	case errors.Is(err, domain.ErrHasPayments):
		platform.AbortWithError(c, http.StatusConflict, "bill has payments")
	case errors.Is(err, domain.ErrPaidBillCannotDelete):
		platform.AbortWithError(c, http.StatusConflict, "paid bill cannot be deleted")
	case errors.Is(err, domain.ErrPaidBillImmutable):
		platform.AbortWithError(c, http.StatusConflict, "paid bill is immutable")
	case errors.Is(err, domain.ErrRequestTypeMismatch):
		platform.AbortWithError(c, http.StatusConflict, "requestId already used by another request type")
	case errors.Is(err, domain.ErrRequestBillMismatch):
		platform.AbortWithError(c, http.StatusConflict, "requestId already used for another bill")
	default:
		logger.Error("internal billing request failed",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"error", err,
		)
		platform.InternalError(c)
	}
}

func parsePathID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}
