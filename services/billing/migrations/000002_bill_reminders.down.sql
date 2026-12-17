DROP INDEX IF EXISTS idx_bills_unpaid_due_date;

ALTER TABLE bills
  DROP COLUMN IF EXISTS reminder_sent_on;
