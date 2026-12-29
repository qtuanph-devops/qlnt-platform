-- Notification service initial schema.
--
-- notifications is the per-resident inbox. source_event_id is nullable for
-- admin-created rows and unique (when present) for outbox consumer idempotency.
-- manual_notifications stores the audience as a JSONB array of resident IDs.
-- notification_batches stores the admin's current batch selection for 30
-- minutes; Identity never owns this table.

CREATE TABLE notifications (
  id BIGSERIAL PRIMARY KEY,
  resident_id BIGINT NOT NULL,
  message TEXT NOT NULL,
  link_header TEXT,
  link_api TEXT,
  is_read BOOLEAN NOT NULL DEFAULT false,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  source_event_id TEXT
);

CREATE UNIQUE INDEX uq_notifications_source_event_id
  ON notifications(source_event_id)
  WHERE source_event_id IS NOT NULL;

CREATE INDEX idx_notifications_resident_created
  ON notifications(resident_id, created_at DESC, id DESC);

CREATE INDEX idx_notifications_resident_unread
  ON notifications(resident_id)
  WHERE is_read = false;

CREATE TABLE manual_notifications (
  id BIGSERIAL PRIMARY KEY,
  message TEXT NOT NULL,
  resident_ids JSONB NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_manual_notifications_created_at
  ON manual_notifications(created_at DESC, id DESC);

CREATE TABLE notification_batches (
  admin_username TEXT PRIMARY KEY,
  user_ids JSONB NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  expires_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_notification_batches_expires_at
  ON notification_batches(expires_at);
