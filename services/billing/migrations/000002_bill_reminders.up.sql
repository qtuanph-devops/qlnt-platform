-- Track the last day a due-soon reminder was emitted for each bill.
-- The reminder job selects UNPAID bills due in five days and stamps this
-- column in the same transaction as the bill.due-soon outbox event.

ALTER TABLE bills
  ADD COLUMN reminder_sent_on DATE NULL;

CREATE INDEX idx_bills_unpaid_due_date
  ON bills (due_date)
  WHERE status = 'UNPAID';
