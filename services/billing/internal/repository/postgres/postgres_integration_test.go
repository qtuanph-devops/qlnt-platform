package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	domain "github.com/qtuanph-devops/qlnt-platform/services/billing/internal/domain"
	"github.com/qtuanph-devops/qlnt-platform/services/billing/internal/platform"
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

func TestCreateBatchAndUpdateStatusBatch(t *testing.T) {
	repo, pool := testRepository(t)
	ctx := context.Background()
	dueDate := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	description := "batch"

	bills, err := repo.CreateBatch(ctx, []domain.CreateBillInput{
		{ApartmentNumber: "A0001", BillType: domain.TypeWater, Amount: decimal.NewFromInt(15000), DueDate: &dueDate, Description: &description},
		{ApartmentNumber: "A0002", BillType: domain.TypeWater, Amount: decimal.NewFromInt(30000), DueDate: &dueDate, Description: &description},
	})
	if err != nil {
		t.Fatalf("create batch: %v", err)
	}
	if len(bills) != 2 || bills[0].ID != 1 || bills[1].ID != 2 {
		t.Fatalf("bills = %+v", bills)
	}
	if countRows(t, pool, "outbox_events") != 2 {
		t.Fatalf("outbox = %d, want 2", countRows(t, pool, "outbox_events"))
	}

	updated, err := repo.UpdateStatusBatch(ctx, []int64{1, 2, 999}, domain.StatusPaid, "admin")
	if err != nil {
		t.Fatalf("update status batch: %v", err)
	}
	if updated != 2 {
		t.Fatalf("updated = %d, want 2", updated)
	}
	if countRows(t, pool, "outbox_events") != 4 {
		t.Fatalf("outbox after update = %d, want 4", countRows(t, pool, "outbox_events"))
	}

	repeat, err := repo.UpdateStatusBatch(ctx, []int64{1, 2}, domain.StatusPaid, "admin")
	if err != nil {
		t.Fatalf("repeat update status: %v", err)
	}
	if repeat != 0 || countRows(t, pool, "outbox_events") != 4 {
		t.Fatalf("repeat updated=%d outbox=%d", repeat, countRows(t, pool, "outbox_events"))
	}
}

func TestOutboxPendingAndAck(t *testing.T) {
	repo, _ := testRepository(t)
	ctx := context.Background()
	dueDate := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	description := "outbox"
	for _, number := range []string{"A0001", "A0002"} {
		if _, err := repo.Create(ctx, domain.CreateBillInput{
			ApartmentNumber: number,
			BillType:        domain.TypeOther,
			Amount:          decimal.NewFromInt(1000),
			DueDate:         &dueDate,
			Description:     &description,
		}); err != nil {
			t.Fatalf("create bill: %v", err)
		}
	}

	events, err := repo.PendingOutbox(ctx, 1)
	if err != nil {
		t.Fatalf("pending outbox: %v", err)
	}
	if len(events) != 1 || events[0].ID != 1 || events[0].Type != "bill.created" || len(events[0].Payload) == 0 {
		t.Fatalf("events = %+v", events)
	}

	if err := repo.AckOutbox(ctx, 1); err != nil {
		t.Fatalf("ack outbox: %v", err)
	}
	if err := repo.AckOutbox(ctx, 1); err != nil {
		t.Fatalf("repeat ack outbox: %v", err)
	}
	events, err = repo.PendingOutbox(ctx, 10)
	if err != nil {
		t.Fatalf("pending after ack: %v", err)
	}
	if len(events) != 1 || events[0].ID != 2 {
		t.Fatalf("events after ack = %+v", events)
	}
	if err := repo.AckOutbox(ctx, 999); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing ack err = %v, want ErrNotFound", err)
	}
}

