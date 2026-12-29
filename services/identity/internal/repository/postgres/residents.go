package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	identity "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/domain"
)

const residentSelectColumns = `r.id, r.full_name, r.email, r.phone, r.age, r.gender, r.role, r.status, r.created_at`

// GetResidentByID returns one resident or ErrNotFound.
func (r *Repository) GetResidentByID(ctx context.Context, id int64) (*identity.Resident, error) {
	return r.getResidentByID(ctx, r.pool, id)
}

// GetResidentByUserID returns the resident of a user.
func (r *Repository) GetResidentByUserID(ctx context.Context, userID int64) (*identity.Resident, error) {
	row := r.pool.QueryRow(ctx,
		"SELECT "+residentSelectColumns+`
FROM residents r
JOIN users u ON u.resident_id = r.id
WHERE u.id = $1`, userID)
	resident, err := scanResident(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, identity.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan resident by user: %w", err)
	}
	apartments, err := r.apartmentsByResidentIDs(ctx, r.pool, []int64{resident.ID})
	if err != nil {
		return nil, err
	}
	resident.ApartmentNumbers = apartments[resident.ID]
	if resident.ApartmentNumbers == nil {
		resident.ApartmentNumbers = make([]string, 0)
	}
	return resident, nil
}

// ListResidents applies the internal filter contract.
func (r *Repository) ListResidents(ctx context.Context, filter identity.ResidentFilter) ([]identity.ResidentWithUser, error) {
	conditions, args := residentConditions(filter)
	if len(conditions) == 0 && filter.IsOR() {
		return make([]identity.ResidentWithUser, 0), nil
	}

	query := "SELECT " + residentSelectColumns + ", u.name, u.activation" + `
FROM residents r
LEFT JOIN users u ON u.resident_id = r.id`
	if len(conditions) > 0 {
		join := " AND "
		if filter.IsOR() {
			join = " OR "
		}
		query += " WHERE " + strings.Join(conditions, join)
	}
	query += " ORDER BY r.id"

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query residents: %w", err)
	}
	defer rows.Close()

	items := make([]identity.ResidentWithUser, 0)
	residentIDs := make([]int64, 0)
	for rows.Next() {
		var item identity.ResidentWithUser
		if err := rows.Scan(
			&item.Resident.ID,
			&item.Resident.FullName,
			&item.Resident.Email,
			&item.Resident.Phone,
			&item.Resident.Age,
			&item.Resident.Gender,
			&item.Resident.Role,
			&item.Resident.Status,
			&item.Resident.CreatedAt,
			&item.Username,
			&item.Activation,
		); err != nil {
			return nil, fmt.Errorf("scan resident list item: %w", err)
		}
		item.Resident.ApartmentNumbers = make([]string, 0)
		items = append(items, item)
		residentIDs = append(residentIDs, item.Resident.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate residents: %w", err)
	}

	apartments, err := r.apartmentsByResidentIDs(ctx, r.pool, residentIDs)
	if err != nil {
		return nil, err
	}
	for index := range items {
		if numbers := apartments[items[index].Resident.ID]; numbers != nil {
			items[index].Resident.ApartmentNumbers = numbers
		}
	}
	return items, nil
}

