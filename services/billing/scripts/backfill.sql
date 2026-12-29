-- Core database preflight checks for the billing backfill.
--
-- READ-ONLY. Safe to run against bluemoon_db at any time:
--
--   psql "$CORE_DATABASE_URL" -v ON_ERROR_STOP=1 -f scripts/backfill.sql
--
-- The actual copy is performed by cmd/backfill because it spans two
-- databases. This script verifies the legacy schema and surfaces data-quality
-- problems before the job runs.

\echo '== required tables =='
SELECT table_name
FROM information_schema.tables
WHERE table_schema = ANY (current_schemas(false))
  AND table_name IN ('bills', 'apartment_fee_units', 'apartments')
ORDER BY table_name;

\echo '== missing required columns (must be empty) =='
WITH required(table_name, column_name) AS (
    VALUES
        ('bills', 'id'),
        ('bills', 'apartment_number'),
        ('bills', 'bill_type'),
        ('bills', 'amount'),
        ('bills', 'due_date'),
        ('bills', 'description'),
        ('bills', 'status'),
        ('bills', 'created_at'),
        ('bills', 'qr_code_url'),
        ('bills', 'transaction_id'),
        ('bills', 'last_check_time'),
        ('bills', 'payment_error'),
        ('bills', 'payment_reference_code'),
        ('bills', 'invoice_id'),
        ('apartment_fee_units', 'id'),
        ('apartment_fee_units', 'apartment_price_per_m2'),
        ('apartment_fee_units', 'service_fee_per_m2'),
        ('apartment_fee_units', 'motorbike_parking_fee_by_month'),
        ('apartment_fee_units', 'motorbike_parking_fee_by_hour'),
        ('apartment_fee_units', 'car_parking_fee_by_month'),
        ('apartment_fee_units', 'car_parking_fee_by_hour'),
        ('apartment_fee_units', 'water_fee_per_m3'),
        ('apartment_fee_units', 'electricity_fee_per_kwh')
),
present AS (
    SELECT table_name, column_name
    FROM information_schema.columns
    WHERE table_schema = ANY (current_schemas(false))
)
SELECT required.table_name, required.column_name
FROM required
LEFT JOIN present
       ON present.table_name = required.table_name
      AND present.column_name = required.column_name
WHERE present.column_name IS NULL
ORDER BY required.table_name, required.column_name;

\echo '== row counts =='
SELECT 'bills' AS entity, count(*) AS rows FROM bills
UNION ALL
SELECT 'apartment_fee_units', count(*) FROM apartment_fee_units
ORDER BY entity;

\echo '== bills amount totals =='
SELECT
    count(*) AS bills,
    count(due_date) AS with_due_date,
    COALESCE(sum(amount), 0) AS total_amount,
    min(amount) AS min_amount,
    max(amount) AS max_amount
FROM bills;

\echo '== bills by status =='
SELECT status, count(*) AS rows, COALESCE(sum(amount), 0) AS total_amount
FROM bills
GROUP BY status
ORDER BY status;

\echo '== bills by type =='
SELECT bill_type, count(*) AS rows, COALESCE(sum(amount), 0) AS total_amount
FROM bills
GROUP BY bill_type
ORDER BY bill_type;

\echo '== bills with NULL created_at (the job uses the Unix epoch) =='
SELECT count(*) AS rows
FROM bills
WHERE created_at IS NULL;

\echo '== duplicate payment_reference_code (must be empty) =='
SELECT payment_reference_code, count(*) AS rows
FROM bills
WHERE payment_reference_code IS NOT NULL
  AND payment_reference_code <> ''
GROUP BY payment_reference_code
HAVING count(*) > 1
ORDER BY payment_reference_code;

\echo '== bills whose amount does not fit NUMERIC(14,2) (must be empty) =='
SELECT id, amount
FROM bills
WHERE abs(amount) >= 1000000000000
ORDER BY id;

\echo '== bills whose amount is rounded to NUMERIC(14,2) =='
SELECT id, amount, round(amount::numeric, 2) AS rounded_amount
FROM bills
WHERE amount::numeric <> round(amount::numeric, 2)
ORDER BY id
LIMIT 100;

\echo '== invalid status or bill_type (must be empty) =='
SELECT id, status, bill_type
FROM bills
WHERE status NOT IN ('UNPAID', 'PAID')
   OR bill_type NOT IN ('FIXED_COST', 'SERVICE_COST', 'CONTRIBUTION', 'ELECTRICITY', 'WATER', 'OTHER')
ORDER BY id;

SELECT (to_regclass('apartments') IS NOT NULL) AS has_apartments \gset
\if :has_apartments
\echo '== bills whose apartment_number has no apartments row (job still copies them) =='
SELECT b.apartment_number, count(*) AS rows
FROM bills b
LEFT JOIN apartments a ON a.apartment_number = b.apartment_number
WHERE a.id IS NULL
GROUP BY b.apartment_number
ORDER BY b.apartment_number;
\endif

\echo '== apartment fee unit id=1 =='
SELECT id,
       apartment_price_per_m2,
       service_fee_per_m2,
       motorbike_parking_fee_by_month,
       motorbike_parking_fee_by_hour,
       car_parking_fee_by_month,
       car_parking_fee_by_hour,
       water_fee_per_m3,
       electricity_fee_per_kwh
FROM apartment_fee_units
WHERE id = 1;

\echo '== core bills id sequence (informational; next = last_value + 1) =='
SELECT
    COALESCE((SELECT max(id) FROM bills), 0) AS max_id,
    COALESCE((
        SELECT s.last_value + 1
        FROM pg_sequences s
        WHERE s.schemaname = current_schema()
          AND s.sequencename = 'bills_id_seq'
    ), 0) AS next_id;
