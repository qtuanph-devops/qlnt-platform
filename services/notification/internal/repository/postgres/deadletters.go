package postgres

import (
	"context"
	"fmt"

	domain "github.com/qtuanph-devops/qlnt-platform/services/notification/internal/domain"
)

// RecordDeadLetter persists an outbox event that exhausted its retries. The
// upsert keeps the row idempotent if the same event is replayed after a crash.
func (s *Store) RecordDeadLetter(ctx context.Context, deadLetter domain.DeadLetter) error {
	payload := deadLetter.Payload
	if len(payload) == 0 {
		payload = []byte("null")
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO notification_dead_letters
		(event_id, payload, last_error, attempts, created_at)
		VALUES ($1, $2::jsonb, $3, $4, now())
		ON CONFLICT (event_id) DO UPDATE
		SET payload = EXCLUDED.payload,
		    last_error = EXCLUDED.last_error,
		    attempts = EXCLUDED.attempts,
		    created_at = now()`,
		deadLetter.EventID,
		string(payload),
		deadLetter.LastError,
		deadLetter.Attempts,
	); err != nil {
		return fmt.Errorf("record notification dead letter: %w", err)
	}
	return nil
}
