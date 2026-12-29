package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

type fakeIdentity struct {
	users     []UserRecord
	residents []ResidentRecord
	err       error
}

func (f *fakeIdentity) ListUsers(context.Context) ([]UserRecord, error) {
	return f.users, f.err
}
func (f *fakeIdentity) ListResidents(context.Context) ([]ResidentRecord, error) {
	return f.residents, f.err
}

type fakeProperty struct {
	apartments []ApartmentRecord
	err        error
}

func (f *fakeProperty) ListApartments(context.Context) ([]ApartmentRecord, error) {
	return f.apartments, f.err
}

type fakeBilling struct {
	bills []BillRecord
	err   error
}

func (f *fakeBilling) ListBills(context.Context) ([]BillRecord, error) {
	return f.bills, f.err
}

func sampleFixture() (*fakeIdentity, *fakeProperty, *fakeBilling) {
	resID := int64(10)
	phone := "0901234567"
	age := int64(25)
	status := "ACTIVE"
	floor1 := int32(1)
	floor2 := int32(2)
	area1 := 25.5
	area2 := 40.0
	rent := "RENT"
	vacant := "VACANT"
	std := "STANDARD"
	kiot := "KIOT"
	pastDue := "2026-12-01"
	futureDue := "2026-12-30"

	id := &fakeIdentity{
		users: []UserRecord{
			{ID: 2, Name: "alice", Role: "USER", Activation: true, ResidentID: &resID},
			{ID: 1, Name: "admin", Role: "ADMIN", Activation: true},
			{ID: 3, Name: "bob", Role: "USER", Activation: false},
		},
		residents: []ResidentRecord{
			{ID: resID, FullName: "Alice Nguyen", Email: "alice@example.com", Phone: &phone, Age: &age, ApartmentNumbers: []string{"A0001", "A0002"}, Status: &status},
		},
	}
	prop := &fakeProperty{
		apartments: []ApartmentRecord{
			{ID: 1, ApartmentNumber: "A0001", RoomNumber: "101", Floor: &floor1, Area: &area1, Status: &rent, Type: &kiot},
			{ID: 2, ApartmentNumber: "A0002", RoomNumber: "201", Floor: &floor2, Area: &area2, Status: &vacant, Type: &std},
		},
	}
	bill := &fakeBilling{
		bills: []BillRecord{
			{ID: 1, ApartmentNumber: "A0001", BillType: "WATER", Amount: json.Number("100000.50"), DueDate: &pastDue, Status: "PAID", CreatedAt: "2026-11-15T10:00:00", Paid: true},
			{ID: 2, ApartmentNumber: "A0001", BillType: "ELECTRICITY", Amount: json.Number("250000.25"), DueDate: &pastDue, Status: "UNPAID", CreatedAt: "2026-12-01T08:00:00", Paid: false},
			{ID: 3, ApartmentNumber: "A0002", BillType: "WATER", Amount: json.Number("50000.00"), DueDate: &futureDue, Status: "UNPAID", CreatedAt: "2026-12-10T08:00:00", Paid: false},
		},
	}
	return id, prop, bill
}

func TestRevenueReportAggregationsAndFilters(t *testing.T) {
	id, prop, bill := sampleFixture()
	svc := New(id, prop, bill)
	svc.now = func() time.Time { return time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC) }

	rep, err := svc.RevenueReport(context.Background(), "", "", "month")
	if err != nil {
		t.Fatalf("RevenueReport() error = %v", err)
	}
	if rep.TotalBills != 3 || rep.PaidBills != 1 || rep.UnpaidBills != 2 || rep.OverdueBills != 1 {
		t.Fatalf("counts = %+v", rep)
	}
	if rep.TotalAmount != "400000.75" || rep.PaidAmount != "100000.50" || rep.UnpaidAmount != "300000.25" || rep.OverdueAmount != "250000.25" {
		t.Fatalf("amounts = %+v", rep)
	}
	if len(rep.ByPeriod) != 2 || rep.ByPeriod[0].Period != "2026-11" || rep.ByPeriod[1].Period != "2026-12" {
		t.Fatalf("ByPeriod = %+v", rep.ByPeriod)
	}

	filtered, err := svc.RevenueReport(context.Background(), "2026-12-01", "2026-12-31", "quarter")
	if err != nil {
		t.Fatalf("filtered RevenueReport() error = %v", err)
	}
	if filtered.TotalBills != 2 || filtered.TotalAmount != "300000.25" || filtered.ByPeriod[0].Period != "2026-Q4" {
		t.Fatalf("filtered = %+v", filtered)
	}

	if _, err := svc.RevenueReport(context.Background(), "bad", "", ""); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid date err = %v, want ErrInvalidInput", err)
	}
	if _, err := svc.RevenueReport(context.Background(), "", "", "week"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid groupBy err = %v, want ErrInvalidInput", err)
	}
	if _, err := svc.RevenueReport(context.Background(), "2026-12-10", "2026-12-01", ""); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("inverted range err = %v, want ErrInvalidInput", err)
	}
}

func TestApartmentAndOverviewAndUserExport(t *testing.T) {
	id, prop, bill := sampleFixture()
	svc := New(id, prop, bill)
	svc.now = func() time.Time { return time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC) }

	apt, err := svc.ApartmentReport(context.Background())
	if err != nil {
		t.Fatalf("ApartmentReport() error = %v", err)
	}
	if apt.TotalApartments != 2 || apt.OccupiedApartments != 1 || apt.VacantApartments != 1 || apt.OccupancyRate != 50 {
		t.Fatalf("apt = %+v", apt)
	}
	if apt.TotalArea != 65.5 || apt.AverageArea != 32.75 || len(apt.ByFloor) != 2 {
		t.Fatalf("apt areas/floors = %+v", apt)
	}

	ov, err := svc.OverviewReport(context.Background())
	if err != nil {
		t.Fatalf("OverviewReport() error = %v", err)
	}
	if ov.Users.Total != 3 || ov.Users.Active != 2 || ov.Users.Inactive != 1 || ov.Users.Admins != 1 || ov.Users.Residents != 1 {
		t.Fatalf("ov.Users = %+v", ov.Users)
	}
	if ov.Billing.TotalAmount != "400000.75" {
		t.Fatalf("ov.Billing = %+v", ov.Billing)
	}

	rows, err := svc.ListUsersForExport(context.Background())
	if err != nil {
		t.Fatalf("ListUsersForExport() error = %v", err)
	}
	if len(rows) != 3 || rows[0].ID != 1 || rows[1].FullName != "Alice Nguyen" || len(rows[1].ApartmentNumbers) != 2 {
		t.Fatalf("rows = %+v", rows)
	}
}
