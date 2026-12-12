-- Dead-letter queue for Billing outbox events that exhausted retries.
-- event_id is unique so replay after a worker restart updates the existing row
-- instead of creating duplicates.

CREATE TABLE notification_dead_letters (
  id BIGSERIAL PRIMARY KEY,
  event_id BIGINT NOT NULL,
  payload JSONB NOT NULL,
  last_error TEXT NOT NULL,
  attempts INTEGER NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX uq_notification_dead_letters_event_id
  ON notification_dead_letters(event_id);

CREATE INDEX idx_notification_dead_letters_created_at
  ON notification_dead_letters(created_at DESC, id DESC);
