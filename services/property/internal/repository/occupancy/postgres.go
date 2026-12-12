// Package occupancy implements the PostgreSQL occupancy repository: internal
// apartment reads, occupancy writes and the resident projection read model.
package occupancy

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	domain "github.com/qtuanph-devops/qlnt-platform/services/property/internal/domain/occupancy"
)

// apartmentSelectColumns keeps read scan order in sync. area::float8 makes
// NUMERIC(10,2) scannable into *float64.
const apartmentSelectColumns = `SELECT
	a.id,
	a.apartment_number,
	a.room_number,
	a.floor,
	a.area::float8,
	a.status,
	a.type`

// PostgresRepository is the pgx-backed occupancy repository.
type PostgresRepository struct {
	pool   *pgxpool.Pool
	logger *slog.Logger
}

// NewPostgresRepository creates an occupancy repository.
func NewPostgresRepository(pool *pgxpool.Pool, logger *slog.Logger) *PostgresRepository {
	if logger == nil {
		logger = slog.Default()
	}
	return &PostgresRepository{pool: pool, logger: logger}
}

var _ domain.Repository = (*PostgresRepository)(nil)

// GetApartment returns one apartment snapshot.
func (r *PostgresRepository) GetApartment(ctx context.Context, id int64) (*domain.Apartment, error) {
	row := r.pool.QueryRow(ctx, apartmentSelectColumns+"\nFROM apartments a\nWHERE a.id = $1", id)
	apartment, err := scanApartment(row)
	if err != nil {
		return nil, fmt.Errorf("get internal apartment: %w", err)
	}
	return apartment, nil
}

// GetApartmentByNumber returns one apartment by exact, case-sensitive number.
func (r *PostgresRepository) GetApartmentByNumber(ctx context.Context, number string) (*domain.Apartment, error) {
	row := r.pool.QueryRow(ctx, apartmentSelectColumns+"\nFROM apartments a\nWHERE a.apartment_number = $1", number)
	apartment, err := scanApartment(row)
	if err != nil {
		return nil, fmt.Errorf("get internal apartment by number: %w", err)
	}
	return apartment, nil
}

// ListApartments returns every apartment snapshot ordered by apartment ID.
func (r *PostgresRepository) ListApartments(ctx context.Context) ([]domain.Apartment, error) {
	rows, err := r.pool.Query(ctx, apartmentSelectColumns+"\nFROM apartments a\nORDER BY a.id")
	if err != nil {
		return nil, fmt.Errorf("query apartments: %w", err)
	}
	defer rows.Close()
	return scanApartments(rows)
}

// ListApartmentsByFloors returns apartment snapshots on the given floors
// ordered by apartment ID.
func (r *PostgresRepository) ListApartmentsByFloors(ctx context.Context, floors []int32) ([]domain.Apartment, error) {
	if len(floors) == 0 {
		return make([]domain.Apartment, 0), nil
	}

	rows, err := r.pool.Query(ctx, apartmentSelectColumns+`
FROM apartments a
WHERE a.floor = ANY($1::int4[])
ORDER BY a.id`, floors)
	if err != nil {
		return nil, fmt.Errorf("query apartments by floors: %w", err)
	}
	defer rows.Close()
	return scanApartments(rows)
}

func scanApartments(rows pgx.Rows) ([]domain.Apartment, error) {
	apartments := make([]domain.Apartment, 0)
	for rows.Next() {
		var apartment domain.Apartment
		if err := rows.Scan(
			&apartment.ID,
			&apartment.ApartmentNumber,
			&apartment.RoomNumber,
			&apartment.Floor,
			&apartment.Area,
			&apartment.Status,
			&apartment.Type,
		); err != nil {
			return nil, fmt.Errorf("scan apartment: %w", err)
		}
		apartments = append(apartments, apartment)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate apartments: %w", err)
	}
	return apartments, nil
}

