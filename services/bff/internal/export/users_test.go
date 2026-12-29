package export

import (
	"bytes"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/service"
)

func TestUsersXLSXHeaderAndRows(t *testing.T) {
	age := int64(35)
	status := "THUONGTRU"
	data, err := UsersXLSX([]service.ExportRow{
		{
			ID:               7,
			Name:             "alice",
			FullName:         "Alice Nguyen",
			Email:            "alice@example.com",
			Phone:            "0901000001",
			Age:              &age,
			Role:             "USER",
			Activation:       true,
			ApartmentNumbers: []string{"A1", "A2"},
			Status:           &status,
		},
	})
	if err != nil {
		t.Fatalf("build xlsx: %v", err)
	}

	file, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("open xlsx: %v", err)
	}
	defer func() {
		_ = file.Close()
	}()

	rows, err := file.GetRows("Users")
	if err != nil {
		t.Fatalf("get rows: %v", err)
	}
	expectedHeaders := []string{
		"id", "name", "fullName", "email", "phone", "age", "role", "activation", "apartmentNumbers", "status",
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %+v", rows)
	}
	for index, expected := range expectedHeaders {
		if rows[0][index] != expected {
			t.Fatalf("header %d = %q, want %q", index, rows[0][index], expected)
		}
	}
	expectedData := []string{"7", "alice", "Alice Nguyen", "alice@example.com", "0901000001", "35", "USER", "true", "A1, A2", "THUONGTRU"}
	for index, expected := range expectedData {
		if rows[1][index] != expected {
			t.Fatalf("data %d = %q, want %q", index, rows[1][index], expected)
		}
	}
}

func TestUsersXLSXEmptyStillHasHeaders(t *testing.T) {
	data, err := UsersXLSX(nil)
	if err != nil {
		t.Fatalf("build xlsx: %v", err)
	}
	file, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("open xlsx: %v", err)
	}
	defer func() {
		_ = file.Close()
	}()
	rows, err := file.GetRows("Users")
	if err != nil {
		t.Fatalf("get rows: %v", err)
	}
	if len(rows) != 1 || len(rows[0]) != usersColumns {
		t.Fatalf("rows = %+v", rows)
	}
}
