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

const (
	dbMaxConns        = 4
	dbConnectTimeout  = 10 * time.Second
	dbMaxConnLifetime = time.Hour
)

// TargetCounts is a point-in-time count of the billing tables.
type TargetCounts struct {
	Bills    int64
	FeeUnits int64
}

// Connect opens and verifies a pgx pool. The application name identifies the
// job in pg_stat_activity; the environment variable name is used in errors so
// credentials are never echoed. Timezone is pinned to UTC so TIMESTAMP and
// TIMESTAMPTZ values compare deterministically.
func Connect(ctx context.Context, databaseURL, applicationName, envName string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", envName, err)
	}

	cfg.MaxConns = dbMaxConns
	cfg.MinConns = 0
	cfg.MaxConnLifetime = dbMaxConnLifetime
	if cfg.ConnConfig.RuntimeParams == nil {
		cfg.ConnConfig.RuntimeParams = make(map[string]string)
	}
	cfg.ConnConfig.RuntimeParams["application_name"] = applicationName
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pool for %s: %w", envName, err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, dbConnectTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping %s: %w", envName, err)
	}
	return pool, nil
}

// LoadTargetState reads all bills and the singleton fee unit. The data set is
// expected to fit in memory for a one-shot migration; row writes are still
// batched.
func LoadTargetState(ctx context.Context, pool *pgxpool.Pool) (TargetState, error) {
	state := TargetState{
		Bills: make(map[int64]BillRow),
	}

	rows, err := pool.Query(ctx, `SELECT
	id,
	apartment_number,
	apartment_id,
	bill_type,
	amount::text,
	due_date,
	description,
	status,
	created_at,
	qr_code_url,
	transaction_id,
	last_check_time,
	payment_error,
	payment_reference_code,
	invoice_id
FROM bills
ORDER BY id`)
	if err != nil {
		return TargetState{}, fmt.Errorf("query billing bills: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			row        BillRow
			amountText string
		)
		if err := rows.Scan(
			&row.ID,
			&row.ApartmentNumber,
			&row.ApartmentID,
			&row.BillType,
			&amountText,
			&row.DueDate,
			&row.Description,
			&row.Status,
			&row.CreatedAt,
			&row.QRCodeURL,
			&row.TransactionID,
			&row.LastCheckTime,
			&row.PaymentError,
			&row.PaymentReferenceCode,
			&row.InvoiceID,
		); err != nil {
			return TargetState{}, fmt.Errorf("scan billing bill: %w", err)
		}
		amount, err := decimal.NewFromString(amountText)
		if err != nil {
			return TargetState{}, fmt.Errorf("parse billing bill %d amount %q: %w", row.ID, amountText, err)
		}
		row.Amount = amount
		state.Bills[row.ID] = row
	}
	if err := rows.Err(); err != nil {
		return TargetState{}, fmt.Errorf("iterate billing bills: %w", err)
	}

	feeUnit, err := loadTargetFeeUnit(ctx, pool)
	if err != nil {
		return TargetState{}, err
	}
	state.FeeUnit = feeUnit

	return state, nil
}

func loadTargetFeeUnit(ctx context.Context, pool *pgxpool.Pool) (*FeeUnitRow, error) {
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
		return nil, fmt.Errorf("query billing fee unit: %w", err)
	}
	return &row, nil
}

// CountTarget returns row counts used by the report.
func CountTarget(ctx context.Context, pool *pgxpool.Pool) (TargetCounts, error) {
	var counts TargetCounts
	err := pool.QueryRow(ctx, `SELECT
	(SELECT count(*) FROM bills),
	(SELECT count(*) FROM apartment_fee_units WHERE id = 1)`).
		Scan(&counts.Bills, &counts.FeeUnits)
	if err != nil {
		return TargetCounts{}, fmt.Errorf("count billing rows: %w", err)
	}
	return counts, nil
}

