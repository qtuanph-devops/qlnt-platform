package export_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/export"
	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/service"
)

func TestWorkbooksRenderHeadersAndRows(t *testing.T) {
	due := "2026-12-20"
	desc := "Tien nuoc T12"
	billsData, err := export.BillsXLSX([]service.BillRecord{
		{
			ID:              1,
			ApartmentNumber: "A0001",
			BillType:        "WATER",
			Amount:          json.Number("125000.5"),
			DueDate:         &due,
			Status:          "UNPAID",
			Description:     &desc,
			CreatedAt:       "2026-12-01T10:00:00",
		},
	})
	if err != nil {
		t.Fatalf("BillsXLSX() error = %v", err)
	}
	checkCell(t, billsData, "Bills", "A1", "id")
	checkCell(t, billsData, "Bills", "D2", "125000.50")

	floor := int32(2)
	area := 42.5
	status := "RENT"
	aptType := "STANDARD"
	aptsData, err := export.ApartmentsXLSX([]service.ApartmentRecord{
		{ID: 3, ApartmentNumber: "A0003", RoomNumber: "201", Floor: &floor, Area: &area, Status: &status, Type: &aptType},
	})
	if err != nil {
		t.Fatalf("ApartmentsXLSX() error = %v", err)
	}
	checkCell(t, aptsData, "Apartments", "B1", "apartmentNumber")
	checkCell(t, aptsData, "Apartments", "B2", "A0003")

	age := int64(28)
	uStatus := "ACTIVE"
	usersData, err := export.UsersXLSX([]service.UserExportRow{
		{
			ID:               5,
			Name:             "alice",
			FullName:         "Alice Nguyen",
			Email:            "alice@example.com",
			Phone:            "0901234567",
			Age:              &age,
			Role:             "USER",
			Activation:       true,
			ApartmentNumbers: []string{"A0001", "A0002"},
			Status:           &uStatus,
		},
	})
	if err != nil {
		t.Fatalf("UsersXLSX() error = %v", err)
	}
	checkCell(t, usersData, "Users", "I2", "A0001, A0002")
}

func checkCell(t *testing.T, payload []byte, sheet, cell, want string) {
	t.Helper()
	f, err := excelize.OpenReader(bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("OpenReader() error = %v", err)
	}
	defer func() { _ = f.Close() }()
	got, err := f.GetCellValue(sheet, cell)
	if err != nil {
		t.Fatalf("GetCellValue(%s, %s) error = %v", sheet, cell, err)
	}
	if got != want {
		t.Fatalf("%s!%s = %q, want %q", sheet, cell, got, want)
	}
}
