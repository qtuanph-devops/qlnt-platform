// Package apartment implements the PostgreSQL apartment repository.
package apartment

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	domain "github.com/qtuanph-devops/qlnt-platform/services/property/internal/domain/apartment"
)

// apartmentSelectColumns is shared by every read query so scan order stays in
// sync. area::float8 keeps NUMERIC(10,2) values scannable into *float64.
const apartmentSelectColumns = `SELECT
	a.id,
	a.apartment_number,
	a.room_number,
	a.floor,
	a.area::float8,
	a.status,
	a.type`

// PostgresRepository is the pgx-backed apartment repository.
type PostgresRepository struct {
	pool   *pgxpool.Pool
	logger *slog.Logger
}

// NewPostgresRepository creates an apartment repository.
func NewPostgresRepository(pool *pgxpool.Pool, logger *slog.Logger) *PostgresRepository {
	if logger == nil {
		logger = slog.Default()
	}
	return &PostgresRepository{pool: pool, logger: logger}
}

var _ domain.Repository = (*PostgresRepository)(nil)

// List returns every apartment ordered by ID with resident names attached.
func (r *PostgresRepository) List(ctx context.Context) ([]domain.Apartment, error) {
	rows, err := r.pool.Query(ctx, apartmentSelectColumns+"\nFROM apartments a\nORDER BY a.id")
	if err != nil {
		return nil, fmt.Errorf("query apartments: %w", err)
	}
	defer rows.Close()

	apartments, err := scanApartments(rows)
	if err != nil {
		return nil, err
	}
	if err := r.attachResidents(ctx, apartments, true); err != nil {
		return nil, err
	}
	return apartments, nil
}

// ListAll returns the admin list model ordered by ID with resident IDs loaded.
func (r *PostgresRepository) ListAll(ctx context.Context) ([]domain.Apartment, error) {
	rows, err := r.pool.Query(ctx, apartmentSelectColumns+"\nFROM apartments a\nORDER BY a.id")
	if err != nil {
		return nil, fmt.Errorf("query apartments: %w", err)
	}
	defer rows.Close()

	apartments, err := scanApartments(rows)
	if err != nil {
		return nil, err
	}
	if err := r.attachResidents(ctx, apartments, false); err != nil {
		return nil, err
	}
	return apartments, nil
}

// Filter returns apartments matching filter ordered by ID.
func (r *PostgresRepository) Filter(ctx context.Context, filter domain.Filter) ([]domain.Apartment, error) {
	// Defensive: the service already handles this, but an OR with no
	// conditions must never fall back to "all apartments".
	if filter.Logic == domain.FilterLogicOr && !filter.HasConditions() {
		return make([]domain.Apartment, 0), nil
	}

	query, args := buildFilterQuery(filter)
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query filtered apartments: %w", err)
	}
	defer rows.Close()

	apartments, err := scanApartments(rows)
	if err != nil {
		return nil, err
	}
	if err := r.attachResidents(ctx, apartments, true); err != nil {
		return nil, err
	}
	return apartments, nil
}

// Floors returns the distinct apartment floors in ascending order.
//
// Deviation from core: rows with a NULL floor are ignored instead of causing a
// NullPointerException (the seed and real data are expected to have floors).
func (r *PostgresRepository) Floors(ctx context.Context) ([]int32, error) {
	rows, err := r.pool.Query(ctx, `SELECT DISTINCT floor
FROM apartments
WHERE floor IS NOT NULL
ORDER BY floor`)
	if err != nil {
		return nil, fmt.Errorf("query apartment floors: %w", err)
	}
	defer rows.Close()

	floors := make([]int32, 0)
	for rows.Next() {
		var floor int32
		if err := rows.Scan(&floor); err != nil {
			return nil, fmt.Errorf("scan apartment floor: %w", err)
		}
		floors = append(floors, floor)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate apartment floors: %w", err)
	}
	return floors, nil
}

// BatchUpdateStatus is a compatibility alias for UpdateStatusByIDs.
func (r *PostgresRepository) BatchUpdateStatus(ctx context.Context, ids []int64, status string) (int64, error) {
	updated, err := r.UpdateStatusByIDs(ctx, ids, status)
	if err != nil {
		return 0, err
	}
	return int64(updated), nil
}

