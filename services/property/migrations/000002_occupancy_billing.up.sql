-- Durable first-occupancy billing signal.
--
-- billing_status is PENDING only while the initial bills for a first occupancy
-- have not been acknowledged by billing. Existing rows (including seed/backfill
-- data) are treated as already billed via the DONE default. Ordinary occupancy
-- writes never reset a row from DONE back to PENDING; only inserting a brand
-- new first ACTIVE occupancy does that.

ALTER TABLE apartment_occupancies
  ADD COLUMN billing_status VARCHAR(20) NOT NULL DEFAULT 'DONE';

CREATE INDEX idx_occupancy_billing_pending
  ON apartment_occupancies(resident_id)
  WHERE status = 'ACTIVE' AND billing_status = 'PENDING';
