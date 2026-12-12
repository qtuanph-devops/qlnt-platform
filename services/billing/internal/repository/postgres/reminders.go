package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/qtuanph-devops/qlnt-platform/services/billing/internal/platform"
)

const dueSoonDays = 5

// RemindDueSoonBills selects UNPAID bills due between today and five days from
// today, then emits one bill.due-soon event per bill. The window catches bills
// created or edited after the scheduled run. reminder_sent_on and the outbox
// event are written in the same transaction, so a crash can never emit without
// stamping or stamp without emitting.
func (r *Repository) RemindDueSoonBills(ctx context.Context, today time.Time) (int, error) {
	todayDate := platform.FormatDate(today)
	dueSoonDate := platform.FormatDate(today.AddDate(0, 0, dueSoonDays))

	emitted := 0
	err := r.withTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, billSelectColumns+`
FROM bills b
WHERE b.status = 'UNPAID'
  AND b.due_date BETWEEN $1::date AND $2::date
  AND (b.reminder_sent_on IS NULL OR b.reminder_sent_on < $1::date)
ORDER BY b.id
FOR UPDATE`, todayDate, dueSoonDate)
		if err != nil {
			return fmt.Errorf("query due-soon bills: %w", err)
		}
		bills, err := scanBills(rows)
		rows.Close()
		if err != nil {
			return err
		}

		for _, bill := range bills {
			if _, err := tx.Exec(ctx, `UPDATE bills
SET reminder_sent_on = $2::date, version = version + 1
WHERE id = $1`, bill.ID, todayDate); err != nil {
				return fmt.Errorf("stamp reminder on bill %d: %w", bill.ID, err)
			}
			payload := mergePayload(billPayload(bill), map[string]any{
				"dueSoonDate": formatNullableDate(bill.DueDate),
			})
			if err := insertOutboxTx(ctx, tx, "bill", bill.ID, "bill.due-soon", payload); err != nil {
				return err
			}
		}
		emitted = len(bills)
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("remind due-soon bills: %w", err)
	}
	return emitted, nil
}