// GetResidentsByIDs returns existing residents ordered by ID.
func (r *Repository) GetResidentsByIDs(ctx context.Context, ids []int64) ([]identity.Resident, error) {
	if len(ids) == 0 {
		return make([]identity.Resident, 0), nil
	}
	rows, err := r.pool.Query(ctx,
		"SELECT "+residentSelectColumns+" FROM residents r WHERE r.id = ANY($1::bigint[]) ORDER BY r.id", ids)
	if err != nil {
		return nil, fmt.Errorf("query residents by ids: %w", err)
	}
	defer rows.Close()

	residents := make([]identity.Resident, 0)
	residentIDs := make([]int64, 0)
	for rows.Next() {
		resident, err := scanResident(rows)
		if err != nil {
			return nil, fmt.Errorf("scan resident by id: %w", err)
		}
		residents = append(residents, *resident)
		residentIDs = append(residentIDs, resident.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate residents by ids: %w", err)
	}

	apartments, err := r.apartmentsByResidentIDs(ctx, r.pool, residentIDs)
	if err != nil {
		return nil, err
	}
	for index := range residents {
		if numbers := apartments[residents[index].ID]; numbers != nil {
			residents[index].ApartmentNumbers = numbers
		}
	}
	return residents, nil
}

func (r *Repository) getResidentByID(ctx context.Context, q querier, id int64) (*identity.Resident, error) {
	resident, err := scanResident(q.QueryRow(ctx,
		"SELECT "+residentSelectColumns+" FROM residents r WHERE r.id = $1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, identity.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan resident: %w", err)
	}

	apartments, err := r.apartmentsByResidentIDs(ctx, q, []int64{resident.ID})
	if err != nil {
		return nil, err
	}
	resident.ApartmentNumbers = apartments[resident.ID]
	if resident.ApartmentNumbers == nil {
		resident.ApartmentNumbers = make([]string, 0)
	}
	return resident, nil
}

func (r *Repository) residentsByIDs(ctx context.Context, ids []int64) (map[int64]*identity.Resident, error) {
	result := make(map[int64]*identity.Resident, len(ids))
	if len(ids) == 0 {
		return result, nil
	}
	rows, err := r.pool.Query(ctx,
		"SELECT "+residentSelectColumns+" FROM residents r WHERE r.id = ANY($1::bigint[])", ids)
	if err != nil {
		return nil, fmt.Errorf("query resident batch: %w", err)
	}
	defer rows.Close()

	residentIDs := make([]int64, 0, len(ids))
	for rows.Next() {
		resident, err := scanResident(rows)
		if err != nil {
			return nil, fmt.Errorf("scan resident batch: %w", err)
		}
		result[resident.ID] = resident
		residentIDs = append(residentIDs, resident.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate resident batch: %w", err)
	}

	apartments, err := r.apartmentsByResidentIDs(ctx, r.pool, residentIDs)
	if err != nil {
		return nil, err
	}
	for id, resident := range result {
		if numbers := apartments[id]; numbers != nil {
			resident.ApartmentNumbers = numbers
		}
	}
	return result, nil
}

func (r *Repository) apartmentsByResidentIDs(ctx context.Context, q querier, ids []int64) (map[int64][]string, error) {
	result := make(map[int64][]string, len(ids))
	if len(ids) == 0 {
		return result, nil
	}
	rows, err := q.Query(ctx, `
SELECT resident_id, apartment_number
FROM resident_apartment_numbers
WHERE resident_id = ANY($1::bigint[])
ORDER BY resident_id, apartment_number`, ids)
	if err != nil {
		return nil, fmt.Errorf("query apartment numbers: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var residentID int64
		var number string
		if err := rows.Scan(&residentID, &number); err != nil {
			return nil, fmt.Errorf("scan apartment number: %w", err)
		}
		result[residentID] = append(result[residentID], number)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate apartment numbers: %w", err)
	}
	return result, nil
}

func scanResident(row pgx.Row) (*identity.Resident, error) {
	resident := identity.Resident{ApartmentNumbers: make([]string, 0)}
	if err := row.Scan(
		&resident.ID,
		&resident.FullName,
		&resident.Email,
		&resident.Phone,
		&resident.Age,
		&resident.Gender,
		&resident.Role,
		&resident.Status,
		&resident.CreatedAt,
	); err != nil {
		return nil, err
	}
	return &resident, nil
}

func residentConditions(filter identity.ResidentFilter) ([]string, []any) {
	conditions := make([]string, 0, 5)
	args := make([]any, 0, 5)
	add := func(template string, value any) {
		args = append(args, value)
		conditions = append(conditions, fmt.Sprintf(template, len(args)))
	}
	if filter.FullName != "" {
		add("r.full_name ILIKE '%%' || $%d || '%%'", filter.FullName)
	}
	if filter.Username != "" {
		add("u.name LIKE '%%' || $%d || '%%'", filter.Username)
	}
	if filter.Role != "" {
		add("u.role = $%d", filter.Role)
	}
	if filter.Status != "" {
		add("r.status = $%d", filter.Status)
	}
	if filter.Activation != nil {
		add("u.activation = $%d", *filter.Activation)
	}
	return conditions, args
}
