-- Core database preflight checks for the property backfill.
--
-- READ-ONLY. Safe to run against bluemoon_db at any time.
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
  AND table_name IN (
    'apartments',
    'residents',
    'apartment_residents',
    'resident_apartment_numbers'
  )
ORDER BY table_name;

\echo '== missing required columns (must be empty) =='
WITH required(table_name, column_name) AS (
    VALUES
        ('apartments', 'id'),
        ('apartments', 'apartment_number'),
        ('apartments', 'room_number'),
        ('apartments', 'floor'),
        ('apartments', 'area'),
        ('apartments', 'status'),
        ('apartments', 'type'),
        ('residents', 'id'),
        ('residents', 'full_name'),
        ('residents', 'email'),
        ('residents', 'phone'),
        ('residents', 'age'),
        ('residents', 'gender'),
        ('residents', 'role'),
        ('residents', 'status'),
        ('apartment_residents', 'apartment_id'),
        ('apartment_residents', 'resident_id'),
        ('resident_apartment_numbers', 'resident_id'),
        ('resident_apartment_numbers', 'apartment_number')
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
SELECT 'apartments' AS entity, count(*) AS rows FROM apartments
UNION ALL
SELECT 'residents', count(*) FROM residents
UNION ALL
SELECT 'apartment_residents', count(*) FROM apartment_residents
UNION ALL
SELECT 'resident_apartment_numbers', count(*) FROM resident_apartment_numbers
ORDER BY entity;

\echo '== duplicate apartment numbers (must be empty) =='
SELECT apartment_number, count(*) AS rows
FROM apartments
GROUP BY apartment_number
HAVING count(*) > 1
ORDER BY apartment_number;

\echo '== duplicate membership rows (deduplicated by the job) =='
SELECT 'apartment_residents' AS source, apartment_id, resident_id, count(*) AS rows
FROM apartment_residents
GROUP BY apartment_id, resident_id
HAVING count(*) > 1
UNION ALL
SELECT 'resident_apartment_numbers', NULL, resident_id, count(*) AS rows
FROM resident_apartment_numbers
GROUP BY resident_id, apartment_number
HAVING count(*) > 1
ORDER BY source, resident_id
LIMIT 100;

\echo '== memberships referencing a missing apartment or resident =='
SELECT 'apartment_residents.apartment_id' AS issue, ar.apartment_id, ar.resident_id, NULL::text AS apartment_number
FROM apartment_residents ar
LEFT JOIN apartments a ON a.id = ar.apartment_id
WHERE a.id IS NULL
UNION ALL
SELECT 'apartment_residents.resident_id', ar.apartment_id, ar.resident_id, NULL::text
FROM apartment_residents ar
LEFT JOIN residents r ON r.id = ar.resident_id
WHERE r.id IS NULL
UNION ALL
SELECT 'resident_apartment_numbers.resident_id', NULL, ran.resident_id, ran.apartment_number
FROM resident_apartment_numbers ran
LEFT JOIN residents r ON r.id = ran.resident_id
WHERE r.id IS NULL
ORDER BY issue, resident_id
LIMIT 100;

\echo '== resident numbers that do not resolve to an apartment (must be empty) =='
SELECT DISTINCT ran.resident_id, ran.apartment_number
FROM resident_apartment_numbers ran
LEFT JOIN apartments a ON a.apartment_number = ran.apartment_number
WHERE a.id IS NULL
ORDER BY ran.resident_id, ran.apartment_number
LIMIT 100;

\echo '== residents whose two membership sources disagree (job unions them) =='
WITH by_apartment AS (
    SELECT resident_id, array_agg(DISTINCT apartment_id ORDER BY apartment_id) AS apartment_ids
    FROM apartment_residents
    GROUP BY resident_id
),
by_number AS (
    SELECT ran.resident_id, array_agg(DISTINCT a.id ORDER BY a.id) AS apartment_ids
    FROM resident_apartment_numbers ran
    JOIN apartments a ON a.apartment_number = ran.apartment_number
    GROUP BY ran.resident_id
)
SELECT COALESCE(by_apartment.resident_id, by_number.resident_id) AS resident_id,
       by_apartment.apartment_ids AS from_apartment_residents,
       by_number.apartment_ids AS from_resident_numbers
FROM by_apartment
FULL JOIN by_number USING (resident_id)
WHERE by_apartment.apartment_ids IS DISTINCT FROM by_number.apartment_ids
ORDER BY resident_id
LIMIT 100;
