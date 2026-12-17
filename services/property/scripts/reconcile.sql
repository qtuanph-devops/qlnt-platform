-- Property database reconciliation checks.
--
-- READ-ONLY. Run after cmd/backfill:
--
--   psql "$PROPERTY_DATABASE_URL" -v ON_ERROR_STOP=1 -f scripts/reconcile.sql
--
-- The last row is SUMMARY: result = FAIL when any fail-severity check is
-- greater than zero. Example CI gate:
--
--   psql -At -F '|' -f scripts/reconcile.sql | grep -q '^SUMMARY|0|' || exit 1

WITH checks AS (
    SELECT 'apartments_total' AS check_name, count(*) AS value, 'info' AS severity, ''::text AS detail
    FROM apartments

    UNION ALL
    SELECT 'resident_projection_total', count(*), 'info', ''
    FROM resident_projection

    UNION ALL
    SELECT 'active_occupancies_total', count(*), 'info', ''
    FROM apartment_occupancies
    WHERE status = 'ACTIVE'

    UNION ALL
    SELECT 'duplicate_apartment_numbers', count(*), 'fail',
           'apartment_number must be unique; duplicates break number-based lookups'
    FROM (
        SELECT apartment_number
        FROM apartments
        GROUP BY apartment_number
        HAVING count(*) > 1
    ) duplicates

    UNION ALL
    SELECT 'orphan_occupancies', count(*), 'fail',
           'occupancies whose apartment_id has no apartments row'
    FROM apartment_occupancies o
    LEFT JOIN apartments a ON a.id = o.apartment_id
    WHERE a.id IS NULL

    UNION ALL
    SELECT 'duplicate_active_occupancies', count(*), 'fail',
           'duplicate ACTIVE pairs; uq_occupancy_active is missing or bypassed'
    FROM (
        SELECT apartment_id, resident_id
        FROM apartment_occupancies
        WHERE status = 'ACTIVE'
        GROUP BY apartment_id, resident_id
        HAVING count(*) > 1
    ) duplicates

    UNION ALL
    SELECT 'active_occupancies_without_projection', count(*), 'warn',
           'active residents with no resident_projection; public API skips them (decision D1)'
    FROM apartment_occupancies o
    LEFT JOIN resident_projection rp ON rp.resident_id = o.resident_id
    WHERE o.status = 'ACTIVE' AND rp.resident_id IS NULL

    UNION ALL
    SELECT 'status_without_active_occupancy', count(*), 'warn',
           'apartments marked RENT/OCCUPIED with no ACTIVE occupancy'
    FROM apartments a
    WHERE a.status IN ('RENT', 'OCCUPIED')
      AND NOT EXISTS (
          SELECT 1
          FROM apartment_occupancies o
          WHERE o.apartment_id = a.id AND o.status = 'ACTIVE'
      )

    UNION ALL
    SELECT 'projections_without_active_occupancy', count(*), 'info',
           'projections not linked to any ACTIVE occupancy (expected after data changes)'
    FROM resident_projection rp
    WHERE NOT EXISTS (
        SELECT 1
        FROM apartment_occupancies o
        WHERE o.resident_id = rp.resident_id AND o.status = 'ACTIVE'
    )

    UNION ALL
    SELECT 'id_sequences_behind', count(*), 'warn',
           'sequence last_value is below max(id); the Go tool uses pg_get_serial_sequence and reports names in its log'
    FROM (
        SELECT 'apartments' AS table_name
        WHERE COALESCE((
                  SELECT s.last_value
                  FROM pg_sequences s
                  WHERE s.schemaname = current_schema()
                    AND s.sequencename = 'apartments_id_seq'
              ), 0) < COALESCE((SELECT max(id) FROM apartments), 0)
        UNION ALL
        SELECT 'apartment_occupancies'
        WHERE COALESCE((
                  SELECT s.last_value
                  FROM pg_sequences s
                  WHERE s.schemaname = current_schema()
                    AND s.sequencename = 'apartment_occupancies_id_seq'
              ), 0) < COALESCE((SELECT max(id) FROM apartment_occupancies), 0)
    ) behind
)
, results AS (
    SELECT
        check_name,
        value,
        severity,
        detail,
        CASE WHEN severity = 'fail' AND value > 0 THEN 'FAIL' ELSE 'OK' END AS result
    FROM checks
    UNION ALL
    SELECT
        'SUMMARY',
        count(*) FILTER (WHERE severity = 'fail' AND value > 0),
        'fail',
        'number of failing checks; must be 0 before cutover',
        CASE WHEN count(*) FILTER (WHERE severity = 'fail' AND value > 0) > 0 THEN 'FAIL' ELSE 'OK' END
    FROM checks
)
SELECT check_name, value, severity, detail, result
FROM results
ORDER BY
    CASE check_name WHEN 'SUMMARY' THEN 1 ELSE 0 END,
    CASE severity WHEN 'fail' THEN 0 WHEN 'warn' THEN 1 ELSE 2 END,
    check_name;
