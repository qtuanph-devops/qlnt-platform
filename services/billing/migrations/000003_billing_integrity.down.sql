DROP INDEX IF EXISTS uq_payments_manual_succeeded;

ALTER TABLE billing_requests
  DROP CONSTRAINT IF EXISTS uq_billing_requests_request_type;

ALTER TABLE billing_requests
  DROP COLUMN IF EXISTS bill_id;

ALTER TABLE payments
  DROP CONSTRAINT IF EXISTS payments_bill_id_fkey;

ALTER TABLE payments
  ADD CONSTRAINT payments_bill_id_fkey
  FOREIGN KEY (bill_id) REFERENCES bills(id) ON DELETE CASCADE;
