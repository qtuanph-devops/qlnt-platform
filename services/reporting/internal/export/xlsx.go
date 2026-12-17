// Package export renders XLSX workbooks for bills, apartments, and users.
package export

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"

	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/service"
)

const (
	billsSheetName      = "Bills"
	apartmentsSheetName = "Apartments"
	usersSheetName      = "Users"
)

var (
	billHeaders = []string{
		"id",
		"apartmentNumber",
		"billType",
		"amount",
		"dueDate",
		"status",
		"description",
		"createdAt",
	}
	apartmentHeaders = []string{
		"id",
		"apartmentNumber",
		"roomNumber",
		"floor",
		"area",
		"status",
		"type",
	}
	userHeaders = []string{
		"id",
		"name",
		"fullName",
		"email",
		"phone",
		"age",
		"role",
		"activation",
		"apartmentNumbers",
		"status",
	}
)

// BillsXLSX builds the admin bills export workbook.
func BillsXLSX(bills []service.BillRecord) ([]byte, error) {
	file := excelize.NewFile()
	defer func() { _ = file.Close() }()

	if err := file.SetSheetName("Sheet1", billsSheetName); err != nil {
		return nil, fmt.Errorf("rename bills sheet: %w", err)
	}
	if err := applyHeaderRow(file, billsSheetName, billHeaders); err != nil {
		return nil, err
	}
	amountStyle, err := file.NewStyle(&excelize.Style{NumFmt: 2})
	if err != nil {
		return nil, fmt.Errorf("create amount style: %w", err)
	}

	for idx, bill := range bills {
		row := idx + 2
		dueDate := derefString(bill.DueDate)
		description := derefString(bill.Description)
		amountText := formatDecimal(bill.Amount.String())

		values := []any{
			bill.ID,
			bill.ApartmentNumber,
			bill.BillType,
			amountText,
			dueDate,
			bill.Status,
			description,
			bill.CreatedAt,
		}
		for colIdx, val := range values {
			cell, err := excelize.CoordinatesToCellName(colIdx+1, row)
			if err != nil {
				return nil, fmt.Errorf("build bill cell: %w", err)
			}
			if colIdx == 3 {
				if err := file.SetCellDefault(billsSheetName, cell, amountText); err != nil {
					return nil, fmt.Errorf("write bill amount: %w", err)
				}
				if err := file.SetCellStyle(billsSheetName, cell, cell, amountStyle); err != nil {
					return nil, fmt.Errorf("style bill amount: %w", err)
				}
				continue
			}
			if err := file.SetCellValue(billsSheetName, cell, val); err != nil {
				return nil, fmt.Errorf("write bill cell: %w", err)
			}
		}
	}

	if err := finishSheet(file, billsSheetName, []float64{8, 18, 16, 14, 14, 12, 32, 24}, len(bills)); err != nil {
		return nil, err
	}
	return writeBytes(file)
}

// ApartmentsXLSX builds the admin apartments export workbook.
func ApartmentsXLSX(apartments []service.ApartmentRecord) ([]byte, error) {
	file := excelize.NewFile()
	defer func() { _ = file.Close() }()

	if err := file.SetSheetName("Sheet1", apartmentsSheetName); err != nil {
		return nil, fmt.Errorf("rename apartments sheet: %w", err)
	}
	if err := applyHeaderRow(file, apartmentsSheetName, apartmentHeaders); err != nil {
		return nil, err
	}

	for idx, apt := range apartments {
		var floor any = ""
		if apt.Floor != nil {
			floor = *apt.Floor
		}
		var area any = ""
		if apt.Area != nil {
			area = *apt.Area
		}
		values := []any{
			apt.ID,
			apt.ApartmentNumber,
			apt.RoomNumber,
			floor,
			area,
			derefString(apt.Status),
			derefString(apt.Type),
		}
		cell, err := excelize.CoordinatesToCellName(1, idx+2)
		if err != nil {
			return nil, fmt.Errorf("resolve apartment row %d: %w", idx+2, err)
		}
		if err := file.SetSheetRow(apartmentsSheetName, cell, &values); err != nil {
			return nil, fmt.Errorf("write apartment row %d: %w", idx+2, err)
		}
	}

	if err := finishSheet(file, apartmentsSheetName, []float64{8, 18, 14, 10, 10, 14, 14}, len(apartments)); err != nil {
		return nil, err
	}
	return writeBytes(file)
}