func TestUpdateFeeUnit(t *testing.T) {
	repo, _ := testRepository(t)
	ctx := context.Background()

	unit := domain.DefaultFeeUnit()
	unit.WaterFeePerM3 = 20000
	unit.ElectricityFeePerKWh = 4200
	updated, err := repo.UpdateFeeUnit(ctx, unit)
	if err != nil {
		t.Fatalf("update fee unit: %v", err)
	}
	if updated.ID != 1 || updated.WaterFeePerM3 != 20000 || updated.ElectricityFeePerKWh != 4200 {
		t.Fatalf("updated = %+v", updated)
	}

	stored, err := repo.GetFeeUnit(ctx)
	if err != nil {
		t.Fatalf("get fee unit: %v", err)
	}
	if stored.WaterFeePerM3 != 20000 || stored.ApartmentPricePerM2 != 300000 {
		t.Fatalf("stored = %+v", stored)
	}
}

func TestDeleteRejectsBillWithPayments(t *testing.T) {
	repo, pool := testRepository(t)
	ctx := context.Background()
	dueDate := platform.DateOnly(time.Now().UTC()).AddDate(0, 0, 10)
	description := "delete guard"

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
	if _, err := repo.ConfirmPayment(ctx, domain.ManualPaymentInput{
		BillID:      bill.ID,
		RequestID:   "delete-guard-payment",
		ConfirmedBy: "admin",
	}); err != nil {
		t.Fatalf("confirm payment: %v", err)
	}
	paymentsBefore := countRows(t, pool, "payments")

	if err := repo.Delete(ctx, bill.ID); !errors.Is(err, domain.ErrHasPayments) {
		t.Fatalf("delete err = %v, want ErrHasPayments", err)
	}
	if countRows(t, pool, "payments") != paymentsBefore {
		t.Fatalf("payments = %d, want %d", countRows(t, pool, "payments"), paymentsBefore)
	}
	if countRows(t, pool, "bills") != 1 {
		t.Fatal("bill was deleted despite payments")
	}

	unpaid, err := repo.Create(ctx, domain.CreateBillInput{
		ApartmentNumber: "A0002",
		BillType:        domain.TypeOther,
		Amount:          decimal.NewFromInt(1000),
		DueDate:         &dueDate,
		Description:     &description,
	})
	if err != nil {
		t.Fatalf("create unpaid bill: %v", err)
	}
	if err := repo.Delete(ctx, unpaid.ID); err != nil {
		t.Fatalf("delete unpaid bill: %v", err)
	}
	if countRows(t, pool, "bills") != 1 {
		t.Fatalf("bills = %d, want 1", countRows(t, pool, "bills"))
	}
}

func TestDeleteRejectsPaidBillWithoutPaymentLedger(t *testing.T) {
	repo, pool := testRepository(t)
	ctx := context.Background()
	dueDate := platform.DateOnly(time.Now().UTC()).AddDate(0, 0, 10)
	description := "paid legacy bill"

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
	if _, err := repo.MarkPaid(ctx, bill.ID); err != nil {
		t.Fatalf("mark bill paid: %v", err)
	}
	if countRows(t, pool, "payments") != 0 {
		t.Fatal("mark-paid unexpectedly created a payment ledger row")
	}

	if err := repo.Delete(ctx, bill.ID); !errors.Is(err, domain.ErrPaidBillCannotDelete) {
		t.Fatalf("delete err = %v, want ErrPaidBillCannotDelete", err)
	}
	if countRows(t, pool, "bills") != 1 {
		t.Fatalf("bills = %d, want 1", countRows(t, pool, "bills"))
	}
}

