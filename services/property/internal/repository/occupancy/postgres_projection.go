package occupancy

import (
	"context"
	"fmt"

	domain "github.com/qtuanph-devops/qlnt-platform/services/property/internal/domain/occupancy"
)

// UpsertProjection inserts or updates resident_projection. It never touches
// occupancies or the source residents table.
func (r *PostgresRepository) UpsertProjection(ctx context.Context, projection domain.Projection) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO resident_projection (
	resident_id,
	full_name,
	email,
	phone,
	age,
	gender,
	status,
	role,
	updated_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now())
ON CONFLICT (resident_id) DO UPDATE SET
	full_name = EXCLUDED.full_name,
	email = EXCLUDED.email,
	phone = EXCLUDED.phone,
	age = EXCLUDED.age,
	gender = EXCLUDED.gender,
	status = EXCLUDED.status,
	role = EXCLUDED.role,
	updated_at = now()`,
		projection.ResidentID,
		projection.FullName,
		projection.Email,
		projection.Phone,
		projection.Age,
		projection.Gender,
		projection.Status,
		projection.Role,
	)
	if err != nil {
		return fmt.Errorf("upsert resident projection: %w", err)
	}
	return nil
}

// DeleteProjection removes the projection if present. It is idempotent and
// leaves occupancies untouched.
func (r *PostgresRepository) DeleteProjection(ctx context.Context, residentID int64) error {
	if _, err := r.pool.Exec(ctx,
		`DELETE FROM resident_projection WHERE resident_id = $1`, residentID,
	); err != nil {
		return fmt.Errorf("delete resident projection: %w", err)
	}
	return nil
}
