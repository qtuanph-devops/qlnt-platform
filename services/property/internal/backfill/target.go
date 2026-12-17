package backfill

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	dbMaxConns        = 4
	dbConnectTimeout  = 10 * time.Second
	dbMaxConnLifetime = time.Hour
)

// TargetState is the in-memory snapshot of the property database used to
// compute an exact idempotent diff before writing.
type TargetState struct {
	Apartments        map[int64]ApartmentRow
	Residents         map[int64]ResidentRow
	ActiveOccupancies map[MembershipKey]struct{}
}

// TargetCounts is a point-in-time count of the property tables.
type TargetCounts struct {
	Apartments        int64
	Residents         int64
	ActiveOccupancies int64
}

// Connect opens and verifies a pgx pool. The application name identifies the
// job in pg_stat_activity; the environment variable name is used in errors so
// credentials are never echoed.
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

// LoadTargetState reads all rows relevant to the backfill diff. The data set
// is expected to fit in memory for a one-shot migration; row writes are still
// batched.
func LoadTargetState(ctx context.Context, pool *pgxpool.Pool) (TargetState, error) {
	state := TargetState{
		Apartments:        make(map[int64]ApartmentRow),
		Residents:         make(map[int64]ResidentRow),
		ActiveOccupancies: make(map[MembershipKey]struct{}),
	}

	apartmentRows, err := pool.Query(ctx, `SELECT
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
		return TargetState{}, fmt.Errorf("query property apartments: %w", err)
	}
	for apartmentRows.Next() {
		var row ApartmentRow
		if err := apartmentRows.Scan(
			&row.ID,
			&row.ApartmentNumber,
			&row.RoomNumber,
			&row.Floor,
			&row.Area,
			&row.Status,
			&row.Type,
		); err != nil {
			apartmentRows.Close()
			return TargetState{}, fmt.Errorf("scan property apartment: %w", err)
		}
		state.Apartments[row.ID] = row
	}
	if err := apartmentRows.Err(); err != nil {
		apartmentRows.Close()
		return TargetState{}, fmt.Errorf("iterate property apartments: %w", err)
	}
	apartmentRows.Close()

	residentRows, err := pool.Query(ctx, `SELECT
	resident_id,
	full_name,
	email,
	phone,
	age,
	gender,
	role,
	status
FROM resident_projection
ORDER BY resident_id`)
	if err != nil {
		return TargetState{}, fmt.Errorf("query property resident projections: %w", err)
	}
	for residentRows.Next() {
		var row ResidentRow
		if err := residentRows.Scan(
			&row.ID,
			&row.FullName,
			&row.Email,
			&row.Phone,
			&row.Age,
			&row.Gender,
			&row.Role,
			&row.Status,
		); err != nil {
			residentRows.Close()
			return TargetState{}, fmt.Errorf("scan property resident projection: %w", err)
		}
		state.Residents[row.ID] = row
	}
	if err := residentRows.Err(); err != nil {
		residentRows.Close()
		return TargetState{}, fmt.Errorf("iterate property resident projections: %w", err)
	}
	residentRows.Close()

	occupancyRows, err := pool.Query(ctx, `SELECT apartment_id, resident_id
FROM apartment_occupancies
WHERE status = 'ACTIVE'`)
	if err != nil {
		return TargetState{}, fmt.Errorf("query property active occupancies: %w", err)
	}
	for occupancyRows.Next() {
		var key MembershipKey
		if err := occupancyRows.Scan(&key.ApartmentID, &key.ResidentID); err != nil {
			occupancyRows.Close()
			return TargetState{}, fmt.Errorf("scan property active occupancy: %w", err)
		}
		state.ActiveOccupancies[key] = struct{}{}
	}
	if err := occupancyRows.Err(); err != nil {
		occupancyRows.Close()
		return TargetState{}, fmt.Errorf("iterate property active occupancies: %w", err)
	}
	occupancyRows.Close()

	return state, nil
}

// CountTarget returns row counts used by the report.
func CountTarget(ctx context.Context, pool *pgxpool.Pool) (TargetCounts, error) {
	var counts TargetCounts
	err := pool.QueryRow(ctx, `SELECT
	(SELECT count(*) FROM apartments),
	(SELECT count(*) FROM resident_projection),
	(SELECT count(*) FROM apartment_occupancies WHERE status = 'ACTIVE')`).
		Scan(&counts.Apartments, &counts.Residents, &counts.ActiveOccupancies)
	if err != nil {
		return TargetCounts{}, fmt.Errorf("count property rows: %w", err)
	}
	return counts, nil
}

const upsertApartmentSQL = `INSERT INTO apartments (
	id, apartment_number, room_number, floor, area, status, type
) VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (id) DO UPDATE SET
	apartment_number = EXCLUDED.apartment_number,
	room_number = EXCLUDED.room_number,
	floor = EXCLUDED.floor,
	area = EXCLUDED.area,
	status = EXCLUDED.status,
	type = EXCLUDED.type,
	updated_at = now()
RETURNING (xmax = 0)`

const upsertResidentSQL = `INSERT INTO resident_projection (
	resident_id, full_name, email, phone, age, gender, status, role
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (resident_id) DO UPDATE SET
	full_name = EXCLUDED.full_name,
	email = EXCLUDED.email,
	phone = EXCLUDED.phone,
	age = EXCLUDED.age,
	gender = EXCLUDED.gender,
	status = EXCLUDED.status,
	role = EXCLUDED.role,
	updated_at = now()
RETURNING (xmax = 0)`

const insertOccupancySQL = `INSERT INTO apartment_occupancies (
	apartment_id, resident_id, start_date, status
) VALUES ($1, $2, CURRENT_DATE, 'ACTIVE')
ON CONFLICT DO NOTHING`

// UpsertApartments writes rows in batches and returns the number of inserted
// (not updated) rows.
func UpsertApartments(ctx context.Context, pool *pgxpool.Pool, rows []ApartmentRow, batchSize int) (int, error) {
	inserted := 0
	for start := 0; start < len(rows); start += batchSize {
		end := min(start+batchSize, len(rows))
		count, err := upsertApartmentChunk(ctx, pool, rows[start:end])
		inserted += count
		if err != nil {
			return inserted, err
		}
	}
	return inserted, nil
}

func upsertApartmentChunk(ctx context.Context, pool *pgxpool.Pool, rows []ApartmentRow) (int, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin apartment batch: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	batch := &pgx.Batch{}
	for _, row := range rows {
		batch.Queue(upsertApartmentSQL,
			row.ID,
			row.ApartmentNumber,
			row.RoomNumber,
			row.Floor,
			row.Area,
			row.Status,
			row.Type,
		)
	}

	results := tx.SendBatch(ctx, batch)
	inserted := 0
	for range rows {
		var isInsert bool
		if err := results.QueryRow().Scan(&isInsert); err != nil {
			_ = results.Close()
			return inserted, fmt.Errorf("upsert apartment: %w", err)
		}
		if isInsert {
			inserted++
		}
	}
	if err := results.Close(); err != nil {
		return inserted, fmt.Errorf("close apartment batch: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return inserted, fmt.Errorf("commit apartment batch: %w", err)
	}
	return inserted, nil
}

// UpsertResidents writes resident_projection rows in batches and returns the
// number of inserted (not updated) rows.
func UpsertResidents(ctx context.Context, pool *pgxpool.Pool, rows []ResidentRow, batchSize int) (int, error) {
	inserted := 0
	for start := 0; start < len(rows); start += batchSize {
		end := min(start+batchSize, len(rows))
		count, err := upsertResidentChunk(ctx, pool, rows[start:end])
		inserted += count
		if err != nil {
			return inserted, err
		}
	}
	return inserted, nil
}

func upsertResidentChunk(ctx context.Context, pool *pgxpool.Pool, rows []ResidentRow) (int, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin resident batch: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	batch := &pgx.Batch{}
	for _, row := range rows {
		batch.Queue(upsertResidentSQL,
			row.ID,
			row.FullName,
			row.Email,
			row.Phone,
			row.Age,
			row.Gender,
			row.Status,
			row.Role,
		)
	}

	results := tx.SendBatch(ctx, batch)
	inserted := 0
	for range rows {
		var isInsert bool
		if err := results.QueryRow().Scan(&isInsert); err != nil {
			_ = results.Close()
			return inserted, fmt.Errorf("upsert resident projection: %w", err)
		}
		if isInsert {
			inserted++
		}
	}
	if err := results.Close(); err != nil {
		return inserted, fmt.Errorf("close resident batch: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return inserted, fmt.Errorf("commit resident batch: %w", err)
	}
	return inserted, nil
}

// InsertActiveOccupancies inserts ACTIVE occupancies in batches. ON CONFLICT
// DO NOTHING relies on the partial unique index uq_occupancy_active, so a
// rerun never creates a duplicate ACTIVE membership. Returns inserted rows.
func InsertActiveOccupancies(ctx context.Context, pool *pgxpool.Pool, memberships []Membership, batchSize int) (int, error) {
	inserted := 0
	for start := 0; start < len(memberships); start += batchSize {
		end := min(start+batchSize, len(memberships))
		count, err := insertOccupancyChunk(ctx, pool, memberships[start:end])
		inserted += count
		if err != nil {
			return inserted, err
		}
	}
	return inserted, nil
}

func insertOccupancyChunk(ctx context.Context, pool *pgxpool.Pool, memberships []Membership) (int, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin occupancy batch: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	batch := &pgx.Batch{}
	for _, membership := range memberships {
		batch.Queue(insertOccupancySQL, membership.ApartmentID, membership.ResidentID)
	}

	results := tx.SendBatch(ctx, batch)
	inserted := 0
	for range memberships {
		tag, err := results.Exec()
		if err != nil {
			_ = results.Close()
			return inserted, fmt.Errorf("insert active occupancy: %w", err)
		}
		inserted += int(tag.RowsAffected())
	}
	if err := results.Close(); err != nil {
		return inserted, fmt.Errorf("close occupancy batch: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return inserted, fmt.Errorf("commit occupancy batch: %w", err)
	}
	return inserted, nil
}

// SyncIDSequence moves a BIGSERIAL sequence to max(id), so the next generated
// ID is max(id)+1 and copied IDs never collide with new inserts.
func SyncIDSequence(ctx context.Context, pool *pgxpool.Pool, table string, dryRun bool) (SequenceUpdate, error) {
	switch table {
	case "apartments", "apartment_occupancies":
	default:
		return SequenceUpdate{}, fmt.Errorf("refusing to sync sequence for unexpected table %q", table)
	}

	var maxID int64
	if err := pool.QueryRow(ctx, `SELECT COALESCE(MAX(id), 0) FROM `+table).Scan(&maxID); err != nil {
		return SequenceUpdate{}, fmt.Errorf("read max id from %s: %w", table, err)
	}

	update := SequenceUpdate{
		Table:     table,
		Column:    "id",
		MaxID:     maxID,
		NextValue: maxID + 1,
	}

	var sequence *string
	if err := pool.QueryRow(ctx, `SELECT pg_get_serial_sequence($1, 'id')`, table).Scan(&sequence); err != nil {
		return SequenceUpdate{}, fmt.Errorf("resolve sequence for %s: %w", table, err)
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

const sequenceHealthSQL = `SELECT
	COALESCE((SELECT MAX(id) FROM apartments), 0),
	COALESCE((
		SELECT s.last_value
		FROM pg_sequences s
		JOIN pg_class c ON c.relname = s.sequencename
		JOIN pg_namespace n ON n.oid = c.relnamespace AND n.nspname = s.schemaname
		WHERE c.oid = pg_get_serial_sequence('apartments', 'id')::regclass
	), 0),
	COALESCE((SELECT MAX(id) FROM apartment_occupancies), 0),
	COALESCE((
		SELECT s.last_value
		FROM pg_sequences s
		JOIN pg_class c ON c.relname = s.sequencename
		JOIN pg_namespace n ON n.oid = c.relnamespace AND n.nspname = s.schemaname
		WHERE c.oid = pg_get_serial_sequence('apartment_occupancies', 'id')::regclass
	), 0)`

// RunStructuralChecks validates the property database without comparing to
// core. These checks also work when run later against a live database.
func RunStructuralChecks(ctx context.Context, pool *pgxpool.Pool) ([]Check, error) {
	counts, err := CountTarget(ctx, pool)
	if err != nil {
		return nil, err
	}

	checks := []Check{
		{Name: "apartments_total", Status: CheckInfo, Count: counts.Apartments},
		{Name: "resident_projection_total", Status: CheckInfo, Count: counts.Residents},
		{Name: "active_occupancies_total", Status: CheckInfo, Count: counts.ActiveOccupancies},
	}

	duplicateNumbers, err := countRows(ctx, pool, `SELECT count(*) FROM (
	SELECT apartment_number
	FROM apartments
	GROUP BY apartment_number
	HAVING count(*) > 1
) duplicates`)
	if err != nil {
		return nil, err
	}
	checks = append(checks, Check{
		Name:   "duplicate_apartment_numbers",
		Status: failWhenPositive(duplicateNumbers),
		Count:  duplicateNumbers,
		Detail: "apartment_number must be unique; duplicates break number-based lookups",
	})

	orphanOccupancies, err := countRows(ctx, pool, `SELECT count(*)
FROM apartment_occupancies o
LEFT JOIN apartments a ON a.id = o.apartment_id
WHERE a.id IS NULL`)
	if err != nil {
		return nil, err
	}
	checks = append(checks, Check{
		Name:   "orphan_occupancies",
		Status: failWhenPositive(orphanOccupancies),
		Count:  orphanOccupancies,
		Detail: "occupancies whose apartment_id has no apartments row",
	})

	duplicateActive, err := countRows(ctx, pool, `SELECT count(*) FROM (
	SELECT apartment_id, resident_id
	FROM apartment_occupancies
	WHERE status = 'ACTIVE'
	GROUP BY apartment_id, resident_id
	HAVING count(*) > 1
) duplicates`)
	if err != nil {
		return nil, err
	}
	checks = append(checks, Check{
		Name:   "duplicate_active_occupancies",
		Status: failWhenPositive(duplicateActive),
		Count:  duplicateActive,
		Detail: "duplicate ACTIVE pairs (uq_occupancy_active is missing or bypassed)",
	})

	withoutProjection, err := countRows(ctx, pool, `SELECT count(*)
FROM apartment_occupancies o
LEFT JOIN resident_projection rp ON rp.resident_id = o.resident_id
WHERE o.status = 'ACTIVE' AND rp.resident_id IS NULL`)
	if err != nil {
		return nil, err
	}
	checks = append(checks, Check{
		Name:   "active_occupancies_without_projection",
		Status: warnWhenPositive(withoutProjection),
		Count:  withoutProjection,
		Detail: "active residents with no resident_projection; the public API skips them (decision D1)",
	})

	statusWithoutOccupancy, err := countRows(ctx, pool, `SELECT count(*)
FROM apartments a
WHERE a.status IN ('RENT', 'OCCUPIED')
  AND NOT EXISTS (
	SELECT 1 FROM apartment_occupancies o
	WHERE o.apartment_id = a.id AND o.status = 'ACTIVE'
)`)
	if err != nil {
		return nil, err
	}
	checks = append(checks, Check{
		Name:   "status_without_active_occupancy",
		Status: warnWhenPositive(statusWithoutOccupancy),
		Count:  statusWithoutOccupancy,
		Detail: "apartments marked RENT/OCCUPIED but with no ACTIVE occupancy",
	})

	unusedProjections, err := countRows(ctx, pool, `SELECT count(*)
FROM resident_projection rp
WHERE NOT EXISTS (
	SELECT 1 FROM apartment_occupancies o
	WHERE o.resident_id = rp.resident_id AND o.status = 'ACTIVE'
)`)
	if err != nil {
		return nil, err
	}
	checks = append(checks, Check{
		Name:   "projections_without_active_occupancy",
		Status: CheckInfo,
		Count:  unusedProjections,
		Detail: "projections not linked to any ACTIVE occupancy (expected after data changes)",
	})

	var apartmentsMaxID, apartmentsLastValue, occupanciesMaxID, occupanciesLastValue int64
	if err := pool.QueryRow(ctx, sequenceHealthSQL).Scan(
		&apartmentsMaxID,
		&apartmentsLastValue,
		&occupanciesMaxID,
		&occupanciesLastValue,
	); err != nil {
		return nil, fmt.Errorf("check id sequences: %w", err)
	}
	behind := make([]string, 0, 2)
	if apartmentsLastValue < apartmentsMaxID {
		behind = append(behind, "apartments")
	}
	if occupanciesLastValue < occupanciesMaxID {
		behind = append(behind, "apartment_occupancies")
	}
	checks = append(checks, Check{
		Name:   "id_sequences_behind",
		Status: warnWhenPositive(int64(len(behind))),
		Count:  int64(len(behind)),
		Detail: joinOrNone(behind, "sequence last_value is below max(id)"),
	})

	return checks, nil
}

func countRows(ctx context.Context, pool *pgxpool.Pool, query string) (int64, error) {
	var count int64
	if err := pool.QueryRow(ctx, query).Scan(&count); err != nil {
		return 0, fmt.Errorf("reconciliation query failed: %w", err)
	}
	return count, nil
}

func failWhenPositive(count int64) CheckStatus {
	if count > 0 {
		return CheckFail
	}
	return CheckPass
}

func warnWhenPositive(count int64) CheckStatus {
	if count > 0 {
		return CheckWarn
	}
	return CheckPass
}

func joinOrNone(items []string, prefix string) string {
	if len(items) == 0 {
		return ""
	}
	return prefix + ": " + strings.Join(items, ", ")
}
