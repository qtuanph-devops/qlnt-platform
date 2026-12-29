DROP INDEX IF EXISTS idx_occupancy_billing_pending;

ALTER TABLE apartment_occupancies
  DROP COLUMN IF EXISTS billing_status;