func TestBillingRequestIdempotencyScopes(t *testing.T) {
	repo, pool := testRepository(t)
	ctx := context.Background()
	today := platform.DateOnly(time.Now().UTC())
	dueDate := today.AddDate(0, 0, 10)
	description := "idempotency"

	// Cross-type reuse: a first-occupancy requestId cannot be replayed as a
	// manual payment.
	area := decimal.NewFromInt(20)
	status := "RENT"
	first, err := repo.FirstOccupancy(ctx, domain.FirstOccupancyInput{
		RequestID: "reused-across-types",
		Apartment: domain.ApartmentSnapshot{
			ID:              1,
			ApartmentNumber: "A0001",
			Area:            &area,
			Status:          &status,
		},
		FeeUnit:    domain.DefaultFeeUnit(),
		OccurredAt: today,
		QRBaseURL:  "https://qr.randompay.vn/",
	})
	if err != nil {
		t.Fatalf("first occupancy: %v", err)
	}
	if len(first.Bills) == 0 {
		t.Fatal("first occupancy created no bills")
	}
	_, err = repo.ConfirmPayment(ctx, domain.ManualPaymentInput{
		BillID:      first.Bills[0].ID,
		RequestID:   "reused-across-types",
		ConfirmedBy: "admin",
	})
	if !errors.Is(err, domain.ErrRequestTypeMismatch) {
		t.Fatalf("cross-type err = %v, want ErrRequestTypeMismatch", err)
	}
	if countRows(t, pool, "payments") != 0 {
		t.Fatal("cross-type request created a payment")
	}

	// Cross-bill reuse: one payment requestId cannot settle a second bill.
	firstBill, err := repo.Create(ctx, domain.CreateBillInput{
		ApartmentNumber: "A0002",
		BillType:        domain.TypeOther,
		Amount:          decimal.NewFromInt(1000),
		DueDate:         &dueDate,
		Description:     &description,
	})
	if err != nil {
		t.Fatalf("create first payment bill: %v", err)
	}
	secondBill, err := repo.Create(ctx, domain.CreateBillInput{
		ApartmentNumber: "A0003",
		BillType:        domain.TypeOther,
		Amount:          decimal.NewFromInt(2000),
		DueDate:         &dueDate,
		Description:     &description,
	})
	if err != nil {
		t.Fatalf("create second payment bill: %v", err)
	}
	if _, err := repo.ConfirmPayment(ctx, domain.ManualPaymentInput{
		BillID:      firstBill.ID,
		RequestID:   "reused-across-bills",
		ConfirmedBy: "admin",
	}); err != nil {
		t.Fatalf("first payment: %v", err)
	}
	_, err = repo.ConfirmPayment(ctx, domain.ManualPaymentInput{
		BillID:      secondBill.ID,
		RequestID:   "reused-across-bills",
		ConfirmedBy: "admin",
	})
	if !errors.Is(err, domain.ErrRequestBillMismatch) {
		t.Fatalf("cross-bill err = %v, want ErrRequestBillMismatch", err)
	}
	if countRows(t, pool, "payments") != 1 {
		t.Fatalf("payments = %d, want 1", countRows(t, pool, "payments"))
	}

	// Corrupt stored response: fail closed instead of treating it as absent.
	if _, err := pool.Exec(ctx, `INSERT INTO billing_requests
		(request_id, request_type, bill_id, response)
		VALUES ('corrupt-payment', 'manual-payment', $1, '{}'::jsonb)`, secondBill.ID); err != nil {
		t.Fatalf("insert corrupt request: %v", err)
	}
	_, err = repo.ConfirmPayment(ctx, domain.ManualPaymentInput{
		BillID:      secondBill.ID,
		RequestID:   "corrupt-payment",
		ConfirmedBy: "admin",
	})
	if !errors.Is(err, domain.ErrCorruptBillingRequest) {
		t.Fatalf("corrupt payment err = %v, want ErrCorruptBillingRequest", err)
	}

	if _, err := pool.Exec(ctx, `INSERT INTO billing_requests
		(request_id, request_type, response)
		VALUES ('corrupt-first-occupancy', 'first-occupancy', '{}'::jsonb)`); err != nil {
		t.Fatalf("insert corrupt first-occupancy request: %v", err)
	}
	_, err = repo.FirstOccupancy(ctx, domain.FirstOccupancyInput{
		RequestID: "corrupt-first-occupancy",
		Apartment: domain.ApartmentSnapshot{
			ID:              1,
			ApartmentNumber: "A0001",
			Area:            &area,
			Status:          &status,
		},
		FeeUnit:    domain.DefaultFeeUnit(),
		OccurredAt: today,
		QRBaseURL:  "https://qr.randompay.vn/",
	})
	if !errors.Is(err, domain.ErrCorruptBillingRequest) {
		t.Fatalf("corrupt first-occupancy err = %v, want ErrCorruptBillingRequest", err)
	}
}

