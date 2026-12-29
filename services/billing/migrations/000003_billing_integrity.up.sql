-- Billing integrity fixes.
--
-- 1. Payment ledger rows must survive bill deletion; deleting a bill with
--    payments is rejected instead of cascading.
-- 2. Billing idempotency records are scoped by request type and remember the
--    bill they settled.
-- 3. A bill can have at most one successful MANUAL payment.

ALTER TABLE payments
  DROP CONSTRAINT IF EXISTS payments_bill_id_fkey;

ALTER TABLE payments
  ADD CONSTRAINT payments_bill_id_fkey
  FOREIGN KEY (bill_id) REFERENCES bills(id) ON DELETE RESTRICT;

ALTER TABLE billing_requests
  ADD COLUMN bill_id BIGINT NULL;

ALTER TABLE billing_requests
  ADD CONSTRAINT uq_billing_requests_request_type
  UNIQUE (request_id, request_type);

CREATE UNIQUE INDEX uq_payments_manual_succeeded
  ON payments (bill_id)
  WHERE provider = 'MANUAL' AND status = 'SUCCEEDED';