func scanApartments(rows pgx.Rows) ([]domain.Apartment, error) {
	apartments := make([]domain.Apartment, 0)
	for rows.Next() {
		var item domain.Apartment
		if err := rows.Scan(
			&item.ID,
			&item.ApartmentNumber,
			&item.RoomNumber,
			&item.Floor,
			&item.Area,
			&item.Status,
			&item.Type,
		); err != nil {
			return nil, fmt.Errorf("scan apartment: %w", err)
		}
		apartments = append(apartments, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate apartments: %w", err)
	}
	return apartments, nil
}

// attachResidents loads active occupancies for the given apartments in one
// query (no N+1). ResidentIDs is always non-nil. When withNames is true,
// resident names are joined with ", "; a missing resident projection is
// skipped with a warning instead of failing the request.
func (r *PostgresRepository) attachResidents(ctx context.Context, apartments []domain.Apartment, withNames bool) error {
	if len(apartments) == 0 {
		return nil
	}

	apartmentIDs := make([]int64, len(apartments))
	indexByID := make(map[int64]int, len(apartments))
	for i := range apartments {
		apartmentIDs[i] = apartments[i].ID
		indexByID[apartments[i].ID] = i
		apartments[i].ResidentIDs = make([]int64, 0)
		apartments[i].ResidentName = ""
	}

	rows, err := r.pool.Query(ctx, `SELECT o.apartment_id, o.resident_id, rp.full_name
FROM apartment_occupancies o
LEFT JOIN resident_projection rp ON rp.resident_id = o.resident_id
WHERE o.status = 'ACTIVE' AND o.apartment_id = ANY($1::bigint[])
ORDER BY o.apartment_id, o.id`, apartmentIDs)
	if err != nil {
		return fmt.Errorf("query apartment residents: %w", err)
	}
	defer rows.Close()

	namesByApartment := make(map[int64][]string, len(apartments))
	for rows.Next() {
		var (
			apartmentID int64
			residentID  int64
			fullName    *string
		)
		if err := rows.Scan(&apartmentID, &residentID, &fullName); err != nil {
			return fmt.Errorf("scan apartment resident: %w", err)
		}

		index, ok := indexByID[apartmentID]
		if !ok {
			continue
		}
		apartments[index].ResidentIDs = append(apartments[index].ResidentIDs, residentID)

		if !withNames {
			continue
		}
		if fullName == nil {
			// Intentional deviation from core: core throws "Resident not
			// found" (500). The public API instead skips the missing
			// projection, logs a warning and keeps the remaining names.
			r.logger.Warn("resident projection missing; skipping resident name",
				"apartment_id", apartmentID,
				"resident_id", residentID,
			)
			continue
		}
		namesByApartment[apartmentID] = append(namesByApartment[apartmentID], *fullName)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate apartment residents: %w", err)
	}

	if withNames {
		for apartmentID, names := range namesByApartment {
			apartments[indexByID[apartmentID]].ResidentName = strings.Join(names, ", ")
		}
	}
	return nil
}

type filterQueryBuilder struct {
	args       []any
	conditions []string
}

func (b *filterQueryBuilder) add(value any, format string) {
	b.args = append(b.args, value)
	b.conditions = append(b.conditions, fmt.Sprintf(format, len(b.args)))
}

// buildFilterQuery builds a parameterized query. Empty values are dropped
// before this point, so the caller only sees real conditions. For OR, each
// condition is an independent branch; minArea and maxArea are deliberately not
// combined into a range.
func buildFilterQuery(filter domain.Filter) (string, []any) {
	builder := &filterQueryBuilder{
		args:       make([]any, 0, 7),
		conditions: make([]string, 0, 7),
	}

	if filter.ApartmentNumber != "" {
		builder.add("%"+filter.ApartmentNumber+"%", "a.apartment_number ILIKE $%d")
	}
	if filter.RoomNumber != "" {
		builder.add("%"+filter.RoomNumber+"%", "a.room_number ILIKE $%d")
	}
	if len(filter.Floors) > 0 {
		builder.add(filter.Floors, "a.floor = ANY($%d::int4[])")
	}
	if filter.MinArea != nil {
		builder.add(*filter.MinArea, "a.area::float8 >= $%d")
	}
	if filter.MaxArea != nil {
		builder.add(*filter.MaxArea, "a.area::float8 <= $%d")
	}
	if len(filter.Statuses) > 0 {
		builder.add(filter.Statuses, "a.status = ANY($%d::text[])")
	}
	if len(filter.Types) > 0 {
		builder.add(filter.Types, "a.type = ANY($%d::text[])")
	}

	query := apartmentSelectColumns + "\nFROM apartments a"
	if len(builder.conditions) > 0 {
		separator := " AND "
		if filter.Logic == domain.FilterLogicOr {
			separator = " OR "
		}
		query += "\nWHERE " + strings.Join(builder.conditions, separator)
	}
	query += "\nORDER BY a.id"

	return query, builder.args
}