// ListOccupants returns ACTIVE occupants ordered by resident ID. Missing
// resident projections are skipped (join semantics), matching the
// eventual-consistency decision for the public API.
func (r *PostgresRepository) ListOccupants(ctx context.Context, apartmentID int64) ([]domain.Occupant, error) {
	exists, err := r.apartmentExists(ctx, apartmentID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, domain.ErrApartmentNotFound
	}

	rows, err := r.pool.Query(ctx, `SELECT
	rp.resident_id,
	rp.full_name,
	rp.email,
	rp.phone,
	rp.age,
	rp.gender,
	rp.status,
	rp.role
FROM apartment_occupancies o
JOIN resident_projection rp ON rp.resident_id = o.resident_id
WHERE o.apartment_id = $1 AND o.status = 'ACTIVE'
ORDER BY rp.resident_id`, apartmentID)
	if err != nil {
		return nil, fmt.Errorf("query apartment occupants: %w", err)
	}
	defer rows.Close()

	occupants := make([]domain.Occupant, 0)
	for rows.Next() {
		var occupant domain.Occupant
		if err := rows.Scan(
			&occupant.ResidentID,
			&occupant.FullName,
			&occupant.Email,
			&occupant.Phone,
			&occupant.Age,
			&occupant.Gender,
			&occupant.Status,
			&occupant.Role,
		); err != nil {
			return nil, fmt.Errorf("scan apartment occupant: %w", err)
		}
		occupants = append(occupants, occupant)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate apartment occupants: %w", err)
	}
	return occupants, nil
}

// ListResidentApartments returns apartments with an ACTIVE occupancy for the
// resident ordered by apartment ID.
func (r *PostgresRepository) ListResidentApartments(ctx context.Context, residentID int64) ([]domain.ResidentApartment, error) {
	exists, err := r.residentExists(ctx, residentID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, domain.ErrResidentNotFound
	}

	rows, err := r.pool.Query(ctx, `SELECT
	a.id,
	a.apartment_number,
	a.status
FROM apartment_occupancies o
JOIN apartments a ON a.id = o.apartment_id
WHERE o.resident_id = $1 AND o.status = 'ACTIVE'
ORDER BY a.id`, residentID)
	if err != nil {
		return nil, fmt.Errorf("query resident apartments: %w", err)
	}
	defer rows.Close()

	apartments := make([]domain.ResidentApartment, 0)
	for rows.Next() {
		var apartment domain.ResidentApartment
		if err := rows.Scan(&apartment.ApartmentID, &apartment.ApartmentNumber, &apartment.Status); err != nil {
			return nil, fmt.Errorf("scan resident apartment: %w", err)
		}
		apartments = append(apartments, apartment)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate resident apartments: %w", err)
	}
	return apartments, nil
}

func (r *PostgresRepository) apartmentExists(ctx context.Context, id int64) (bool, error) {
	var exists bool
	if err := r.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM apartments WHERE id = $1)`, id,
	).Scan(&exists); err != nil {
		return false, fmt.Errorf("check apartment existence: %w", err)
	}
	return exists, nil
}

func (r *PostgresRepository) residentExists(ctx context.Context, residentID int64) (bool, error) {
	var exists bool
	if err := r.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM resident_projection WHERE resident_id = $1)`, residentID,
	).Scan(&exists); err != nil {
		return false, fmt.Errorf("check resident existence: %w", err)
	}
	return exists, nil
}

func scanApartment(row pgx.Row) (*domain.Apartment, error) {
	var apartment domain.Apartment
	if err := row.Scan(
		&apartment.ID,
		&apartment.ApartmentNumber,
		&apartment.RoomNumber,
		&apartment.Floor,
		&apartment.Area,
		&apartment.Status,
		&apartment.Type,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrApartmentNotFound
		}
		return nil, fmt.Errorf("scan internal apartment: %w", err)
	}
	return &apartment, nil
}

// withTx runs fn in a transaction and commits only when fn succeeds.
func (r *PostgresRepository) withTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}
