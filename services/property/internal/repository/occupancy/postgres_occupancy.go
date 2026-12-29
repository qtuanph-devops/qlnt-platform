package occupancy

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5"

	domain "github.com/qtuanph-devops/qlnt-platform/services/property/internal/domain/occupancy"
)

// Assign creates an ACTIVE occupancy idempotently per (apartmentID,
// residentID) in one transaction: lock the apartment, verify the resident
// projection, insert with ON CONFLICT DO NOTHING, then apply the VACANT → RENT
// transition when this is the first ACTIVE occupancy.
func (r *PostgresRepository) Assign(ctx context.Context, apartmentID, residentID int64, requestID string) (domain.AssignResult, error) {
	var result domain.AssignResult

	err := r.withTx(ctx, func(tx pgx.Tx) error {
		if err := lockResident(ctx, tx, residentID); err != nil {
			return err
		}
		currentStatus, err := lockApartment(ctx, tx, apartmentID)
		if err != nil {
			return err
		}

		exists, err := residentExistsTx(ctx, tx, residentID)
		if err != nil {
			return err
		}
		if !exists {
			return domain.ErrResidentNotFound
		}

		var activeCount int
		if err := tx.QueryRow(ctx, `SELECT count(*)
FROM apartment_occupancies
WHERE apartment_id = $1 AND status = 'ACTIVE'`, apartmentID).Scan(&activeCount); err != nil {
			return fmt.Errorf("count active occupants: %w", err)
		}

		tag, err := tx.Exec(ctx, `INSERT INTO apartment_occupancies (apartment_id, resident_id, start_date, status, billing_status)
VALUES ($1, $2, CURRENT_DATE, 'ACTIVE', $3)
ON CONFLICT DO NOTHING`, apartmentID, residentID, occupancyBillingStatus(activeCount))
		if err != nil {
			return fmt.Errorf("insert occupancy: %w", err)
		}

		firstOccupancy := tag.RowsAffected() > 0 && activeCount == 0
		if firstOccupancy && currentStatus != nil && *currentStatus == domain.StatusVacant {
			if err := setApartmentStatus(ctx, tx, apartmentID, domain.StatusRent); err != nil {
				return err
			}
			rent := domain.StatusRent
			currentStatus = &rent
		}

		if requestID != "" {
			r.logger.Debug("assigned occupant",
				"apartment_id", apartmentID,
				"resident_id", residentID,
				"request_id", requestID,
				"first_occupancy", firstOccupancy,
			)
		}

		result = domain.AssignResult{
			FirstOccupancy:  firstOccupancy,
			ApartmentStatus: currentStatus,
		}
		return nil
	})
	if err != nil {
		return domain.AssignResult{}, fmt.Errorf("assign occupant: %w", err)
	}
	return result, nil
}

// Remove ends an ACTIVE occupancy idempotently. becameVacant is true only when
// the apartment had no remaining ACTIVE occupancy and its status was RENT, in
// which case it moves to VACANT. An OCCUPIED status is left untouched.
func (r *PostgresRepository) Remove(ctx context.Context, apartmentID, residentID int64) (domain.RemoveResult, error) {
	var result domain.RemoveResult

	err := r.withTx(ctx, func(tx pgx.Tx) error {
		if err := lockResident(ctx, tx, residentID); err != nil {
			return err
		}
		currentStatus, err := lockApartment(ctx, tx, apartmentID)
		if err != nil {
			return err
		}

		tag, err := tx.Exec(ctx, `UPDATE apartment_occupancies
SET status = 'ENDED',
    end_date = CURRENT_DATE,
    updated_at = now()
WHERE apartment_id = $1 AND resident_id = $2 AND status = 'ACTIVE'`, apartmentID, residentID)
		if err != nil {
			return fmt.Errorf("end occupancy: %w", err)
		}

		becameVacant := false
		if tag.RowsAffected() > 0 {
			var remaining int
			if err := tx.QueryRow(ctx, `SELECT count(*)
FROM apartment_occupancies
WHERE apartment_id = $1 AND status = 'ACTIVE'`, apartmentID).Scan(&remaining); err != nil {
				return fmt.Errorf("count remaining occupants: %w", err)
			}

			if remaining == 0 && currentStatus != nil && *currentStatus == domain.StatusRent {
				if err := setApartmentStatus(ctx, tx, apartmentID, domain.StatusVacant); err != nil {
					return err
				}
				vacant := domain.StatusVacant
				currentStatus = &vacant
				becameVacant = true
			}
		}

		result = domain.RemoveResult{
			BecameVacant:    becameVacant,
			ApartmentStatus: currentStatus,
		}
		return nil
	})
	if err != nil {
		return domain.RemoveResult{}, fmt.Errorf("remove occupant: %w", err)
	}
	return result, nil
}