// UsersXLSX builds the admin users export workbook.
func UsersXLSX(rows []service.UserExportRow) ([]byte, error) {
	file := excelize.NewFile()
	defer func() { _ = file.Close() }()

	if err := file.SetSheetName("Sheet1", usersSheetName); err != nil {
		return nil, fmt.Errorf("rename users sheet: %w", err)
	}
	if err := applyHeaderRow(file, usersSheetName, userHeaders); err != nil {
		return nil, err
	}

	for idx, row := range rows {
		var age any = ""
		if row.Age != nil {
			age = *row.Age
		}
		values := []any{
			row.ID,
			row.Name,
			row.FullName,
			row.Email,
			row.Phone,
			age,
			row.Role,
			strconv.FormatBool(row.Activation),
			strings.Join(row.ApartmentNumbers, ", "),
			derefString(row.Status),
		}
		cell, err := excelize.CoordinatesToCellName(1, idx+2)
		if err != nil {
			return nil, fmt.Errorf("resolve user row %d: %w", idx+2, err)
		}
		if err := file.SetSheetRow(usersSheetName, cell, &values); err != nil {
			return nil, fmt.Errorf("write user row %d: %w", idx+2, err)
		}
	}

	if err := finishSheet(file, usersSheetName, []float64{8, 18, 26, 30, 16, 8, 10, 12, 28, 14}, len(rows)); err != nil {
		return nil, err
	}
	return writeBytes(file)
}

func applyHeaderRow(file *excelize.File, sheet string, headers []string) error {
	headerStyle, err := file.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"DDEBF7"}},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border: []excelize.Border{
			{Type: "left", Color: "B7C9D6", Style: 1},
			{Type: "top", Color: "B7C9D6", Style: 1},
			{Type: "right", Color: "B7C9D6", Style: 1},
			{Type: "bottom", Color: "B7C9D6", Style: 1},
		},
	})
	if err != nil {
		return fmt.Errorf("create header style: %w", err)
	}
	if err := file.SetSheetRow(sheet, "A1", &headers); err != nil {
		return fmt.Errorf("write header row: %w", err)
	}
	lastHeaderCell, err := excelize.CoordinatesToCellName(len(headers), 1)
	if err != nil {
		return fmt.Errorf("resolve header range: %w", err)
	}
	if err := file.SetCellStyle(sheet, "A1", lastHeaderCell, headerStyle); err != nil {
		return fmt.Errorf("style header row: %w", err)
	}
	return nil
}

func finishSheet(file *excelize.File, sheet string, widths []float64, rowCount int) error {
	for idx, width := range widths {
		col, err := excelize.ColumnNumberToName(idx + 1)
		if err != nil {
			return fmt.Errorf("resolve column %d: %w", idx+1, err)
		}
		if err := file.SetColWidth(sheet, col, col, width); err != nil {
			return fmt.Errorf("set column %s width: %w", col, err)
		}
	}
	lastRow := rowCount + 1
	if lastRow < 2 {
		lastRow = 2
	}
	lastCell, err := excelize.CoordinatesToCellName(len(widths), lastRow)
	if err != nil {
		return fmt.Errorf("resolve filter range: %w", err)
	}
	if err := file.AutoFilter(sheet, "A1:"+lastCell, nil); err != nil {
		return fmt.Errorf("set auto filter: %w", err)
	}
	if err := file.SetPanes(sheet, &excelize.Panes{
		Freeze:      true,
		YSplit:      1,
		TopLeftCell: "A2",
		ActivePane:  "bottomLeft",
	}); err != nil {
		return fmt.Errorf("freeze header row: %w", err)
	}
	return nil
}

func writeBytes(file *excelize.File) ([]byte, error) {
	buf, err := file.WriteToBuffer()
	if err != nil {
		return nil, fmt.Errorf("write workbook: %w", err)
	}
	return buf.Bytes(), nil
}

func derefString(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func formatDecimal(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "0.00"
	}
	d, err := decimal.NewFromString(trimmed)
	if err != nil {
		return "0.00"
	}
	return d.StringFixed(2)
}
