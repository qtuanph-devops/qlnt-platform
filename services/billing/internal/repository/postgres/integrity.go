package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	domain "github.com/qtuanph-devops/qlnt-platform/services/billing/internal/domain"
)

// lockBillStatusTx locks one bill row and returns its current status.
func lockBillStatusTx(ctx context.Context, tx pgx.Tx, billID int64) (domain.BillStatus, error) {
	var status string
	err := tx.QueryRow(ctx, `SELECT status FROM bills WHERE id = $1 FOR UPDATE`, billID).Scan(&status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", domain.ErrNotFound
		}
		return "", fmt.Errorf("lock bill: %w", err)
	}
	return domain.BillStatus(status), nil
}

func billHasPaymentsTx(ctx context.Context, tx pgx.Tx, billID int64) (bool, error) {
	var exists bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM payments WHERE bill_id = $1)`,
		billID,
	).Scan(&exists); err != nil {
		return false, fmt.Errorf("check bill payments: %w", err)
	}
	return exists, nil
}

func billHasSuccessfulPaymentTx(ctx context.Context, tx pgx.Tx, billID int64) (bool, error) {
	var exists bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM payments WHERE bill_id = $1 AND status = 'SUCCEEDED')`,
		billID,
	).Scan(&exists); err != nil {
		return false, fmt.Errorf("check successful bill payment: %w", err)
	}
	return exists, nil
}
