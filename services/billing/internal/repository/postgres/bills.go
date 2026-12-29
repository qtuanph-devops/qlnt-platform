package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	domain "github.com/qtuanph-devops/qlnt-platform/services/billing/internal/domain"
	"github.com/qtuanph-devops/qlnt-platform/services/billing/internal/platform"
)

const billSelectColumns = `SELECT
	b.id,
	b.apartment_number,
	b.apartment_id,
	b.bill_type,
	b.amount::text,
	b.due_date,
	b.description,
	b.status,
	b.created_at,
	b.qr_code_url,
	b.transaction_id,
	b.last_check_time,
	b.payment_error,
	b.payment_reference_code,
	b.invoice_id`

// List returns bills matching the resolved filter ordered by ID.
func (r *Repository) List(ctx context.Context, filter domain.ResolvedFilter) ([]domain.Bill, error) {
	if filter.IsOR() && !filter.HasConditions() {
		return make([]domain.Bill, 0), nil
	}
	if !filter.IsOR() && filter.FloorRequested && len(filter.FloorApartmentNumbers) == 0 {
		return make([]domain.Bill, 0), nil
	}

	query, args := buildListQuery(filter)
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query bills: %w", err)
	}
	defer rows.Close()
	return scanBills(rows)
}

func buildListQuery(filter domain.ResolvedFilter) (string, []any) {
	args := make([]any, 0, 9)
	conditions := make([]string, 0, 9)

	add := func(value any, format string) {
		args = append(args, value)
		conditions = append(conditions, fmt.Sprintf(format, len(args)))
	}

	if filter.ApartmentNumber != "" {
		add("%"+filter.ApartmentNumber+"%", "b.apartment_number ILIKE $%d")
	}
	if filter.Description != "" {
		add("%"+filter.Description+"%", "b.description ILIKE $%d")
	}
	if filter.MinAmount != nil {
		add(filter.MinAmount.String(), "b.amount >= $%d::numeric")
	}
	if filter.MaxAmount != nil {
		add(filter.MaxAmount.String(), "b.amount <= $%d::numeric")
	}
	if len(filter.BillTypes) > 0 {
		add(filter.BillTypes, "b.bill_type = ANY($%d::text[])")
	}
	if filter.FromDueDate != nil {
		add(*filter.FromDueDate, "b.due_date >= $%d")
	}
	if filter.ToDueDate != nil {
		add(*filter.ToDueDate, "b.due_date <= $%d")
	}
	if len(filter.Statuses) > 0 {
		add(filter.Statuses, "b.status = ANY($%d::text[])")
	}
	if filter.FloorRequested && len(filter.FloorApartmentNumbers) > 0 {
		add(filter.FloorApartmentNumbers, "b.apartment_number = ANY($%d::text[])")
	}

	query := billSelectColumns + "\nFROM bills b"
	if len(conditions) > 0 {
		separator := " AND "
		if filter.IsOR() {
			separator = " OR "
		}
		query += "\nWHERE " + strings.Join(conditions, separator)
	}
	query += "\nORDER BY b.id"
	return query, args
}

// ListAll returns every bill ordered by ID.
func (r *Repository) ListAll(ctx context.Context) ([]domain.Bill, error) {
	rows, err := r.pool.Query(ctx, billSelectColumns+"\nFROM bills b\nORDER BY b.id")
	if err != nil {
		return nil, fmt.Errorf("query all bills: %w", err)
	}
	defer rows.Close()
	return scanBills(rows)
}

