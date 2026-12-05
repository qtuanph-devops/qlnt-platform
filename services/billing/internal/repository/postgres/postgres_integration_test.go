package postgres

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	domain "github.com/qtuanph-devops/qlnt-platform/services/billing/internal/domain"
)

func integrationPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatalf("connect test database: %v", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		t.Fatalf("ping test database: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func cleanDatabase(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `TRUNCATE payments, outbox_events, billing_requests, bills, apartment_fee_units RESTART IDENTITY CASCADE`); err != nil {
		t.Fatalf("truncate test database: %v", err)
	}
}

func testRepository(t *testing.T) (*Repository, *pgxpool.Pool) {
	t.Helper()
	pool := integrationPool(t)
	cleanDatabase(t, pool)
	return New(pool, slog.New(slog.NewTextHandler(os.Stdout, nil)), "https://qr.randompay.vn/"), pool
}

func countRows(t *testing.T, pool *pgxpool.Pool, table string) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM "+table).Scan(&count); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return count
}

func TestCreateListFilterAndOutbox(t *testing.T) {
	repo, pool := testRepository(t)
	ctx := context.Background()
	dueDate := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	description := "phí thuê căn hộ A0001"

	bill, err := repo.Create(ctx, domain.CreateBillInput{
		ApartmentNumber: "A0001",
		BillType:        domain.TypeFixedCost,
		Amount:          decimal.NewFromInt(1500000),
		DueDate:         &dueDate,
		Description:     &description,
	})
	if err != nil {
		t.Fatalf("create bill: %v", err)
	}
	if bill.ID != 1 {
		t.Fatalf("id = %d, want 1", bill.ID)
	}
	if bill.Status != domain.StatusUnpaid {
		t.Fatalf("status = %s", bill.Status)
	}
	if bill.PaymentReferenceCode == nil || len(*bill.PaymentReferenceCode) < 3 || (*bill.PaymentReferenceCode)[:3] != "RF1" {
		t.Fatalf("reference = %v", bill.PaymentReferenceCode)
	}
	if bill.QRCodeURL == nil || *bill.QRCodeURL != "https://qr.randompay.vn/" {
		t.Fatalf("qr = %v", bill.QRCodeURL)
	}
	if countRows(t, pool, "outbox_events") != 1 {
		t.Fatalf("outbox count = %d, want 1", countRows(t, pool, "outbox_events"))
	}

	filter := domain.ResolvedFilter{Filter: domain.Filter{ApartmentNumber: "a0001", Logic: "AND"}}
	bills, err := repo.List(ctx, filter)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(bills) != 1 || bills[0].ID != 1 {
		t.Fatalf("bills = %+v", bills)
	}

	orEmpty := domain.ResolvedFilter{Filter: domain.Filter{Logic: "OR"}}
	bills, err = repo.List(ctx, orEmpty)
	if err != nil {
		t.Fatalf("OR empty: %v", err)
	}
	if len(bills) != 0 {
		t.Fatalf("OR empty bills = %+v", bills)
	}

	missing, err := repo.GetByID(ctx, 999)
	if !errors.Is(err, domain.ErrNotFound) || missing != nil {
		t.Fatalf("missing = %+v, err=%v", missing, err)
	}
}

