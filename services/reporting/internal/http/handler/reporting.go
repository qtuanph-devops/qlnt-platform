// Package handler exposes HTTP handlers for the reporting service.
package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/client"
	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/export"
	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/http/middleware"
	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/httpx"
	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/service"
)

const xlsxContentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

// ReportingService defines the reporting and export use cases used by HTTP handlers.
type ReportingService interface {
	RevenueReport(ctx context.Context, from, to, groupBy string) (*service.RevenueReport, error)
	ApartmentReport(ctx context.Context) (*service.ApartmentReport, error)
	OverviewReport(ctx context.Context) (*service.OverviewReport, error)
	ListBillsForExport(ctx context.Context) ([]service.BillRecord, error)
	ListApartmentsForExport(ctx context.Context) ([]service.ApartmentRecord, error)
	ListUsersForExport(ctx context.Context) ([]service.UserExportRow, error)
}

// ReportingHandler serves /api/reports/** and XLSX export endpoints.
type ReportingHandler struct {
	service ReportingService
	logger  *slog.Logger
}

// NewReportingHandler creates a ReportingHandler.
func NewReportingHandler(svc ReportingService, logger *slog.Logger) *ReportingHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &ReportingHandler{service: svc, logger: logger}
}

// Revenue handles GET /api/reports/revenue.
func (h *ReportingHandler) Revenue(c *gin.Context) {
	report, err := h.service.RevenueReport(
		c.Request.Context(),
		c.Query("from"),
		c.Query("to"),
		c.Query("groupBy"),
	)
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, report)
}

// Apartments handles GET /api/reports/apartments.
func (h *ReportingHandler) Apartments(c *gin.Context) {
	report, err := h.service.ApartmentReport(c.Request.Context())
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, report)
}

// Overview handles GET /api/reports/overview.
func (h *ReportingHandler) Overview(c *gin.Context) {
	report, err := h.service.OverviewReport(c.Request.Context())
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, report)
}

// ExportBills handles GET /api/admin/export/bills.
func (h *ReportingHandler) ExportBills(c *gin.Context) {
	bills, err := h.service.ListBillsForExport(c.Request.Context())
	if err != nil {
		h.writeError(c, err)
		return
	}
	content, err := export.BillsXLSX(bills)
	if err != nil {
		h.logInternalError(c, "render bills workbook", err)
		httpx.InternalError(c)
		return
	}
	c.Header("Content-Disposition", `attachment; filename="bills.xlsx"`)
	c.Data(http.StatusOK, xlsxContentType, content)
}

// ExportApartments handles GET /api/export/apartments.
func (h *ReportingHandler) ExportApartments(c *gin.Context) {
	apartments, err := h.service.ListApartmentsForExport(c.Request.Context())
	if err != nil {
		h.writeError(c, err)
		return
	}
	content, err := export.ApartmentsXLSX(apartments)
	if err != nil {
		h.logInternalError(c, "render apartments workbook", err)
		httpx.InternalError(c)
		return
	}
	c.Header("Content-Disposition", `attachment; filename="apartments.xlsx"`)
	c.Data(http.StatusOK, xlsxContentType, content)
}

// ExportUsers handles GET /api/export/users.
func (h *ReportingHandler) ExportUsers(c *gin.Context) {
	rows, err := h.service.ListUsersForExport(c.Request.Context())
	if err != nil {
		h.writeError(c, err)
		return
	}
	content, err := export.UsersXLSX(rows)
	if err != nil {
		h.logInternalError(c, "render users workbook", err)
		httpx.InternalError(c)
		return
	}
	c.Header("Content-Disposition", `attachment; filename="users.xlsx"`)
	c.Data(http.StatusOK, xlsxContentType, content)
}

func (h *ReportingHandler) writeError(c *gin.Context, err error) {
	if errors.Is(err, service.ErrInvalidInput) {
		httpx.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}
	if errors.Is(err, client.ErrUpstream) {
		h.logger.Warn("upstream request failed",
			"request_id", c.GetString(middleware.ContextKeyRequestID),
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"error", err,
		)
		httpx.AbortWithError(c, http.StatusBadGateway, "upstream unavailable")
		return
	}
	h.logInternalError(c, "reporting request failed", err)
	httpx.InternalError(c)
}

func (h *ReportingHandler) logInternalError(c *gin.Context, msg string, err error) {
	h.logger.Error(msg,
		"request_id", c.GetString(middleware.ContextKeyRequestID),
		"method", c.Request.Method,
		"path", c.Request.URL.Path,
		"error", err,
	)
}