// SyncResidentApartments applies a full-set sync in one transaction. The
// target set is resolved and validated before any write, so an unknown number
// aborts the whole sync without partial updates.
func (r *PostgresRepository) SyncResidentApartments(ctx context.Context, residentID int64, apartmentNumbers []string) (domain.SyncResult, error) {
	result := domain.SyncResult{
		Added:                          make([]string, 0),
		Removed:                        make([]string, 0),
		FirstOccupancyApartmentNumbers: make([]string, 0),
		FirstOccupancy:                 make([]domain.FirstOccupancy, 0),
	}

	err := r.withTx(ctx, func(tx pgx.Tx) error {
		if err := lockResident(ctx, tx, residentID); err != nil {
			return err
		}
		exists, err := residentExistsTx(ctx, tx, residentID)
		if err != nil {
			return err
		}
		if !exists {
			return domain.ErrResidentNotFound
		}

		targetSet := make(map[string]struct{}, len(apartmentNumbers))
		for _, number := range apartmentNumbers {
			targetSet[number] = struct{}{}
		}

		currentRows, err := tx.Query(ctx, `SELECT a.id, a.apartment_number
FROM apartment_occupancies o
JOIN apartments a ON a.id = o.apartment_id
WHERE o.resident_id = $1 AND o.status = 'ACTIVE'
ORDER BY a.id`, residentID)
		if err != nil {
			return fmt.Errorf("query current resident apartments: %w", err)
		}
		current := make(map[string]int64, len(targetSet))
		allNumbers := make([]string, 0, len(targetSet))
		for currentRows.Next() {
			var (
				apartmentID int64
				number      string
			)
			if err := currentRows.Scan(&apartmentID, &number); err != nil {
				currentRows.Close()
				return fmt.Errorf("scan current resident apartment: %w", err)
			}
			current[number] = apartmentID
			allNumbers = append(allNumbers, number)
		}
		if err := currentRows.Err(); err != nil {
			currentRows.Close()
			return fmt.Errorf("iterate current resident apartments: %w", err)
		}
		currentRows.Close()

		for number := range targetSet {
			if _, ok := current[number]; !ok {
				allNumbers = append(allNumbers, number)
			}
		}

		// Lock every affected apartment in a deterministic order (id) to
		// avoid deadlocks between concurrent syncs/assignments.
		type apartmentInfo struct {
			id     int64
			status *string
		}
		byNumber := make(map[string]apartmentInfo, len(allNumbers))
		rows, err := tx.Query(ctx, `SELECT a.id, a.apartment_number, a.status
FROM apartments a
WHERE a.apartment_number = ANY($1::text[])
ORDER BY a.id
FOR UPDATE`, allNumbers)
		if err != nil {
			return fmt.Errorf("lock sync apartments: %w", err)
		}
		for rows.Next() {
			var (
				apartmentID int64
				number      string
				status      *string
			)
			if err := rows.Scan(&apartmentID, &number, &status); err != nil {
				rows.Close()
				return fmt.Errorf("scan sync apartment: %w", err)
			}
			byNumber[number] = apartmentInfo{id: apartmentID, status: status}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return fmt.Errorf("iterate sync apartments: %w", err)
		}
		rows.Close()

		targetNumbers := make([]string, 0, len(targetSet))
		for number := range targetSet {
			targetNumbers = append(targetNumbers, number)
		}
		sort.Strings(targetNumbers)

		added := make([]string, 0, len(targetSet))
		for _, number := range targetNumbers {
			if _, ok := current[number]; ok {
				continue
			}
			if _, ok := byNumber[number]; !ok {
				return &domain.ApartmentNumberNotFoundError{Number: number}
			}
			added = append(added, number)
		}
		removed := make([]string, 0, len(current))
		for number := range current {
			if _, ok := targetSet[number]; !ok {
				removed = append(removed, number)
			}
		}
		sort.Strings(removed)

		for _, number := range removed {
			info := byNumber[number]
			tag, err := tx.Exec(ctx, `UPDATE apartment_occupancies
SET status = 'ENDED',
    end_date = CURRENT_DATE,
    updated_at = now()
WHERE apartment_id = $1 AND resident_id = $2 AND status = 'ACTIVE'`, info.id, residentID)
			if err != nil {
				return fmt.Errorf("end occupancy in sync: %w", err)
			}
			if tag.RowsAffected() == 0 {
				continue
			}

			var remaining int
			if err := tx.QueryRow(ctx, `SELECT count(*)
FROM apartment_occupancies
WHERE apartment_id = $1 AND status = 'ACTIVE'`, info.id).Scan(&remaining); err != nil {
				return fmt.Errorf("count remaining occupants in sync: %w", err)
			}
			if remaining == 0 && info.status != nil && *info.status == domain.StatusRent {
				if err := setApartmentStatus(ctx, tx, info.id, domain.StatusVacant); err != nil {
					return err
				}
			}
		}

		for _, number := range added {
			info := byNumber[number]

			var activeCount int
			if err := tx.QueryRow(ctx, `SELECT count(*)
FROM apartment_occupancies
WHERE apartment_id = $1 AND status = 'ACTIVE'`, info.id).Scan(&activeCount); err != nil {
				return fmt.Errorf("count active occupants in sync: %w", err)
			}

			tag, err := tx.Exec(ctx, `INSERT INTO apartment_occupancies (apartment_id, resident_id, start_date, status, billing_status)
VALUES ($1, $2, CURRENT_DATE, 'ACTIVE', $3)
ON CONFLICT DO NOTHING`, info.id, residentID, occupancyBillingStatus(activeCount))
			if err != nil {
				return fmt.Errorf("insert occupancy in sync: %w", err)
			}

			firstOccupancy := tag.RowsAffected() > 0 && activeCount == 0
			if !firstOccupancy {
				continue
			}
			if info.status != nil && *info.status == domain.StatusVacant {
				if err := setApartmentStatus(ctx, tx, info.id, domain.StatusRent); err != nil {
					return err
				}
			}
			result.FirstOccupancyApartmentNumbers = append(result.FirstOccupancyApartmentNumbers, number)
		}

		result.Added = added
		result.Removed = removed
		pending, err := listPendingOccupanciesTx(ctx, tx, residentID)
		if err != nil {
			return err
		}
		result.FirstOccupancy = pending
		return nil
	})
	if err != nil {
		return domain.SyncResult{}, fmt.Errorf("sync resident apartments: %w", err)
	}
	return result, nil
}