func TestConfirmPaymentIsIdempotent(t *testing.T) {
	repo, pool := testRepository(t)
	ctx := context.Background()
	dueDate := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	description := "bill"
	bill, err := repo.Create(ctx, domain.CreateBillInput{
		ApartmentNumber: "A0001",
		BillType:        domain.TypeOther,
		Amount:          decimal.NewFromInt(5000),
		DueDate:         &dueDate,
		Description:     &description,
	})
	if err != nil {
		t.Fatalf("create bill: %v", err)
	}

	paid, err := repo.ConfirmPayment(ctx, domain.ManualPaymentInput{
		BillID:      bill.ID,
		RequestID:   "pay-1",
		ConfirmedBy: "admin",
	})
	if err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if paid.Status != domain.StatusPaid || paid.LastCheckTime == nil {
		t.Fatalf("paid = %+v", paid)
	}
	if countRows(t, pool, "payments") != 1 {
		t.Fatalf("payments = %d, want 1", countRows(t, pool, "payments"))
	}
	outboxAfterFirst := countRows(t, pool, "outbox_events")

	repeat, err := repo.ConfirmPayment(ctx, domain.ManualPaymentInput{
		BillID:      bill.ID,
		RequestID:   "pay-1",
		ConfirmedBy: "admin",
	})
	if err != nil {
		t.Fatalf("repeat confirm: %v", err)
	}
	if repeat.ID != bill.ID {
		t.Fatalf("repeat id = %d", repeat.ID)
	}
	if countRows(t, pool, "payments") != 1 {
		t.Fatalf("payments after repeat = %d, want 1", countRows(t, pool, "payments"))
	}
	if countRows(t, pool, "outbox_events") != outboxAfterFirst {
		t.Fatalf("outbox grew on repeat: %d -> %d", outboxAfterFirst, countRows(t, pool, "outbox_events"))
	}

	if _, err := repo.ConfirmPayment(ctx, domain.ManualPaymentInput{
		BillID:      bill.ID,
		RequestID:   "pay-2",
		ConfirmedBy: "admin",
	}); !errors.Is(err, domain.ErrAlreadyPaid) {
		t.Fatalf("second payment err = %v, want ErrAlreadyPaid", err)
	}
}

func TestFirstOccupancyIsIdempotent(t *testing.T) {
	repo, pool := testRepository(t)
	ctx := context.Background()
	area := decimal.NewFromInt(20)
	status := "RENT"
	input := domain.FirstOccupancyInput{
		RequestID: "first-1",
		Apartment: domain.ApartmentSnapshot{
			ID:              1,
			ApartmentNumber: "A0001",
			Area:            &area,
			Status:          &status,
		},
		FeeUnit:    domain.DefaultFeeUnit(),
		OccurredAt: time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC),
		QRBaseURL:  "https://qr.randompay.vn/",
	}

	first, err := repo.FirstOccupancy(ctx, input)
	if err != nil {
		t.Fatalf("first occupancy: %v", err)
	}
	if !first.Created || len(first.Bills) != 3 {
		t.Fatalf("first = %+v", first)
	}
	wantAmounts := []string{"6000000", "300000", "140000"}
	for i, want := range wantAmounts {
		if first.Bills[i].Amount.String() != want {
			t.Fatalf("bill %d amount = %s, want %s", i, first.Bills[i].Amount, want)
		}
	}
	if countRows(t, pool, "bills") != 3 {
		t.Fatalf("bills = %d", countRows(t, pool, "bills"))
	}

	repeat, err := repo.FirstOccupancy(ctx, input)
	if err != nil {
		t.Fatalf("repeat first occupancy: %v", err)
	}
	if repeat.Created || len(repeat.Bills) != 3 {
		t.Fatalf("repeat = %+v", repeat)
	}
	if repeat.Bills[0].ID != first.Bills[0].ID {
		t.Fatalf("repeat ids differ: %+v vs %+v", repeat.Bills, first.Bills)
	}
	if countRows(t, pool, "bills") != 3 {
		t.Fatalf("bills after repeat = %d", countRows(t, pool, "bills"))
	}
}

func TestDeleteAndFeeUnitSeed(t *testing.T) {
	repo, pool := testRepository(t)
	ctx := context.Background()
	dueDate := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	description := "bill"
	bill, err := repo.Create(ctx, domain.CreateBillInput{
		ApartmentNumber: "A0001",
		BillType:        domain.TypeOther,
		Amount:          decimal.NewFromInt(1000),
		DueDate:         &dueDate,
		Description:     &description,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := repo.Delete(ctx, bill.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := repo.Delete(ctx, bill.ID); err != nil {
		t.Fatalf("second delete: %v", err)
	}
	if countRows(t, pool, "bills") != 0 {
		t.Fatalf("bills = %d", countRows(t, pool, "bills"))
	}

	unit, err := repo.GetFeeUnit(ctx)
	if err != nil {
		t.Fatalf("fee unit: %v", err)
	}
	if unit.ApartmentPricePerM2 != 300000 || unit.ServiceFeePerM2 != 15000 {
		t.Fatalf("fee unit = %+v", unit)
	}
}
