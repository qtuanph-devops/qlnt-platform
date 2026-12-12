// Package export renders the BFF XLSX exports.
package export

import (
	"fmt"
	"strconv"

	"github.com/xuri/excelize/v2"

	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/service"
)

const (
	usersSheetName = "Users"
	usersColumns   = 10
)

var usersHeaders = []string{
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

// UsersXLSX builds the admin users export workbook.
func UsersXLSX(rows []service.ExportRow) ([]byte, error) {
	file := excelize.NewFile()
	defer func() {
		_ = file.Close()
	}()

	if err := file.SetSheetName("Sheet1", usersSheetName); err != nil {
		return nil, fmt.Errorf("rename users sheet: %w", err)
	}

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
		return nil, fmt.Errorf("create header style: %w", err)
	}

	if err := file.SetSheetRow(usersSheetName, "A1", &usersHeaders); err != nil {
		return nil, fmt.Errorf("write header row: %w", err)
	}
	lastHeaderCell, err := excelize.CoordinatesToCellName(usersColumns, 1)
	if err != nil {
		return nil, fmt.Errorf("resolve header range: %w", err)
	}
	if err := file.SetCellStyle(usersSheetName, "A1", lastHeaderCell, headerStyle); err != nil {
		return nil, fmt.Errorf("style header row: %w", err)
	}

	for index, row := range rows {
		values := []interface{}{
			row.ID,
			row.Name,
			row.FullName,
			row.Email,
			row.Phone,
			optionalAge(row.Age),
			row.Role,
			strconv.FormatBool(row.Activation),
			joinApartmentNumbers(row.ApartmentNumbers),
			optionalStatus(row.Status),
		}
		cell, err := excelize.CoordinatesToCellName(1, index+2)
		if err != nil {
			return nil, fmt.Errorf("resolve row %d: %w", index+2, err)
		}
		if err := file.SetSheetRow(usersSheetName, cell, &values); err != nil {
			return nil, fmt.Errorf("write row %d: %w", index+2, err)
		}
	}

	widths := []float64{8, 18, 26, 30, 16, 8, 10, 12, 28, 14}
	for index, width := range widths {
		column, err := excelize.ColumnNumberToName(index + 1)
		if err != nil {
			return nil, fmt.Errorf("resolve column %d: %w", index+1, err)
		}
		if err := file.SetColWidth(usersSheetName, column, column, width); err != nil {
			return nil, fmt.Errorf("set column %s width: %w", column, err)
		}
	}

	lastRow := len(rows) + 1
	if lastRow < 2 {
		lastRow = 2
	}
	lastCell, err := excelize.CoordinatesToCellName(usersColumns, lastRow)
	if err != nil {
		return nil, fmt.Errorf("resolve filter range: %w", err)
	}
	if err := file.AutoFilter(usersSheetName, "A1:"+lastCell, nil); err != nil {
		return nil, fmt.Errorf("set auto filter: %w", err)
	}
	if err := file.SetPanes(usersSheetName, &excelize.Panes{
		Freeze:      true,
		YSplit:      1,
		TopLeftCell: "A2",
		ActivePane:  "bottomLeft",
	}); err != nil {
		return nil, fmt.Errorf("freeze header row: %w", err)
	}

	buffer, err := file.WriteToBuffer()
	if err != nil {
		return nil, fmt.Errorf("write workbook: %w", err)
	}
	return buffer.Bytes(), nil
}

func optionalAge(age *int64) interface{} {
	if age == nil {
		return ""
	}
	return *age
}

func optionalStatus(status *string) string {
	if status == nil {
		return ""
	}
	return *status
}

func joinApartmentNumbers(values []string) string {
	if len(values) == 0 {
		return ""
	}
	result := values[0]
	for _, value := range values[1:] {
		result += ", " + value
	}
	return result
}
