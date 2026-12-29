package backfill

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// schemaRequirement describes the minimum core/property objects the job needs.
// Columns that are intentionally not copied (for example apartments.bill_ids)
// are not required.
type schemaRequirement struct {
	Table   string
	Columns []string
}

var coreSchemaRequirements = []schemaRequirement{
	{Table: "apartments", Columns: []string{"id", "apartment_number", "room_number", "floor", "area", "status", "type"}},
	{Table: "residents", Columns: []string{"id", "full_name", "email", "phone", "age", "gender", "role", "status"}},
	{Table: "apartment_residents", Columns: []string{"apartment_id", "resident_id"}},
	{Table: "resident_apartment_numbers", Columns: []string{"resident_id", "apartment_number"}},
}

var propertySchemaRequirements = []schemaRequirement{
	{Table: "apartments", Columns: []string{"id", "apartment_number", "room_number", "floor", "area", "status", "type"}},
	{Table: "resident_projection", Columns: []string{"resident_id", "full_name", "email", "phone", "age", "gender", "role", "status"}},
	{Table: "apartment_occupancies", Columns: []string{"apartment_id", "resident_id", "status"}},
}

// CheckSourceSchema verifies that the core database contains the tables and
// columns the job reads. It fails with an actionable error instead of a
// generic SQL error when an older environment is missing a column.
func CheckSourceSchema(ctx context.Context, pool *pgxpool.Pool) error {
	return checkSchema(ctx, pool, "core (CORE_DATABASE_URL)", coreSchemaRequirements)
}

// CheckTargetSchema verifies that property migrations have been applied.
func CheckTargetSchema(ctx context.Context, pool *pgxpool.Pool) error {
	return checkSchema(ctx, pool, "property (PROPERTY_DATABASE_URL)", propertySchemaRequirements)
}

func checkSchema(ctx context.Context, pool *pgxpool.Pool, label string, requirements []schemaRequirement) error {
	rows, err := pool.Query(ctx, `SELECT table_name, column_name
FROM information_schema.columns
WHERE table_schema = ANY (current_schemas(false))`)
	if err != nil {
		return fmt.Errorf("inspect %s schema: %w", label, err)
	}
	defer rows.Close()

	present := make(map[string]map[string]struct{}, len(requirements))
	for rows.Next() {
		var table, column string
		if err := rows.Scan(&table, &column); err != nil {
			return fmt.Errorf("scan %s schema column: %w", label, err)
		}
		columns, ok := present[table]
		if !ok {
			columns = make(map[string]struct{})
			present[table] = columns
		}
		columns[column] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate %s schema columns: %w", label, err)
	}

	var missingTables, missingColumns []string
	for _, requirement := range requirements {
		columns, exists := present[requirement.Table]
		if !exists {
			missingTables = append(missingTables, requirement.Table)
			continue
		}
		for _, column := range requirement.Columns {
			if _, ok := columns[column]; !ok {
				missingColumns = append(missingColumns, requirement.Table+"."+column)
			}
		}
	}

	if len(missingTables) == 0 && len(missingColumns) == 0 {
		return nil
	}

	parts := make([]string, 0, 2)
	if len(missingTables) > 0 {
		parts = append(parts, "tables ["+strings.Join(missingTables, ", ")+"]")
	}
	if len(missingColumns) > 0 {
		parts = append(parts, "columns ["+strings.Join(missingColumns, ", ")+"]")
	}
	return fmt.Errorf("%s schema is missing required %s; check that the expected schema/DDL is applied", label, strings.Join(parts, " and "))
}

// LoadCoreApartments reads the copied apartment columns ordered by ID.
func LoadCoreApartments(ctx context.Context, pool *pgxpool.Pool) ([]ApartmentRow, error) {
	rows, err := pool.Query(ctx, `SELECT
	id,
	apartment_number,
	room_number,
	floor,
	area::float8,
	status::text,
	type::text
FROM apartments
ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("query core apartments: %w", err)
	}
	defer rows.Close()

	apartments := make([]ApartmentRow, 0)
	for rows.Next() {
		var row ApartmentRow
		if err := rows.Scan(
			&row.ID,
			&row.ApartmentNumber,
			&row.RoomNumber,
			&row.Floor,
			&row.Area,
			&row.Status,
			&row.Type,
		); err != nil {
			return nil, fmt.Errorf("scan core apartment: %w", err)
		}
		apartments = append(apartments, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate core apartments: %w", err)
	}
	return apartments, nil
}

// LoadCoreResidents reads the resident profile columns projected into
// resident_projection.
func LoadCoreResidents(ctx context.Context, pool *pgxpool.Pool) ([]ResidentRow, error) {
	rows, err := pool.Query(ctx, `SELECT
	id,
	full_name,
	email,
	phone,
	age,
	gender,
	role::text,
	status::text
FROM residents
ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("query core residents: %w", err)
	}
	defer rows.Close()

	residents := make([]ResidentRow, 0)
	for rows.Next() {
		var row ResidentRow
		if err := rows.Scan(
			&row.ID,
			&row.FullName,
			&row.Email,
			&row.Phone,
			&row.Age,
			&row.Gender,
			&row.Role,
			&row.Status,
		); err != nil {
			return nil, fmt.Errorf("scan core resident: %w", err)
		}
		residents = append(residents, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate core residents: %w", err)
	}
	return residents, nil
}

// LoadCoreApartmentResidents reads core.apartment_residents.
func LoadCoreApartmentResidents(ctx context.Context, pool *pgxpool.Pool) ([]SourceMembership, error) {
	rows, err := pool.Query(ctx, `SELECT apartment_id, resident_id
FROM apartment_residents
ORDER BY apartment_id, resident_id`)
	if err != nil {
		return nil, fmt.Errorf("query core apartment_residents: %w", err)
	}
	defer rows.Close()

	memberships := make([]SourceMembership, 0)
	for rows.Next() {
		var row SourceMembership
		if err := rows.Scan(&row.ApartmentID, &row.ResidentID); err != nil {
			return nil, fmt.Errorf("scan core apartment_residents row: %w", err)
		}
		memberships = append(memberships, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate core apartment_residents: %w", err)
	}
	return memberships, nil
}

// LoadCoreResidentApartmentNumbers reads core.resident_apartment_numbers.
func LoadCoreResidentApartmentNumbers(ctx context.Context, pool *pgxpool.Pool) ([]NumberMembership, error) {
	rows, err := pool.Query(ctx, `SELECT resident_id, apartment_number
FROM resident_apartment_numbers
ORDER BY resident_id, apartment_number`)
	if err != nil {
		return nil, fmt.Errorf("query core resident_apartment_numbers: %w", err)
	}
	defer rows.Close()

	memberships := make([]NumberMembership, 0)
	for rows.Next() {
		var row NumberMembership
		if err := rows.Scan(&row.ResidentID, &row.ApartmentNumber); err != nil {
			return nil, fmt.Errorf("scan core resident_apartment_numbers row: %w", err)
		}
		memberships = append(memberships, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate core resident_apartment_numbers: %w", err)
	}
	return memberships, nil
}
