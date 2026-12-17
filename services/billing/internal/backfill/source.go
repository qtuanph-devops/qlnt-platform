package backfill

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

// schemaRequirement describes the minimum core/billing objects the job needs.
// Columns that are intentionally not copied are not required.
type schemaRequirement struct {
	Table   string
	Columns []string
}

var coreSchemaRequirements = []schemaRequirement{
	{Table: "bills", Columns: []string{
		"id",
		"apartment_number",
		"bill_type",
		"amount",
		"due_date",
		"description",
		"status",
		"created_at",
		"qr_code_url",
		"transaction_id",
		"last_check_time",
		"payment_error",
		"payment_reference_code",
		"invoice_id",
	}},
	{Table: "apartment_fee_units", Columns: []string{
		"id",
		"apartment_price_per_m2",
		"service_fee_per_m2",
		"motorbike_parking_fee_by_month",
		"motorbike_parking_fee_by_hour",
		"car_parking_fee_by_month",
		"car_parking_fee_by_hour",
		"water_fee_per_m3",
		"electricity_fee_per_kwh",
	}},
}

var billingSchemaRequirements = []schemaRequirement{
	{Table: "bills", Columns: []string{
		"id",
		"apartment_number",
		"apartment_id",
		"bill_type",
		"amount",
		"due_date",
		"description",
		"status",
		"created_at",
		"qr_code_url",
		"transaction_id",
		"last_check_time",
		"payment_error",
		"payment_reference_code",
		"invoice_id",
	}},
	{Table: "apartment_fee_units", Columns: []string{
		"id",
		"apartment_price_per_m2",
		"service_fee_per_m2",
		"motorbike_parking_fee_by_month",
		"motorbike_parking_fee_by_hour",
		"car_parking_fee_by_month",
		"car_parking_fee_by_hour",
		"water_fee_per_m3",
		"electricity_fee_per_kwh",
	}},
}

// CheckSourceSchema verifies that the core database contains the tables and
// columns the job reads.
func CheckSourceSchema(ctx context.Context, pool *pgxpool.Pool) error {
	return checkSchema(ctx, pool, "core (CORE_DATABASE_URL)", coreSchemaRequirements)
}

// CheckTargetSchema verifies that billing migrations have been applied.
func CheckTargetSchema(ctx context.Context, pool *pgxpool.Pool) error {
	return checkSchema(ctx, pool, "billing (target database)", billingSchemaRequirements)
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

// LoadCoreBills reads the copied bill columns ordered by ID.
//
// Core stores created_at/last_check_time as TIMESTAMP WITHOUT TIME ZONE. The
// legacy data is treated as UTC, matching the parity rows already present in
// qlnt_billing. A NULL created_at is replaced with the Unix epoch so the
// required target column can be filled deterministically; the count is reported.
func LoadCoreBills(ctx context.Context, pool *pgxpool.Pool) ([]BillRow, SourceStats, error) {
	rows, err := pool.Query(ctx, `SELECT
	id,
	apartment_number,
	bill_type,
	amount::text,
	due_date,
	description,
	status,
	created_at AT TIME ZONE 'UTC',
	qr_code_url,
	transaction_id,
	last_check_time AT TIME ZONE 'UTC',
	payment_error,
	payment_reference_code,
	invoice_id
FROM bills
ORDER BY id`)
	if err != nil {
		return nil, SourceStats{}, fmt.Errorf("query core bills: %w", err)
	}
	defer rows.Close()

	bills := make([]BillRow, 0)
	var stats SourceStats
	for rows.Next() {
		var (
			row        BillRow
			amountText string
			createdAt  *time.Time
		)
		if err := rows.Scan(
			&row.ID,
			&row.ApartmentNumber,
			&row.BillType,
			&amountText,
			&row.DueDate,
			&row.Description,
			&row.Status,
			&createdAt,
			&row.QRCodeURL,
			&row.TransactionID,
			&row.LastCheckTime,
			&row.PaymentError,
			&row.PaymentReferenceCode,
			&row.InvoiceID,
		); err != nil {
			return nil, SourceStats{}, fmt.Errorf("scan core bill: %w", err)
		}

		amount, err := decimal.NewFromString(amountText)
		if err != nil {
			return nil, SourceStats{}, fmt.Errorf("parse core bill %d amount %q: %w", row.ID, amountText, err)
		}
		row.Amount = amount

		if createdAt == nil {
			row.CreatedAt = time.Unix(0, 0).UTC()
			stats.MissingCreatedAt++
		} else {
			row.CreatedAt = createdAt.UTC()
		}
		bills = append(bills, row)
	}
	if err := rows.Err(); err != nil {
		return nil, SourceStats{}, fmt.Errorf("iterate core bills: %w", err)
	}
	return bills, stats, nil
}

// LoadCoreFeeUnit reads the singleton fee unit when core has it.
func LoadCoreFeeUnit(ctx context.Context, pool *pgxpool.Pool) (*FeeUnitRow, error) {
	var row FeeUnitRow
	err := pool.QueryRow(ctx, `SELECT
	id,
	apartment_price_per_m2,
	service_fee_per_m2,
	motorbike_parking_fee_by_month,
	motorbike_parking_fee_by_hour,
	car_parking_fee_by_month,
	car_parking_fee_by_hour,
	water_fee_per_m3,
	electricity_fee_per_kwh
FROM apartment_fee_units
WHERE id = 1`).Scan(
		&row.ID,
		&row.ApartmentPricePerM2,
		&row.ServiceFeePerM2,
		&row.MotorbikeParkingFeeByMonth,
		&row.MotorbikeParkingFeeByHour,
		&row.CarParkingFeeByMonth,
		&row.CarParkingFeeByHour,
		&row.WaterFeePerM3,
		&row.ElectricityFeePerKWh,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("query core fee unit: %w", err)
	}
	return &row, nil
}

// LoadCoreApartmentIDs optionally resolves apartment_number -> apartments.id
// from core. The apartments table is not required: when it is absent the map is
// empty and billing.apartment_id stays NULL for new rows.
func LoadCoreApartmentIDs(ctx context.Context, pool *pgxpool.Pool) (map[string]int64, bool, error) {
	var exists bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (
	SELECT 1
	FROM information_schema.tables
	WHERE table_schema = ANY (current_schemas(false))
	  AND table_name = 'apartments'
)`).Scan(&exists); err != nil {
		return nil, false, fmt.Errorf("check core apartments table: %w", err)
	}
	if !exists {
		return map[string]int64{}, false, nil
	}

	rows, err := pool.Query(ctx, `SELECT apartment_number, id
FROM apartments
ORDER BY id`)
	if err != nil {
		return nil, true, fmt.Errorf("query core apartment ids: %w", err)
	}
	defer rows.Close()

	ids := make(map[string]int64)
	for rows.Next() {
		var number string
		var id int64
		if err := rows.Scan(&number, &id); err != nil {
			return nil, true, fmt.Errorf("scan core apartment id: %w", err)
		}
		// First row wins if core violates the unique apartment_number rule.
		if _, seen := ids[number]; !seen {
			ids[number] = id
		}
	}
	if err := rows.Err(); err != nil {
		return nil, true, fmt.Errorf("iterate core apartment ids: %w", err)
	}
	return ids, true, nil
}