func TestPaidBillIntegrityAndBatchLedger(t *testing.T) {
	repo, pool := testRepository(t)
	ctx := context.Background()
	dueDate := platform.DateOnly(time.Now().UTC()).AddDate(0, 0, 10)
	description := "paid integrity"

	first, err := repo.Create(ctx, domain.CreateBillInput{
		ApartmentNumber: "A0001",
		BillType:        domain.TypeOther,
		Amount:          decimal.NewFromInt(1000),
		DueDate:         &dueDate,
		Description:     &description,
	})
	if err != nil {
		t.Fatalf("create first: %v", err)
	}
	second, err := repo.Create(ctx, domain.CreateBillInput{
		ApartmentNumber: "A0002",
		BillType:        domain.TypeOther,
		Amount:          decimal.NewFromInt(2000),
		DueDate:         &dueDate,
		Description:     &description,
	})
	if err != nil {
		t.Fatalf("create second: %v", err)
	}

	updated, err := repo.UpdateStatusBatch(ctx, []int64{first.ID, second.ID}, domain.StatusPaid, "admin")
	if err != nil {
		t.Fatalf("batch paid: %v", err)
	}
	if updated != 2 {
		t.Fatalf("updated = %d, want 2", updated)
	}
	if countRows(t, pool, "payments") != 2 {
		t.Fatalf("payments = %d, want 2", countRows(t, pool, "payments"))
	}
	var confirmedBy string
	if err := pool.QueryRow(ctx,
		`SELECT confirmed_by FROM payments WHERE bill_id = $1`, first.ID,
	).Scan(&confirmedBy); err != nil {
		t.Fatalf("query payment: %v", err)
	}
	if confirmedBy != "admin" {
		t.Fatalf("confirmed_by = %q", confirmedBy)
	}

	repeat, err := repo.UpdateStatusBatch(ctx, []int64{first.ID, second.ID}, domain.StatusPaid, "admin")
	if err != nil {
		t.Fatalf("repeat batch paid: %v", err)
	}
	if repeat != 0 || countRows(t, pool, "payments") != 2 {
		t.Fatalf("repeat updated=%d payments=%d", repeat, countRows(t, pool, "payments"))
	}

	_, err = repo.Update(ctx, first.ID, domain.UpdateBillInput{
		ApartmentNumber: "A0001",
		BillType:        domain.TypeOther,
		Amount:          decimal.NewFromInt(9999),
		DueDate:         &dueDate,
		Description:     &description,
	})
	if !errors.Is(err, domain.ErrPaidBillImmutable) {
		t.Fatalf("edit paid err = %v, want ErrPaidBillImmutable", err)
	}

	reverted, err := repo.UpdateStatusBatch(ctx, []int64{first.ID}, domain.StatusUnpaid, "admin")
	if !errors.Is(err, domain.ErrPaidBillImmutable) || reverted != 0 {
		t.Fatalf("revert paid = %d, err=%v", reverted, err)
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM bills WHERE id = $1`, first.ID).Scan(&status); err != nil {
		t.Fatalf("query status: %v", err)
	}
	if status != string(domain.StatusPaid) {
		t.Fatalf("status after rejected revert = %q", status)
	}
	if countRows(t, pool, "payments") != 2 {
		t.Fatalf("payments after rejected revert = %d", countRows(t, pool, "payments"))
	}

	third, err := repo.Create(ctx, domain.CreateBillInput{
		ApartmentNumber: "A0003",
		BillType:        domain.TypeOther,
		Amount:          decimal.NewFromInt(3000),
		DueDate:         &dueDate,
		Description:     &description,
	})
	if err != nil {
		t.Fatalf("create third: %v", err)
	}
	if _, err := repo.ConfirmPayment(ctx, domain.ManualPaymentInput{
		BillID:      third.ID,
		RequestID:   "confirm-once",
		ConfirmedBy: "admin",
	}); err != nil {
		t.Fatalf("confirm payment: %v", err)
	}
	paymentsAfterConfirm := countRows(t, pool, "payments")
	replay, err := repo.ConfirmPayment(ctx, domain.ManualPaymentInput{
		BillID:      third.ID,
		RequestID:   "confirm-once",
		ConfirmedBy: "admin",
	})
	if err != nil {
		t.Fatalf("replay confirm: %v", err)
	}
	if replay.ID != third.ID || countRows(t, pool, "payments") != paymentsAfterConfirm {
		t.Fatalf("replay created a duplicate payment")
	}
	if _, err := repo.ConfirmPayment(ctx, domain.ManualPaymentInput{
		BillID:      third.ID,
		RequestID:   "confirm-twice",
		ConfirmedBy: "admin",
	}); !errors.Is(err, domain.ErrAlreadyPaid) {
		t.Fatalf("second confirm err = %v, want ErrAlreadyPaid", err)
	}
}

func TestRemindDueSoonBillsSelectionAndIdempotency(t *testing.T) {
	repo, pool := testRepository(t)
	ctx := context.Background()
	today := platform.DateOnly(time.Now().UTC())
	dueSoon := today.AddDate(0, 0, 5)
	description := "reminder"

	createBill := func(number string, dueDate time.Time) domain.Bill {
		t.Helper()
		bill, err := repo.Create(ctx, domain.CreateBillInput{
			ApartmentNumber: number,
			BillType:        domain.TypeWater,
			Amount:          decimal.NewFromInt(15000),
			DueDate:         &dueDate,
			Description:     &description,
		})
		if err != nil {
			t.Fatalf("create bill %s: %v", number, err)
		}
		return *bill
	}

	eligible := createBill("A0001", dueSoon)
	eligibleOldReminder := createBill("A0002", dueSoon)
	sameDayReminder := createBill("A0003", dueSoon)
	paidBill := createBill("A0004", dueSoon)
	otherDueDate := createBill("A0005", dueSoon.AddDate(0, 0, 1))

	if _, err := pool.Exec(ctx, `UPDATE bills SET reminder_sent_on = $2::date WHERE id = $1`,
		eligibleOldReminder.ID, platform.FormatDate(today.AddDate(0, 0, -1))); err != nil {
		t.Fatalf("set old reminder: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE bills SET reminder_sent_on = $2::date WHERE id = $1`,
		sameDayReminder.ID, platform.FormatDate(today)); err != nil {
		t.Fatalf("set same-day reminder: %v", err)
	}
	if _, err := repo.MarkPaid(ctx, paidBill.ID); err != nil {
		t.Fatalf("mark paid: %v", err)
	}

	outboxBefore := countRows(t, pool, "outbox_events")
	emitted, err := repo.RemindDueSoonBills(ctx, today)
	if err != nil {
		t.Fatalf("remind due soon: %v", err)
	}
	if emitted != 2 {
		t.Fatalf("emitted = %d, want 2", emitted)
	}
	if got := countRows(t, pool, "outbox_events"); got != outboxBefore+2 {
		t.Fatalf("outbox = %d, want %d", got, outboxBefore+2)
	}

	rows, err := pool.Query(ctx, `SELECT aggregate_id, payload
FROM outbox_events
WHERE event_type = 'bill.due-soon'
ORDER BY id`)
	if err != nil {
		t.Fatalf("query due-soon events: %v", err)
	}
	defer rows.Close()

	reminded := make(map[int64]bool)
	for rows.Next() {
		var (
			billID  int64
			raw     []byte
			payload struct {
				BillID      int64  `json:"billId"`
				DueSoonDate string `json:"dueSoonDate"`
				Status      string `json:"status"`
			}
		)
		if err := rows.Scan(&billID, &raw); err != nil {
			t.Fatalf("scan event: %v", err)
		}
		if err := json.Unmarshal(raw, &payload); err != nil {
			t.Fatalf("decode event payload: %v", err)
		}
		if payload.BillID != billID || payload.DueSoonDate != platform.FormatDate(dueSoon) || payload.Status != "UNPAID" {
			t.Fatalf("payload = %+v, billID=%d", payload, billID)
		}
		reminded[billID] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate events: %v", err)
	}
	if !reminded[eligible.ID] || !reminded[eligibleOldReminder.ID] || len(reminded) != 2 {
		t.Fatalf("reminded = %v", reminded)
	}
	rows.Close()

	assertReminderDate(t, pool, eligible.ID, platform.FormatDate(today))
	assertReminderDate(t, pool, eligibleOldReminder.ID, platform.FormatDate(today))
	assertReminderDate(t, pool, sameDayReminder.ID, platform.FormatDate(today))
	assertReminderDate(t, pool, paidBill.ID, "")
	assertReminderDate(t, pool, otherDueDate.ID, "")

	repeat, err := repo.RemindDueSoonBills(ctx, today)
	if err != nil {
		t.Fatalf("repeat remind due soon: %v", err)
	}
	if repeat != 0 {
		t.Fatalf("repeat emitted = %d, want 0", repeat)
	}
	if got := countRows(t, pool, "outbox_events"); got != outboxBefore+2 {
		t.Fatalf("outbox after repeat = %d, want %d", got, outboxBefore+2)
	}

	// A bill inserted after the first run but inside the five-day window is
	// picked up by the next run.
	lateDue := today.AddDate(0, 0, 2)
	late := createBill("A0006", lateDue)
	lateEmitted, err := repo.RemindDueSoonBills(ctx, today)
	if err != nil {
		t.Fatalf("late remind: %v", err)
	}
	if lateEmitted != 1 {
		t.Fatalf("late emitted = %d, want 1", lateEmitted)
	}
	var lateRaw []byte
	if err := pool.QueryRow(ctx,
		`SELECT payload FROM outbox_events WHERE event_type = 'bill.due-soon' AND aggregate_id = $1`,
		late.ID,
	).Scan(&lateRaw); err != nil {
		t.Fatalf("query late event: %v", err)
	}
	var latePayload struct {
		DueSoonDate string `json:"dueSoonDate"`
	}
	if err := json.Unmarshal(lateRaw, &latePayload); err != nil {
		t.Fatalf("decode late event: %v", err)
	}
	if latePayload.DueSoonDate != platform.FormatDate(lateDue) {
		t.Fatalf("late dueSoonDate = %q, want %q", latePayload.DueSoonDate, platform.FormatDate(lateDue))
	}
	assertReminderDate(t, pool, late.ID, platform.FormatDate(today))
}

func assertReminderDate(t *testing.T, pool *pgxpool.Pool, billID int64, want string) {
	t.Helper()
	var sent *time.Time
	if err := pool.QueryRow(context.Background(),
		`SELECT reminder_sent_on FROM bills WHERE id = $1`, billID).Scan(&sent); err != nil {
		t.Fatalf("query reminder date for bill %d: %v", billID, err)
	}
	if want == "" {
		if sent != nil {
			t.Fatalf("bill %d reminder date = %s, want NULL", billID, platform.FormatDate(*sent))
		}
		return
	}
	if sent == nil || platform.FormatDate(*sent) != want {
		t.Fatalf("bill %d reminder date = %v, want %s", billID, sent, want)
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