// MarkBillingComplete marks the resident's ACTIVE occupancy in apartmentNumber
// as billed. Repeating the call is a no-op and still succeeds; a missing ACTIVE
// occupancy yields ErrOccupancyNotFound.
func (r *PostgresRepository) MarkBillingComplete(ctx context.Context, residentID int64, apartmentNumber string) error {
	tag, err := r.pool.Exec(ctx, `UPDATE apartment_occupancies o
SET billing_status = 'DONE',
    updated_at = now()
FROM apartments a
WHERE a.id = o.apartment_id
  AND a.apartment_number = $2
  AND o.resident_id = $1
  AND o.status = 'ACTIVE'`, residentID, apartmentNumber)
	if err != nil {
		return fmt.Errorf("mark occupancy billing complete: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrOccupancyNotFound
	}
	return nil
}

// occupancyBillingStatus derives the billing status for a newly inserted
// occupancy. Only the first ACTIVE occupancy of an apartment starts PENDING.
func occupancyBillingStatus(activeCount int) string {
	if activeCount == 0 {
		return domain.BillingStatusPending
	}
	return domain.BillingStatusDone
}

// listPendingOccupanciesTx returns every ACTIVE occupancy of the resident with
// billing_status=PENDING ordered by apartment ID. Reading the durable state
// (instead of only tracking this transaction's inserts) is what lets a retried
// sync surface a first occupancy whose billing call failed earlier.
func listPendingOccupanciesTx(ctx context.Context, tx pgx.Tx, residentID int64) ([]domain.FirstOccupancy, error) {
	rows, err := tx.Query(ctx, `SELECT a.apartment_number, o.id
FROM apartment_occupancies o
JOIN apartments a ON a.id = o.apartment_id
WHERE o.resident_id = $1
  AND o.status = 'ACTIVE'
  AND o.billing_status = 'PENDING'
ORDER BY a.id`, residentID)
	if err != nil {
		return nil, fmt.Errorf("query pending first occupancies: %w", err)
	}
	defer rows.Close()

	pending := make([]domain.FirstOccupancy, 0)
	for rows.Next() {
		var item domain.FirstOccupancy
		if err := rows.Scan(&item.ApartmentNumber, &item.OccupancyID); err != nil {
			return nil, fmt.Errorf("scan pending first occupancy: %w", err)
		}
		pending = append(pending, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pending first occupancies: %w", err)
	}
	return pending, nil
}

// lockResident serializes occupancy mutations for one resident across Assign,
// Remove and SyncResidentApartments. It uses a transaction-scoped PostgreSQL
// advisory lock with a stable text-derived bigint key. Taking this lock before
// any current-set read or apartment row lock prevents concurrent full-set
// syncs from applying stale snapshots (lost updates).
func lockResident(ctx context.Context, tx pgx.Tx, residentID int64) error {
	if _, err := tx.Exec(ctx,
		`SELECT pg_advisory_xact_lock(hashtextextended('occupancy-resident:' || ($1::bigint)::text, 0))`,
		residentID,
	); err != nil {
		return fmt.Errorf("lock resident occupancy: %w", err)
	}
	return nil
}

// lockApartment locks one apartment row and returns its current status.
func lockApartment(ctx context.Context, tx pgx.Tx, apartmentID int64) (*string, error) {
	var status *string
	if err := tx.QueryRow(ctx,
		`SELECT status FROM apartments WHERE id = $1 FOR UPDATE`, apartmentID,
	).Scan(&status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrApartmentNotFound
		}
		return nil, fmt.Errorf("lock apartment: %w", err)
	}
	return status, nil
}

func residentExistsTx(ctx context.Context, tx pgx.Tx, residentID int64) (bool, error) {
	var exists bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM resident_projection WHERE resident_id = $1)`, residentID,
	).Scan(&exists); err != nil {
		return false, fmt.Errorf("check resident existence: %w", err)
	}
	return exists, nil
}

func setApartmentStatus(ctx context.Context, tx pgx.Tx, apartmentID int64, status string) error {
	if _, err := tx.Exec(ctx, `UPDATE apartments
SET status = $2,
    updated_at = now(),
    version = version + 1
WHERE id = $1`, apartmentID, status); err != nil {
		return fmt.Errorf("set apartment status: %w", err)
	}
	return nil
}
