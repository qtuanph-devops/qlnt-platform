package apartment

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	domain "github.com/qtuanph-devops/qlnt-platform/services/property/internal/domain/apartment"
)

// GetByID returns one apartment with ResidentIDs loaded.
func (r *PostgresRepository) GetByID(ctx context.Context, id int64) (*domain.Apartment, error) {
	return r.getOne(ctx, "a.id = $1", id)
}

// GetByNumber returns one apartment by apartment number with ResidentIDs
// loaded.
func (r *PostgresRepository) GetByNumber(ctx context.Context, number string) (*domain.Apartment, error) {
	return r.getOne(ctx, "a.apartment_number = $1", number)
}

func (r *PostgresRepository) getOne(ctx context.Context, predicate string, arg any) (*domain.Apartment, error) {
	row := r.pool.QueryRow(ctx, apartmentSelectColumns+"\nFROM apartments a\nWHERE "+predicate, arg)

	var item domain.Apartment
	if err := row.Scan(
		&item.ID,
		&item.ApartmentNumber,
		&item.RoomNumber,
		&item.Floor,
		&item.Area,
		&item.Status,
		&item.Type,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get apartment: %w", err)
	}

	apartments := []domain.Apartment{item}
	if err := r.attachResidents(ctx, apartments, false); err != nil {
		return nil, err
	}
	return &apartments[0], nil
}

// Create inserts an apartment. Status is always VACANT, matching the core.
func (r *PostgresRepository) Create(ctx context.Context, input domain.CreateInput) (*domain.Apartment, error) {
	const query = `INSERT INTO apartments (apartment_number, room_number, floor, area, status, type)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, apartment_number, room_number, floor, area::float8, status, type`

	var item domain.Apartment
	if err := r.pool.QueryRow(ctx, query,
		input.ApartmentNumber,
		input.RoomNumber,
		input.Floor,
		input.Area,
		string(domain.StatusVacant),
		input.Type,
	).Scan(
		&item.ID,
		&item.ApartmentNumber,
		&item.RoomNumber,
		&item.Floor,
		&item.Area,
		&item.Status,
		&item.Type,
	); err != nil {
		return nil, fmt.Errorf("create apartment: %w", err)
	}

	item.ResidentIDs = make([]int64, 0)
	return &item, nil
}

// Update edits an apartment found by apartment number, matching the core:
// apartmentNumber is the lookup key; only roomNumber, floor, area and status
// are changed.
func (r *PostgresRepository) Update(ctx context.Context, input domain.UpdateInput) error {
	tag, err := r.pool.Exec(ctx, `UPDATE apartments
SET room_number = $2,
    floor = $3,
    area = $4,
    status = $5,
    updated_at = now(),
    version = version + 1
WHERE apartment_number = $1`,
		input.ApartmentNumber,
		input.RoomNumber,
		input.Floor,
		input.Area,
		input.Status,
	)
	if err != nil {
		return fmt.Errorf("update apartment: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// Delete removes an apartment. Occupancies are removed by ON DELETE CASCADE.
// Deleting a missing apartment is a no-op, matching core deleteById.
func (r *PostgresRepository) Delete(ctx context.Context, id int64) error {
	if _, err := r.pool.Exec(ctx, `DELETE FROM apartments WHERE id = $1`, id); err != nil {
		return fmt.Errorf("delete apartment: %w", err)
	}
	return nil
}
