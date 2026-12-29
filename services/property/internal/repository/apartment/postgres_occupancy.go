package apartment

import (
	"context"
	"fmt"

	domain "github.com/qtuanph-devops/qlnt-platform/services/property/internal/domain/apartment"
)

// ListResidents returns resident projection rows for the apartment, with
// apartmentNumbers aggregated from all active occupancies of each resident.
//
// A missing apartment returns ErrNotFound so the admin handler can reproduce
// the core's 404 with an empty JSON array; an existing apartment without
// residents returns an empty slice.
func (r *PostgresRepository) ListResidents(ctx context.Context, apartmentID int64) ([]domain.ResidentView, error) {
	var exists bool
	if err := r.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM apartments WHERE id = $1)`, apartmentID,
	).Scan(&exists); err != nil {
		return nil, fmt.Errorf("check apartment existence: %w", err)
	}
	if !exists {
		return nil, domain.ErrNotFound
	}

	rows, err := r.pool.Query(ctx, `SELECT
	rp.resident_id,
	rp.full_name,
	rp.email,
	rp.phone,
	rp.age,
	rp.gender,
	rp.role,
	rp.status,
	COALESCE(
		array_agg(a.apartment_number ORDER BY a.apartment_number)
			FILTER (WHERE a.apartment_number IS NOT NULL),
		'{}'::text[]
	) AS apartment_numbers
FROM apartment_occupancies o
JOIN resident_projection rp ON rp.resident_id = o.resident_id
LEFT JOIN apartment_occupancies ao
	ON ao.resident_id = o.resident_id AND ao.status = 'ACTIVE'
LEFT JOIN apartments a ON a.id = ao.apartment_id
WHERE o.apartment_id = $1 AND o.status = 'ACTIVE'
GROUP BY rp.resident_id, rp.full_name, rp.email, rp.phone, rp.age, rp.gender, rp.role, rp.status
ORDER BY rp.resident_id`, apartmentID)
	if err != nil {
		return nil, fmt.Errorf("query apartment residents: %w", err)
	}
	defer rows.Close()

	residents := make([]domain.ResidentView, 0)
	for rows.Next() {
		var resident domain.ResidentView
		if err := rows.Scan(
			&resident.ID,
			&resident.FullName,
			&resident.Email,
			&resident.Phone,
			&resident.Age,
			&resident.Gender,
			&resident.Role,
			&resident.Status,
			&resident.ApartmentNumbers,
		); err != nil {
			return nil, fmt.Errorf("scan apartment resident: %w", err)
		}
		if resident.ApartmentNumbers == nil {
			resident.ApartmentNumbers = make([]string, 0)
		}
		residents = append(residents, resident)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate apartment residents: %w", err)
	}
	return residents, nil
}

// SetStatus updates one apartment status. It returns ErrNotFound when the
// apartment does not exist.
func (r *PostgresRepository) SetStatus(ctx context.Context, id int64, status string) error {
	tag, err := r.pool.Exec(ctx, `UPDATE apartments
SET status = $2,
    updated_at = now(),
    version = version + 1
WHERE id = $1`, id, status)
	if err != nil {
		return fmt.Errorf("set apartment status: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// UpdateStatusByIDs updates the status of existing apartments and ignores
// unknown IDs.
func (r *PostgresRepository) UpdateStatusByIDs(ctx context.Context, ids []int64, status string) (int, error) {
	tag, err := r.pool.Exec(ctx, `UPDATE apartments
SET status = $1,
    updated_at = now(),
    version = version + 1
WHERE id = ANY($2::bigint[])`, status, ids)
	if err != nil {
		return 0, fmt.Errorf("update apartment status: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

// ListOccupantIDs returns the active resident IDs of an apartment ordered by
// resident ID.
func (r *PostgresRepository) ListOccupantIDs(ctx context.Context, apartmentID int64) ([]int64, error) {
	rows, err := r.pool.Query(ctx, `SELECT resident_id
FROM apartment_occupancies
WHERE apartment_id = $1 AND status = 'ACTIVE'
ORDER BY resident_id`, apartmentID)
	if err != nil {
		return nil, fmt.Errorf("query apartment occupants: %w", err)
	}
	defer rows.Close()

	residentIDs := make([]int64, 0)
	for rows.Next() {
		var residentID int64
		if err := rows.Scan(&residentID); err != nil {
			return nil, fmt.Errorf("scan apartment occupant: %w", err)
		}
		residentIDs = append(residentIDs, residentID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate apartment occupants: %w", err)
	}
	return residentIDs, nil
}