// LoadTargetTotals returns bill counts, amount sum and status breakdown used by
// reconciliation and the report.
func LoadTargetTotals(ctx context.Context, pool *pgxpool.Pool) (Totals, error) {
	totals := Totals{
		ByStatus: make([]StatusTotal, 0),
	}

	var sumText string
	if err := pool.QueryRow(ctx, `SELECT
	count(*),
	COALESCE(sum(amount), 0)::text
FROM bills`).Scan(&totals.Bills, &sumText); err != nil {
		return Totals{}, fmt.Errorf("count billing bills: %w", err)
	}
	sum, err := decimal.NewFromString(sumText)
	if err != nil {
		return Totals{}, fmt.Errorf("parse billing amount sum %q: %w", sumText, err)
	}
	totals.SumAmount = sum

	var feeUnits int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM apartment_fee_units WHERE id = 1`).Scan(&feeUnits); err != nil {
		return Totals{}, fmt.Errorf("count billing fee units: %w", err)
	}
	totals.FeeUnits = feeUnits

	rows, err := pool.Query(ctx, `SELECT
	status,
	count(*),
	COALESCE(sum(amount), 0)::text
FROM bills
GROUP BY status
ORDER BY status`)
	if err != nil {
		return Totals{}, fmt.Errorf("query billing status totals: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			item     StatusTotal
			amount   string
			status   string
			countVal int64
		)
		if err := rows.Scan(&status, &countVal, &amount); err != nil {
			return Totals{}, fmt.Errorf("scan billing status total: %w", err)
		}
		parsed, err := decimal.NewFromString(amount)
		if err != nil {
			return Totals{}, fmt.Errorf("parse billing status amount %q: %w", amount, err)
		}
		item.Status = status
		item.Count = countVal
		item.Amount = parsed
		totals.ByStatus = append(totals.ByStatus, item)
	}
	if err := rows.Err(); err != nil {
		return Totals{}, fmt.Errorf("iterate billing status totals: %w", err)
	}
	return totals, nil
}

// LoadPropertyApartmentNumbers reads apartment_number from the property service
// database. It is only called when PROPERTY_DATABASE_URL (or
// PROPERTY_SERVICE_DATABASE_URL) is configured.
func LoadPropertyApartmentNumbers(ctx context.Context, pool *pgxpool.Pool) (map[string]struct{}, error) {
	rows, err := pool.Query(ctx, `SELECT apartment_number FROM apartments ORDER BY apartment_number`)
	if err != nil {
		return nil, fmt.Errorf("query property apartments: %w", err)
	}
	defer rows.Close()

	numbers := make(map[string]struct{})
	for rows.Next() {
		var number string
		if err := rows.Scan(&number); err != nil {
			return nil, fmt.Errorf("scan property apartment number: %w", err)
		}
		numbers[number] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate property apartments: %w", err)
	}
	return numbers, nil
}

// FindOrphanBills returns bills whose apartment_number is absent from the
// property database, grouped by number.
func FindOrphanBills(ctx context.Context, pool *pgxpool.Pool, knownNumbers map[string]struct{}) ([]OrphanBill, error) {
	rows, err := pool.Query(ctx, `SELECT apartment_number, count(*)
FROM bills
GROUP BY apartment_number
ORDER BY apartment_number`)
	if err != nil {
		return nil, fmt.Errorf("query billing apartment numbers: %w", err)
	}
	defer rows.Close()

	orphans := make([]OrphanBill, 0)
	for rows.Next() {
		var (
			number string
			count  int64
		)
		if err := rows.Scan(&number, &count); err != nil {
			return nil, fmt.Errorf("scan billing apartment number: %w", err)
		}
		if _, ok := knownNumbers[number]; !ok {
			orphans = append(orphans, OrphanBill{ApartmentNumber: number, Count: count})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate billing apartment numbers: %w", err)
	}
	return orphans, nil
}

const upsertBillSQL = `INSERT INTO bills (
	id,
	apartment_number,
	apartment_id,
	bill_type,
	amount,
	due_date,
	description,
	status,
	created_at,
	qr_code_url,
	transaction_id,
	last_check_time,
	payment_error,
	payment_reference_code,
	invoice_id
) VALUES (
	$1, $2, $3, $4, $5::numeric, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15
)
ON CONFLICT (id) DO UPDATE SET
	apartment_number = EXCLUDED.apartment_number,
	apartment_id = COALESCE(bills.apartment_id, EXCLUDED.apartment_id),
	bill_type = EXCLUDED.bill_type,
	amount = EXCLUDED.amount,
	due_date = EXCLUDED.due_date,
	description = EXCLUDED.description,
	status = EXCLUDED.status,
	created_at = EXCLUDED.created_at,
	qr_code_url = EXCLUDED.qr_code_url,
	transaction_id = EXCLUDED.transaction_id,
	last_check_time = EXCLUDED.last_check_time,
	payment_error = EXCLUDED.payment_error,
	payment_reference_code = EXCLUDED.payment_reference_code,
	invoice_id = EXCLUDED.invoice_id,
	version = bills.version + 1
RETURNING (xmax = 0)`

// UpsertBills writes rows in batches and returns the number of inserted (not
// updated) rows.
func UpsertBills(ctx context.Context, pool *pgxpool.Pool, rows []BillRow, batchSize int) (int, error) {
	inserted := 0
	for start := 0; start < len(rows); start += batchSize {
		end := min(start+batchSize, len(rows))
		count, err := upsertBillChunk(ctx, pool, rows[start:end])
		inserted += count
		if err != nil {
			return inserted, err
		}
	}
	return inserted, nil
}

func upsertBillChunk(ctx context.Context, pool *pgxpool.Pool, rows []BillRow) (int, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin bill batch: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	batch := &pgx.Batch{}
	for _, row := range rows {
		batch.Queue(upsertBillSQL,
			row.ID,
			row.ApartmentNumber,
			row.ApartmentID,
			row.BillType,
			row.Amount.StringFixed(2),
			row.DueDate,
			row.Description,
			row.Status,
			row.CreatedAt,
			row.QRCodeURL,
			row.TransactionID,
			row.LastCheckTime,
			row.PaymentError,
			row.PaymentReferenceCode,
			row.InvoiceID,
		)
	}

	results := tx.SendBatch(ctx, batch)
	inserted := 0
	for range rows {
		var isInsert bool
		if err := results.QueryRow().Scan(&isInsert); err != nil {
			_ = results.Close()
			return inserted, fmt.Errorf("upsert bill: %w", err)
		}
		if isInsert {
			inserted++
		}
	}
	if err := results.Close(); err != nil {
		return inserted, fmt.Errorf("close bill batch: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return inserted, fmt.Errorf("commit bill batch: %w", err)
	}
	return inserted, nil
}

const upsertFeeUnitSQL = `INSERT INTO apartment_fee_units (
	id,
	apartment_price_per_m2,
	service_fee_per_m2,
	motorbike_parking_fee_by_month,
	motorbike_parking_fee_by_hour,
	car_parking_fee_by_month,
	car_parking_fee_by_hour,
	water_fee_per_m3,
	electricity_fee_per_kwh,
	updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, now())
ON CONFLICT (id) DO UPDATE SET
	apartment_price_per_m2 = EXCLUDED.apartment_price_per_m2,
	service_fee_per_m2 = EXCLUDED.service_fee_per_m2,
	motorbike_parking_fee_by_month = EXCLUDED.motorbike_parking_fee_by_month,
	motorbike_parking_fee_by_hour = EXCLUDED.motorbike_parking_fee_by_hour,
	car_parking_fee_by_month = EXCLUDED.car_parking_fee_by_month,
	car_parking_fee_by_hour = EXCLUDED.car_parking_fee_by_hour,
	water_fee_per_m3 = EXCLUDED.water_fee_per_m3,
	electricity_fee_per_kwh = EXCLUDED.electricity_fee_per_kwh,
	updated_at = now()`

// UpsertFeeUnit writes the singleton fee unit.
func UpsertFeeUnit(ctx context.Context, pool *pgxpool.Pool, row FeeUnitRow) error {
	if _, err := pool.Exec(ctx, upsertFeeUnitSQL,
		row.ID,
		row.ApartmentPricePerM2,
		row.ServiceFeePerM2,
		row.MotorbikeParkingFeeByMonth,
		row.MotorbikeParkingFeeByHour,
		row.CarParkingFeeByMonth,
		row.CarParkingFeeByHour,
		row.WaterFeePerM3,
		row.ElectricityFeePerKWh,
	); err != nil {
		return fmt.Errorf("upsert fee unit: %w", err)
	}
	return nil
}

// SyncIDSequence moves bills_id_seq to max(id), so the next generated ID is
// max(id)+1 and copied IDs never collide with new inserts.
func SyncIDSequence(ctx context.Context, pool *pgxpool.Pool, dryRun bool) (SequenceUpdate, error) {
	var maxID int64
	if err := pool.QueryRow(ctx, `SELECT COALESCE(MAX(id), 0) FROM bills`).Scan(&maxID); err != nil {
		return SequenceUpdate{}, fmt.Errorf("read max bill id: %w", err)
	}

	update := SequenceUpdate{
		Table:     "bills",
		Column:    "id",
		MaxID:     maxID,
		NextValue: maxID + 1,
	}

	var sequence *string
	if err := pool.QueryRow(ctx, `SELECT pg_get_serial_sequence('bills', 'id')`).Scan(&sequence); err != nil {
		return SequenceUpdate{}, fmt.Errorf("resolve bills.id sequence: %w", err)
	}
	if sequence == nil || *sequence == "" {
		update.Skipped = true
		update.Detail = "no serial/identity sequence found"
		return update, nil
	}
	update.Sequence = *sequence

	if dryRun {
		update.Detail = "dry run: sequence not changed"
		return update, nil
	}

	if _, err := pool.Exec(ctx,
		`SELECT setval($1::text::regclass, GREATEST($2::bigint, 1), $2::bigint > 0)`,
		*sequence, maxID,
	); err != nil {
		return update, fmt.Errorf("set sequence %s: %w", *sequence, err)
	}
	update.Applied = true
	return update, nil
}

// ReadBillSequence reports whether the next generated bill ID is greater than
// max(id).
func ReadBillSequence(ctx context.Context, pool *pgxpool.Pool) (IDSequenceState, error) {
	state := IDSequenceState{}
	if err := pool.QueryRow(ctx, `SELECT COALESCE(MAX(id), 0) FROM bills`).Scan(&state.MaxID); err != nil {
		return IDSequenceState{}, fmt.Errorf("read max bill id: %w", err)
	}

	var sequence *string
	if err := pool.QueryRow(ctx, `SELECT pg_get_serial_sequence('bills', 'id')`).Scan(&sequence); err != nil {
		return IDSequenceState{}, fmt.Errorf("resolve bills.id sequence: %w", err)
	}
	if sequence == nil || *sequence == "" {
		state.Missing = true
		state.Behind = state.MaxID > 0
		return state, nil
	}
	state.Sequence = *sequence

	quoted, err := quoteQualifiedIdentifier(*sequence)
	if err != nil {
		return IDSequenceState{}, err
	}
	if err := pool.QueryRow(ctx, `SELECT last_value, is_called FROM `+quoted).
		Scan(&state.LastValue, &state.IsCalled); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			state.Missing = true
			state.Behind = state.MaxID > 0
			return state, nil
		}
		return IDSequenceState{}, fmt.Errorf("read sequence %s state: %w", *sequence, err)
	}

	state.NextValue = state.LastValue
	if state.IsCalled {
		state.NextValue = state.LastValue + 1
	}
	state.Behind = state.NextValue <= state.MaxID
	return state, nil
}

// CountDuplicateReferences returns payment_reference_code groups used by more
// than one bill. NULL and empty codes are ignored.
func CountDuplicateReferences(ctx context.Context, pool *pgxpool.Pool) ([]DuplicateReference, error) {
	rows, err := pool.Query(ctx, `SELECT
	payment_reference_code,
	array_agg(id ORDER BY id)
FROM bills
WHERE payment_reference_code IS NOT NULL
  AND payment_reference_code <> ''
GROUP BY payment_reference_code
HAVING count(*) > 1
ORDER BY payment_reference_code`)
	if err != nil {
		return nil, fmt.Errorf("query duplicate payment reference codes: %w", err)
	}
	defer rows.Close()

	duplicates := make([]DuplicateReference, 0)
	for rows.Next() {
		var (
			code string
			ids  []int64
		)
		if err := rows.Scan(&code, &ids); err != nil {
			return nil, fmt.Errorf("scan duplicate payment reference code: %w", err)
		}
		duplicates = append(duplicates, DuplicateReference{PaymentReferenceCode: code, BillIDs: ids})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate duplicate payment reference codes: %w", err)
	}
	return duplicates, nil
}

// FeeUnitExists reports whether the singleton row is present.
func FeeUnitExists(ctx context.Context, pool *pgxpool.Pool) (bool, error) {
	var exists bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM apartment_fee_units WHERE id = 1)`).Scan(&exists); err != nil {
		return false, fmt.Errorf("check fee unit: %w", err)
	}
	return exists, nil
}

// quoteQualifiedIdentifier safely quotes the sequence name returned by
// pg_get_serial_sequence (for example "public.bills_id_seq").
func quoteQualifiedIdentifier(name string) (string, error) {
	parts := strings.Split(name, ".")
	switch len(parts) {
	case 1:
		return pgx.Identifier{parts[0]}.Sanitize(), nil
	case 2:
		return pgx.Identifier{parts[0], parts[1]}.Sanitize(), nil
	default:
		return "", fmt.Errorf("unexpected sequence identifier %q", name)
	}
}
