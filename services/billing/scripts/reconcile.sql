-- Billing database reconciliation checks.
--
-- READ-ONLY. Run after cmd/backfill:
--
--   psql "$BILLING_DATABASE_URL" -v ON_ERROR_STOP=1 -f scripts/reconcile.sql
--
-- The last row is SUMMARY: result = FAIL when any fail-severity check is
-- greater than zero. Example CI gate:
--
--   psql -At -F '|' -f scripts/reconcile.sql | grep -q '^SUMMARY|0|' || exit 1
--
-- The cross-database orphan-bill check (billing.apartment_number vs
-- property.apartments) is performed by cmd/backfill, not by this script.

WITH checks AS (
    SELECT 'bills_total' AS check_name, count(*)::numeric AS value, 'info' AS severity, ''::text AS detail
    FROM bills

    UNION ALL
    SELECT 'bills_sum_amount', COALESCE(sum(amount), 0), 'info', 'sum(bills.amount)'
    FROM bills

    UNION ALL
    SELECT 'bills_status_' || status, count(*)::numeric, 'info', 'sum(amount)=' || COALESCE(sum(amount), 0)::text
    FROM bills
    GROUP BY status

    UNION ALL
    SELECT 'fee_units_total', count(*)::numeric, 'info', 'apartment_fee_units rows with id=1'
    FROM apartment_fee_units
    WHERE id = 1

    UNION ALL
    SELECT 'duplicate_payment_reference_code', count(*)::numeric, 'fail',
           'payment_reference_code must be unique per bill; duplicated codes break payment matching'
    FROM (
        SELECT payment_reference_code
        FROM bills
        WHERE payment_reference_code IS NOT NULL
          AND payment_reference_code <> ''
        GROUP BY payment_reference_code
        HAVING count(*) > 1
    ) duplicates

    UNION ALL
    SELECT 'bills_without_apartment_number', count(*)::numeric, 'fail',
           'apartment_number is NOT NULL in the schema but must also be non-empty'
    FROM bills
    WHERE btrim(apartment_number) = ''

    UNION ALL
    SELECT 'bills_negative_amount', count(*)::numeric, 'warn',
           'negative bill amounts are usually data-entry errors'
    FROM bills
    WHERE amount < 0

    UNION ALL
    SELECT 'bills_id_sequence_next', count(*)::numeric, 'fail',
           'the next generated bill id must be greater than max(id); next = last_value + 1'
    FROM (
        SELECT 1
        WHERE COALESCE((
                  SELECT s.last_value + 1
                  FROM pg_sequences s
                  WHERE s.schemaname = current_schema()
                    AND s.sequencename = 'bills_id_seq'
              ), 0) <= COALESCE((SELECT max(id) FROM bills), 0)
    ) behind

    UNION ALL
    SELECT 'fee_unit_id_1_present', count(*)::numeric, 'fail',
           'apartment_fee_units id=1 is the singleton fee configuration'
    FROM (
        SELECT 1
        WHERE NOT EXISTS (SELECT 1 FROM apartment_fee_units WHERE id = 1)
    ) missing

    UNION ALL
    SELECT 'orphan_bills_cross_db', 0::numeric, 'info',
           'checked by cmd/backfill: billing.apartment_number vs property.apartments'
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
        count(*) FILTER (WHERE severity = 'fail' AND value > 0)::numeric,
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
