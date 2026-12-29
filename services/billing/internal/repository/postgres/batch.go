package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	domain "github.com/qtuanph-devops/qlnt-platform/services/billing/internal/domain"
)

// CreateBatch inserts every bill and its bill.created event in one
// transaction. A failure rolls the whole batch back.
func (r *Repository) CreateBatch(ctx context.Context, inputs []domain.CreateBillInput) ([]domain.Bill, error) {
	if len(inputs) == 0 {
		return make([]domain.Bill, 0), nil
	}

	now := time.Now().UTC()
	bills := make([]domain.Bill, 0, len(inputs))
	err := r.withTx(ctx, func(tx pgx.Tx) error {
		for _, input := range inputs {
			created, err := r.createBillTx(ctx, tx, input, now)
			if err != nil {
				return err
			}
			bills = append(bills, *created)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("create bill batch: %w", err)
	}
	return bills, nil
}

// UpdateStatusBatch changes the status of every matching bill in one
// transaction. Bills already in the target status are left untouched, so only
// real changes produce a bill.updated event. A UNPAID -> PAID transition also
// records a successful MANUAL payment when the bill has none.
func (r *Repository) UpdateStatusBatch(
	ctx context.Context,
	ids []int64,
	status domain.BillStatus,
	confirmedBy string,
) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}

	updated := 0
	err := r.withTx(ctx, func(tx pgx.Tx) error {
		changes, err := lockBillIDsForStatusChange(ctx, tx, ids, status)
		if err != nil {
			return err
		}
		for _, change := range changes {
			if status == domain.StatusUnpaid && change.CurrentStatus == domain.StatusPaid {
				hasPayment, err := billHasSuccessfulPaymentTx(ctx, tx, change.ID)
				if err != nil {
					return err
				}
				if hasPayment {
					return domain.ErrPaidBillImmutable
				}
			}

			if _, err := tx.Exec(ctx, `UPDATE bills
SET status = $2::text,
    last_check_time = CASE WHEN $2::text = 'PAID' THEN now() ELSE NULL END,
    payment_error = CASE WHEN $2::text = 'PAID' THEN NULL ELSE payment_error END,
    version = version + 1
WHERE id = $1`, change.ID, string(status)); err != nil {
				return fmt.Errorf("update bill status: %w", err)
			}
			if status == domain.StatusPaid {
				if err := insertBatchPaymentTx(ctx, tx, change.ID, confirmedBy); err != nil {
					return err
				}
			}
			bill, err := getBillTx(ctx, tx, change.ID)
			if err != nil {
				return err
			}
			if err := insertOutboxTx(ctx, tx, "bill", change.ID, "bill.updated", billPayload(*bill)); err != nil {
				return err
			}
		}
		updated = len(changes)
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("update bill status batch: %w", err)
	}
	return updated, nil
}

type billStatusChange struct {
	ID            int64
	CurrentStatus domain.BillStatus
}

func lockBillIDsForStatusChange(
	ctx context.Context,
	tx pgx.Tx,
	ids []int64,
	status domain.BillStatus,
) ([]billStatusChange, error) {
	rows, err := tx.Query(ctx, `SELECT id, status
FROM bills
WHERE id = ANY($1::bigint[])
ORDER BY id
FOR UPDATE`, ids)
	if err != nil {
		return nil, fmt.Errorf("lock bills for status update: %w", err)
	}
	defer rows.Close()

	changed := make([]billStatusChange, 0, len(ids))
	for rows.Next() {
		var (
			id            int64
			currentStatus string
		)
		if err := rows.Scan(&id, &currentStatus); err != nil {
			return nil, fmt.Errorf("scan bill id: %w", err)
		}
		if currentStatus != string(status) {
			changed = append(changed, billStatusChange{
				ID:            id,
				CurrentStatus: domain.BillStatus(currentStatus),
			})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate bill ids: %w", err)
	}
	return changed, nil
}

// insertBatchPaymentTx records the ledger row for a batch UNPAID -> PAID
// transition unless a successful MANUAL payment already exists.
func insertBatchPaymentTx(ctx context.Context, tx pgx.Tx, billID int64, confirmedBy string) error {
	if _, err := tx.Exec(ctx, `INSERT INTO payments (
	bill_id, provider, amount, status, paid_at, confirmed_by, raw_payload
)
SELECT b.id, 'MANUAL', b.amount, 'SUCCEEDED', now(), $2, $3::jsonb
FROM bills b
WHERE b.id = $1
  AND NOT EXISTS (
    SELECT 1 FROM payments p
    WHERE p.bill_id = b.id
      AND p.status = 'SUCCEEDED'
  )
ON CONFLICT (bill_id) WHERE provider = 'MANUAL' AND status = 'SUCCEEDED' DO NOTHING`,
		billID, confirmedBy, mustJSON(map[string]any{
			"source": "batch-status",
		})); err != nil {
		return fmt.Errorf("insert batch status payment: %w", err)
	}
	return nil
}
