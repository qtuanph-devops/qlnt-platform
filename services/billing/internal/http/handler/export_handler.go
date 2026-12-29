package handler

import (
	"fmt"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"

	domain "github.com/qtuanph-devops/qlnt-platform/services/billing/internal/domain"
	"github.com/qtuanph-devops/qlnt-platform/services/billing/internal/platform"
)

const (
	billsSheetName = "Bills"
	billsFileName  = "bills.xlsx"
	billsMediaType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
)

var billExportColumns = []string{
	"id",
	"apartmentNumber",
	"billType",
	"amount",
	"dueDate",
	"status",
	"description",
	"createdAt",
}

// ExportHandler serves admin XLSX exports.
type ExportHandler struct {
	service *domain.Service
	logger  *slog.Logger
}

// NewExportHandler creates an export handler.
func NewExportHandler(service *domain.Service, logger *slog.Logger) *ExportHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &ExportHandler{service: service, logger: logger}
}

// Bills handles GET /api/admin/export/bills.
func (h *ExportHandler) Bills(c *gin.Context) {
	bills, err := h.service.List(c.Request.Context())
	if err != nil {
		writeServiceError(c, h.logger, err)
		return
	}
	content, err := buildBillsWorkbook(bills)
	if err != nil {
		h.logger.Error("build bills workbook",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"error", err,
		)
		platform.InternalError(c)
		return
	}

	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, billsFileName))
	c.Data(http.StatusOK, billsMediaType, content)
}

func buildBillsWorkbook(bills []domain.Bill) ([]byte, error) {
	file := excelize.NewFile()
	defer func() {
		_ = file.Close()
	}()

	if err := file.SetSheetName("Sheet1", billsSheetName); err != nil {
		return nil, fmt.Errorf("rename export sheet: %w", err)
	}
	if err := writeBillExportHeader(file); err != nil {
		return nil, err
	}
	amountStyle, err := file.NewStyle(&excelize.Style{NumFmt: 2})
	if err != nil {
		return nil, fmt.Errorf("create amount style: %w", err)
	}
	for row, bill := range bills {
		if err := writeBillExportRow(file, row+2, bill, amountStyle); err != nil {
			return nil, err
		}
	}

	buffer, err := file.WriteToBuffer()
	if err != nil {
		return nil, fmt.Errorf("write bills workbook: %w", err)
	}
	return buffer.Bytes(), nil
}

func writeBillExportHeader(file *excelize.File) error {
	for index, column := range billExportColumns {
		cell, err := excelize.CoordinatesToCellName(index+1, 1)
		if err != nil {
			return fmt.Errorf("build header cell: %w", err)
		}
		if err := file.SetCellStr(billsSheetName, cell, column); err != nil {
			return fmt.Errorf("write header %q: %w", column, err)
		}
	}
	return nil
}

func writeBillExportRow(file *excelize.File, row int, bill domain.Bill, amountStyle int) error {
	dueDate := ""
	if bill.DueDate != nil {
		dueDate = platform.FormatDate(*bill.DueDate)
	}
	description := ""
	if bill.Description != nil {
		description = *bill.Description
	}
	values := []any{
		bill.ID,
		bill.ApartmentNumber,
		string(bill.BillType),
		bill.Amount.StringFixed(2),
		dueDate,
		string(bill.Status),
		description,
		platform.FormatDateTime(bill.CreatedAt),
	}

	for index, value := range values {
		cell, err := excelize.CoordinatesToCellName(index+1, row)
		if err != nil {
			return fmt.Errorf("build bill cell: %w", err)
		}
		// The amount is written as an exact decimal string with a 0.00 number
		// format; converting through float64 would lose the decimal guarantee.
		if index == 3 {
			if err := file.SetCellDefault(billsSheetName, cell, bill.Amount.StringFixed(2)); err != nil {
				return fmt.Errorf("write bill amount: %w", err)
			}
			if err := file.SetCellStyle(billsSheetName, cell, cell, amountStyle); err != nil {
				return fmt.Errorf("style bill amount: %w", err)
			}
			continue
		}
		if err := file.SetCellValue(billsSheetName, cell, value); err != nil {
			return fmt.Errorf("write bill cell: %w", err)
		}
	}
	return nil
}