// GetByID returns one bill or ErrNotFound.
func (r *Repository) GetByID(ctx context.Context, id int64) (*domain.Bill, error) {
	bill, err := scanBill(r.pool.QueryRow(ctx, billSelectColumns+"\nFROM bills b\nWHERE b.id = $1", id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get bill: %w", err)
	}
	return bill, nil
}

// Create inserts a bill, sets its reference/QR and emits bill.created.
func (r *Repository) Create(ctx context.Context, input domain.CreateBillInput) (*domain.Bill, error) {
	var bill *domain.Bill
	err := r.withTx(ctx, func(tx pgx.Tx) error {
		created, err := r.createBillTx(ctx, tx, input, time.Now().UTC())
		if err != nil {
			return err
		}
		bill = created
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("create bill: %w", err)
	}
	return bill, nil
}

// createBillTx inserts one bill, generates the reference code, updates the QR
// URL and emits bill.created. The caller owns the transaction.
func (r *Repository) createBillTx(ctx context.Context, tx pgx.Tx, input domain.CreateBillInput, now time.Time) (*domain.Bill, error) {
	var id int64
	var createdAt time.Time
	err := tx.QueryRow(ctx, `INSERT INTO bills (
		apartment_number,
		apartment_id,
		bill_type,
		amount,
		due_date,
		description,
		status,
		created_at
	) VALUES ($1, $2, $3, $4::numeric, $5, $6, 'UNPAID', now())
	RETURNING id, created_at`,
		input.ApartmentNumber,
		input.ApartmentID,
		string(input.BillType),
		input.Amount.String(),
		input.DueDate,
		input.Description,
	).Scan(&id, &createdAt)
	if err != nil {
		return nil, fmt.Errorf("insert bill: %w", err)
	}

	referenceCode := fmt.Sprintf("RF%d%s", id, now.UTC().Format("20060102150405"))
	if _, err := tx.Exec(ctx, `UPDATE bills
SET payment_reference_code = $2,
    qr_code_url = $3,
    version = version + 1
WHERE id = $1`, id, referenceCode, r.qrBaseURL); err != nil {
		return nil, fmt.Errorf("update bill payment reference: %w", err)
	}

	bill, err := getBillTx(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if err := insertOutboxTx(ctx, tx, "bill", id, "bill.created", billPayload(*bill)); err != nil {
		return nil, err
	}
	return bill, nil
}

// Update changes the editable fields and returns the updated bill. PAID bills
// and bills with a successful payment are immutable so the ledger cannot
// diverge from the bill.
func (r *Repository) Update(ctx context.Context, id int64, input domain.UpdateBillInput) (*domain.Bill, error) {
	var bill *domain.Bill
	err := r.withTx(ctx, func(tx pgx.Tx) error {
		status, err := lockBillStatusTx(ctx, tx, id)
		if err != nil {
			return err
		}
		hasPayment, err := billHasSuccessfulPaymentTx(ctx, tx, id)
		if err != nil {
			return err
		}
		if status == domain.StatusPaid || hasPayment {
			return domain.ErrPaidBillImmutable
		}

		if _, err := tx.Exec(ctx, `UPDATE bills
SET apartment_number = $2,
    apartment_id = $3,
    bill_type = $4,
    amount = $5::numeric,
    due_date = $6,
    description = $7,
    version = version + 1
WHERE id = $1`,
			id,
			input.ApartmentNumber,
			input.ApartmentID,
			string(input.BillType),
			input.Amount.String(),
			input.DueDate,
			input.Description,
		); err != nil {
			return fmt.Errorf("update bill: %w", err)
		}
		updated, err := getBillTx(ctx, tx, id)
		if err != nil {
			return err
		}
		bill = updated
		return insertOutboxTx(ctx, tx, "bill", id, "bill.updated", billPayload(*updated))
	})
	if err != nil {
		return nil, fmt.Errorf("update bill: %w", err)
	}
	return bill, nil
}

// Delete removes an unpaid bill if present. It is idempotent and rejects paid
// bills or bills with payment ledger rows to preserve financial history.
func (r *Repository) Delete(ctx context.Context, id int64) error {
	err := r.withTx(ctx, func(tx pgx.Tx) error {
		status, err := lockBillStatusTx(ctx, tx, id)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return nil
			}
			return err
		}
		hasPayments, err := billHasPaymentsTx(ctx, tx, id)
		if err != nil {
			return err
		}
		if hasPayments {
			return domain.ErrHasPayments
		}
		if status == domain.StatusPaid {
			return domain.ErrPaidBillCannotDelete
		}

		var deletedID int64
		if err := tx.QueryRow(ctx, `DELETE FROM bills WHERE id = $1 RETURNING id`, id).Scan(&deletedID); err != nil {
			return fmt.Errorf("delete bill: %w", err)
		}
		return insertOutboxTx(ctx, tx, "bill", deletedID, "bill.deleted", map[string]any{
			"billId": deletedID,
		})
	})
	if err != nil {
		return fmt.Errorf("delete bill: %w", err)
	}
	return nil
}

// MarkPaid sets status=PAID without payment metadata (core mark-paid behavior).
func (r *Repository) MarkPaid(ctx context.Context, id int64) (*domain.Bill, error) {
	var bill *domain.Bill
	err := r.withTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE bills
SET status = 'PAID', version = version + 1
WHERE id = $1`, id)
		if err != nil {
			return fmt.Errorf("mark bill paid: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrNotFound
		}
		updated, err := getBillTx(ctx, tx, id)
		if err != nil {
			return err
		}
		bill = updated
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("mark bill paid: %w", err)
	}
	return bill, nil
}

// ConfirmPayment records a MANUAL payment and sets PAID/lastCheckTime.
func (r *Repository) ConfirmPayment(ctx context.Context, input domain.ManualPaymentInput) (*domain.Bill, error) {
	var bill *domain.Bill
	err := r.withTx(ctx, func(tx pgx.Tx) error {
		if input.RequestID != "" {
			if err := lockRequestTx(ctx, tx, input.RequestID); err != nil {
				return err
			}
			existing, err := findRequestBillTx(ctx, tx, input.RequestID, input.BillID)
			if err != nil {
				return err
			}
			if existing != nil {
				bill = existing
				return nil
			}
		}

		currentStatus, err := lockBillStatusTx(ctx, tx, input.BillID)
		if err != nil {
			return err
		}
		if currentStatus == domain.StatusPaid {
			return domain.ErrAlreadyPaid
		}
		hasPayment, err := billHasSuccessfulPaymentTx(ctx, tx, input.BillID)
		if err != nil {
			return err
		}
		if hasPayment {
			return domain.ErrAlreadyPaid
		}

		if _, err := tx.Exec(ctx, `UPDATE bills
SET status = 'PAID',
    last_check_time = now(),
    payment_error = NULL,
    version = version + 1
WHERE id = $1`, input.BillID); err != nil {
			return fmt.Errorf("confirm bill payment: %w", err)
		}

		current, err := getBillTx(ctx, tx, input.BillID)
		if err != nil {
			return err
		}
		payload := map[string]any{
			"confirmedBy": input.ConfirmedBy,
			"paidAt":      formatNullableDateTime(current.LastCheckTime),
		}
		if _, err := tx.Exec(ctx, `INSERT INTO payments (
			bill_id, provider, amount, status, paid_at, confirmed_by, raw_payload
		) VALUES ($1, 'MANUAL', $2::numeric, 'SUCCEEDED', now(), $3, $4::jsonb)`,
			current.ID,
			current.Amount.String(),
			input.ConfirmedBy,
			mustJSON(payload),
		); err != nil {
			return fmt.Errorf("insert manual payment: %w", err)
		}

		if input.RequestID != "" {
			if err := saveRequestTx(ctx, tx, input.RequestID, "manual-payment", &current.ID, map[string]any{
				"billId": current.ID,
			}); err != nil {
				return err
			}
		}

		if err := insertOutboxTx(ctx, tx, "bill", current.ID, "bill.paid", mergePayload(billPayload(*current), payload)); err != nil {
			return err
		}
		bill = current
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("confirm payment: %w", err)
	}
	return bill, nil
}

// ListByApartment returns bills of one apartment ordered by ID.
func (r *Repository) ListByApartment(ctx context.Context, apartmentNumber string, statuses []string) ([]domain.Bill, error) {
	query := billSelectColumns + "\nFROM bills b\nWHERE b.apartment_number = $1"
	args := []any{apartmentNumber}
	if len(statuses) > 0 {
		query += "\nAND b.status = ANY($2::text[])"
		args = append(args, statuses)
	}
	query += "\nORDER BY b.id"
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query bills by apartment: %w", err)
	}
	defer rows.Close()
	return scanBills(rows)
}

// ListByReference returns bills sharing a payment reference code.
func (r *Repository) ListByReference(ctx context.Context, referenceCode string) ([]domain.Bill, error) {
	rows, err := r.pool.Query(ctx, billSelectColumns+"\nFROM bills b\nWHERE b.payment_reference_code = $1\nORDER BY b.id", referenceCode)
	if err != nil {
		return nil, fmt.Errorf("query bills by reference: %w", err)
	}
	defer rows.Close()
	return scanBills(rows)
}

func getBillTx(ctx context.Context, tx pgx.Tx, id int64) (*domain.Bill, error) {
	bill, err := scanBill(tx.QueryRow(ctx, billSelectColumns+"\nFROM bills b\nWHERE b.id = $1", id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get bill in transaction: %w", err)
	}
	return bill, nil
}

func scanBill(row pgx.Row) (*domain.Bill, error) {
	var (
		bill          domain.Bill
		amount        string
		billType      string
		status        string
		apartmentID   *int64
		dueDate       *time.Time
		description   *string
		createdAt     time.Time
		qrCodeURL     *string
		transactionID *string
		lastCheckTime *time.Time
		paymentError  *string
		referenceCode *string
		invoiceID     *int64
	)
	if err := row.Scan(
		&bill.ID,
		&bill.ApartmentNumber,
		&apartmentID,
		&billType,
		&amount,
		&dueDate,
		&description,
		&status,
		&createdAt,
		&qrCodeURL,
		&transactionID,
		&lastCheckTime,
		&paymentError,
		&referenceCode,
		&invoiceID,
	); err != nil {
		return nil, err
	}

	parsedAmount, err := decimal.NewFromString(amount)
	if err != nil {
		return nil, fmt.Errorf("parse bill amount %q: %w", amount, err)
	}

	bill.ApartmentID = apartmentID
	bill.BillType = domain.BillType(billType)
	bill.Amount = parsedAmount
	bill.DueDate = dueDate
	bill.Description = description
	bill.Status = domain.BillStatus(status)
	bill.CreatedAt = createdAt
	bill.QRCodeURL = qrCodeURL
	bill.TransactionID = transactionID
	bill.LastCheckTime = lastCheckTime
	bill.PaymentError = paymentError
	bill.PaymentReferenceCode = referenceCode
	bill.InvoiceID = invoiceID
	return &bill, nil
}

func scanBills(rows pgx.Rows) ([]domain.Bill, error) {
	bills := make([]domain.Bill, 0)
	for rows.Next() {
		bill, err := scanBill(rows)
		if err != nil {
			return nil, fmt.Errorf("scan bill: %w", err)
		}
		bills = append(bills, *bill)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate bills: %w", err)
	}
	return bills, nil
}

func lockRequestTx(ctx context.Context, tx pgx.Tx, requestID string) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, requestID); err != nil {
		return fmt.Errorf("lock billing request: %w", err)
	}
	return nil
}

const (
	requestTypeFirstOccupancy = "first-occupancy"
	requestTypeManualPayment  = "manual-payment"
)

type billingRequestRow struct {
	RequestType string
	BillID      *int64
	Response    []byte
}

func loadBillingRequestTx(ctx context.Context, tx pgx.Tx, requestID string) (*billingRequestRow, error) {
	var row billingRequestRow
	err := tx.QueryRow(ctx,
		`SELECT request_type, bill_id, response FROM billing_requests WHERE request_id = $1`,
		requestID,
	).Scan(&row.RequestType, &row.BillID, &row.Response)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("check billing request: %w", err)
	}
	if len(row.Response) == 0 {
		return nil, fmt.Errorf("%w: request %q has an empty response", domain.ErrCorruptBillingRequest, requestID)
	}
	return &row, nil
}

func loadBillingRequestForTypeTx(
	ctx context.Context,
	tx pgx.Tx,
	requestID, requestType string,
) (*billingRequestRow, error) {
	row, err := loadBillingRequestTx(ctx, tx, requestID)
	if err != nil || row == nil {
		return row, err
	}
	if row.RequestType != requestType {
		return nil, fmt.Errorf("%w: request %q is %q, not %q",
			domain.ErrRequestTypeMismatch, requestID, row.RequestType, requestType)
	}
	return row, nil
}

func findRequestBillTx(ctx context.Context, tx pgx.Tx, requestID string, billID int64) (*domain.Bill, error) {
	row, err := loadBillingRequestForTypeTx(ctx, tx, requestID, requestTypeManualPayment)
	if err != nil || row == nil {
		return nil, err
	}
	if row.BillID != nil && *row.BillID != billID {
		return nil, fmt.Errorf("%w: request %q settled bill %d, not %d",
			domain.ErrRequestBillMismatch, requestID, *row.BillID, billID)
	}

	var response struct {
		BillID int64 `json:"billId"`
	}
	if err := json.Unmarshal(row.Response, &response); err != nil {
		return nil, fmt.Errorf("%w: decode manual-payment response for %q: %v",
			domain.ErrCorruptBillingRequest, requestID, err)
	}
	if response.BillID <= 0 {
		return nil, fmt.Errorf("%w: manual-payment response for %q has no billId",
			domain.ErrCorruptBillingRequest, requestID)
	}
	if row.BillID != nil && *row.BillID != response.BillID {
		return nil, fmt.Errorf("%w: manual-payment response for %q disagrees with billing_requests.bill_id",
			domain.ErrCorruptBillingRequest, requestID)
	}
	if response.BillID != billID {
		return nil, fmt.Errorf("%w: request %q settled bill %d, not %d",
			domain.ErrRequestBillMismatch, requestID, response.BillID, billID)
	}
	return getBillTx(ctx, tx, response.BillID)
}

func saveRequestTx(
	ctx context.Context,
	tx pgx.Tx,
	requestID, requestType string,
	billID *int64,
	response any,
) error {
	raw, err := json.Marshal(response)
	if err != nil {
		return fmt.Errorf("marshal billing request response: %w", err)
	}

	var insertedType string
	err = tx.QueryRow(ctx, `INSERT INTO billing_requests (request_id, request_type, bill_id, response)
VALUES ($1, $2, $3, $4::jsonb)
ON CONFLICT (request_id) DO NOTHING
RETURNING request_type`, requestID, requestType, billID, string(raw)).Scan(&insertedType)
	if err == nil {
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("save billing request: %w", err)
	}

	row, err := loadBillingRequestTx(ctx, tx, requestID)
	if err != nil {
		return err
	}
	if row == nil {
		return fmt.Errorf("save billing request %q: conflict but no existing row", requestID)
	}
	if row.RequestType != requestType {
		return fmt.Errorf("%w: request %q is %q, not %q",
			domain.ErrRequestTypeMismatch, requestID, row.RequestType, requestType)
	}
	if billID != nil && row.BillID != nil && *row.BillID != *billID {
		return fmt.Errorf("%w: request %q settled bill %d, not %d",
			domain.ErrRequestBillMismatch, requestID, *row.BillID, *billID)
	}
	return nil
}

func insertOutboxTx(ctx context.Context, tx pgx.Tx, aggregateType string, aggregateID int64, eventType string, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal outbox payload: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO outbox_events
(aggregate_type, aggregate_id, event_type, payload)
VALUES ($1, $2, $3, $4::jsonb)`, aggregateType, aggregateID, eventType, string(raw)); err != nil {
		return fmt.Errorf("insert outbox event: %w", err)
	}
	return nil
}

func billPayload(bill domain.Bill) map[string]any {
	return map[string]any{
		"billId":          bill.ID,
		"apartmentNumber": bill.ApartmentNumber,
		"billType":        bill.BillType,
		"amount":          bill.Amount,
		"dueDate":         formatNullableDate(bill.DueDate),
		"description":     bill.Description,
		"status":          bill.Status,
		"createdAt":       platform.FormatDateTime(bill.CreatedAt),
	}
}

func mergePayload(base, extra map[string]any) map[string]any {
	merged := make(map[string]any, len(base)+len(extra))
	for key, value := range base {
		merged[key] = value
	}
	for key, value := range extra {
		merged[key] = value
	}
	return merged
}

func mustJSON(value any) string {
	raw, _ := json.Marshal(value)
	return string(raw)
}

func formatNullableDate(value *time.Time) any {
	if value == nil {
		return nil
	}
	return platform.FormatDate(*value)
}

func formatNullableDateTime(value *time.Time) any {
	if value == nil {
		return nil
	}
	return platform.FormatDateTime(*value)
}
