package postgres

import (
	"context"
	"fmt"
	"time"

	domain "github.com/qtuanph-devops/qlnt-platform/services/billing/internal/domain"
)

// PendingOutbox returns unpublished events ordered by ID.
func (r *Repository) PendingOutbox(ctx context.Context, limit int) ([]domain.OutboxEvent, error) {
	rows, err := r.pool.Query(ctx, `SELECT
	id,
	aggregate_type,
	aggregate_id,
	event_type,
	payload,
	created_at
FROM outbox_events
WHERE published_at IS NULL
ORDER BY id
LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("query pending outbox events: %w", err)
	}
	defer rows.Close()

	events := make([]domain.OutboxEvent, 0)
	for rows.Next() {
		var (
			event   domain.OutboxEvent
			payload []byte
			created time.Time
		)
		if err := rows.Scan(
			&event.ID,
			&event.AggregateType,
			&event.AggregateID,
			&event.Type,
			&payload,
			&created,
		); err != nil {
			return nil, fmt.Errorf("scan outbox event: %w", err)
		}
		event.Payload = payload
		event.CreatedAt = created
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate outbox events: %w", err)
	}
	return events, nil
}

// AckOutbox marks one event published. The first call sets published_at; later
// calls keep the original timestamp and still succeed.
func (r *Repository) AckOutbox(ctx context.Context, id int64) error {
	tag, err := r.pool.Exec(ctx, `UPDATE outbox_events
SET published_at = COALESCE(published_at, now())
WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("ack outbox event: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}
