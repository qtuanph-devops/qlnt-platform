// Package postgres implements the notification store with pgx.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	domain "github.com/qtuanph-devops/qlnt-platform/services/notification/internal/domain"
)

const notificationColumns = `
	id,
	resident_id,
	message,
	link_header,
	link_api,
	is_read,
	created_at,
	source_event_id`

// Store is the pgx-backed notification store.
type Store struct {
	pool *pgxpool.Pool
}

// New creates a notification store.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

var _ domain.Store = (*Store)(nil)

// CreateNotificationIdempotent inserts a notification unless its source event
// ID already exists, then returns the stored row.
func (s *Store) CreateNotificationIdempotent(
	ctx context.Context,
	input domain.CreateNotificationInput,
) (domain.Notification, bool, error) {
	row := s.pool.QueryRow(ctx, `INSERT INTO notifications
		(resident_id, message, link_header, link_api, is_read, created_at, source_event_id)
		VALUES ($1, $2, $3, $4, false, now(), $5)
		ON CONFLICT (source_event_id) WHERE source_event_id IS NOT NULL DO NOTHING
		RETURNING`+notificationColumns,
		input.ResidentID,
		input.Message,
		input.LinkHeader,
		input.LinkAPI,
		input.SourceEventID,
	)
	notification, err := scanNotification(row)
	if err == nil {
		return notification, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return domain.Notification{}, false, fmt.Errorf("insert notification: %w", err)
	}

	row = s.pool.QueryRow(ctx,
		`SELECT`+notificationColumns+` FROM notifications WHERE source_event_id = $1`,
		*input.SourceEventID,
	)
	notification, err = scanNotification(row)
	if err != nil {
		return domain.Notification{}, false, fmt.Errorf("load notification by source event: %w", err)
	}
	return notification, false, nil
}

// CreateManual stores the resident inbox rows and the manual broadcast in one
// transaction.
func (s *Store) CreateManual(
	ctx context.Context,
	message string,
	residentIDs []int64,
) (domain.ManualNotification, error) {
	var manual domain.ManualNotification
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		if err := insertNotificationsTx(ctx, tx, residentIDs, message); err != nil {
			return err
		}
		var err error
		manual, err = insertManualTx(ctx, tx, message, residentIDs)
		return err
	})
	if err != nil {
		return domain.ManualNotification{}, fmt.Errorf("create manual notification: %w", err)
	}
	return manual, nil
}

// CompleteBatch removes the exact batch snapshot and writes the notification
// audience in one transaction. An empty audience still consumes the batch.
func (s *Store) CompleteBatch(
	ctx context.Context,
	batch domain.NotificationBatch,
	message string,
	residentIDs []int64,
	now time.Time,
) error {
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM notification_batches
			WHERE admin_username = $1
			  AND created_at = $2
			  AND expires_at > $3`,
			batch.AdminUsername, batch.CreatedAt, now,
		)
		if err != nil {
			return fmt.Errorf("delete notification batch: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return classifyBatchMismatch(ctx, tx, batch.AdminUsername, now)
		}
		if len(residentIDs) == 0 {
			return nil
		}
		if err := insertNotificationsTx(ctx, tx, residentIDs, message); err != nil {
			return err
		}
		_, err = insertManualTx(ctx, tx, message, residentIDs)
		return err
	})
	if err != nil {
		return fmt.Errorf("complete notification batch: %w", err)
	}
	return nil
}

// classifyBatchMismatch explains why the snapshot delete matched no row.
func classifyBatchMismatch(ctx context.Context, tx pgx.Tx, adminUsername string, now time.Time) error {
	var expiresAt time.Time
	err := tx.QueryRow(ctx, `SELECT expires_at
		FROM notification_batches
		WHERE admin_username = $1`, adminUsername).Scan(&expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrBatchChanged
	}
	if err != nil {
		return fmt.Errorf("inspect notification batch: %w", err)
	}
	if !expiresAt.After(now) {
		return domain.ErrBatchExpired
	}
	return domain.ErrBatchChanged
}

// ListManual returns manual broadcasts ordered by ID.
func (s *Store) ListManual(ctx context.Context) ([]domain.ManualNotification, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, message, resident_ids, created_at
		FROM manual_notifications
		ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("query manual notifications: %w", err)
	}
	defer rows.Close()

	items := make([]domain.ManualNotification, 0)
	for rows.Next() {
		item, err := scanManual(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate manual notifications: %w", err)
	}
	return items, nil
}

// ListByResident returns the resident inbox newest first.
func (s *Store) ListByResident(ctx context.Context, residentID int64) ([]domain.Notification, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT`+notificationColumns+`
		FROM notifications
		WHERE resident_id = $1
		ORDER BY created_at DESC, id DESC`,
		residentID,
	)
	if err != nil {
		return nil, fmt.Errorf("query resident notifications: %w", err)
	}
	defer rows.Close()

	items := make([]domain.Notification, 0)
	for rows.Next() {
		item, err := scanNotification(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate resident notifications: %w", err)
	}
	return items, nil
}

// MarkAllRead marks every notification of one resident as read.
func (s *Store) MarkAllRead(ctx context.Context, residentID int64) error {
	if _, err := s.pool.Exec(ctx,
		`UPDATE notifications SET is_read = true
		WHERE resident_id = $1 AND is_read = false`,
		residentID,
	); err != nil {
		return fmt.Errorf("mark notifications read: %w", err)
	}
	return nil
}

// MarkRead marks one owned notification as read.
func (s *Store) MarkRead(ctx context.Context, notificationID, residentID int64) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE notifications SET is_read = true
		WHERE id = $1 AND resident_id = $2`,
		notificationID, residentID,
	)
	if err != nil {
		return fmt.Errorf("mark notification read: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// Delete removes one owned notification.
func (s *Store) Delete(ctx context.Context, notificationID, residentID int64) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM notifications WHERE id = $1 AND resident_id = $2`,
		notificationID, residentID,
	)
	if err != nil {
		return fmt.Errorf("delete notification: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// UpsertBatch replaces one admin batch selection.
func (s *Store) UpsertBatch(
	ctx context.Context,
	adminUsername string,
	userIDs []int64,
	expiresAt time.Time,
) error {
	raw, err := json.Marshal(userIDs)
	if err != nil {
		return fmt.Errorf("marshal batch user ids: %w", err)
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO notification_batches
		(admin_username, user_ids, created_at, expires_at)
		VALUES ($1, $2::jsonb, now(), $3)
		ON CONFLICT (admin_username) DO UPDATE
		SET user_ids = EXCLUDED.user_ids,
		    created_at = EXCLUDED.created_at,
		    expires_at = EXCLUDED.expires_at`,
		adminUsername, string(raw), expiresAt,
	); err != nil {
		return fmt.Errorf("upsert notification batch: %w", err)
	}
	return nil
}

// GetActiveBatch returns one unexpired batch selection. A row that exists but
// has expired returns ErrBatchExpired so the admin gets a clear message.
func (s *Store) GetActiveBatch(
	ctx context.Context,
	adminUsername string,
	now time.Time,
) (*domain.NotificationBatch, error) {
	var batch domain.NotificationBatch
	var raw []byte
	err := s.pool.QueryRow(ctx, `SELECT admin_username, user_ids, created_at, expires_at
		FROM notification_batches
		WHERE admin_username = $1`,
		adminUsername,
	).Scan(&batch.AdminUsername, &raw, &batch.CreatedAt, &batch.ExpiresAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrBatchNotFound
		}
		return nil, fmt.Errorf("query notification batch: %w", err)
	}
	if !batch.ExpiresAt.After(now) {
		return nil, domain.ErrBatchExpired
	}
	if err := json.Unmarshal(raw, &batch.UserIDs); err != nil {
		return nil, fmt.Errorf("decode notification batch users: %w", err)
	}
	if batch.UserIDs == nil {
		batch.UserIDs = make([]int64, 0)
	}
	return &batch, nil
}

func (s *Store) withTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

func insertNotificationsTx(ctx context.Context, tx pgx.Tx, residentIDs []int64, message string) error {
	if len(residentIDs) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `INSERT INTO notifications
		(resident_id, message, is_read, created_at)
		SELECT unnest($1::bigint[]), $2, false, now()`,
		residentIDs, message,
	); err != nil {
		return fmt.Errorf("insert resident notifications: %w", err)
	}
	return nil
}

func insertManualTx(
	ctx context.Context,
	tx pgx.Tx,
	message string,
	residentIDs []int64,
) (domain.ManualNotification, error) {
	raw, err := json.Marshal(residentIDs)
	if err != nil {
		return domain.ManualNotification{}, fmt.Errorf("marshal resident ids: %w", err)
	}

	var manual domain.ManualNotification
	var stored []byte
	err = tx.QueryRow(ctx, `INSERT INTO manual_notifications (message, resident_ids, created_at)
		VALUES ($1, $2::jsonb, now())
		RETURNING id, message, resident_ids, created_at`,
		message, string(raw),
	).Scan(&manual.ID, &manual.Message, &stored, &manual.CreatedAt)
	if err != nil {
		return domain.ManualNotification{}, fmt.Errorf("insert manual notification: %w", err)
	}
	if err := json.Unmarshal(stored, &manual.ResidentIDs); err != nil {
		return domain.ManualNotification{}, fmt.Errorf("decode manual notification residents: %w", err)
	}
	if manual.ResidentIDs == nil {
		manual.ResidentIDs = make([]int64, 0)
	}
	return manual, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanNotification(row rowScanner) (domain.Notification, error) {
	var item domain.Notification
	if err := row.Scan(
		&item.ID,
		&item.ResidentID,
		&item.Message,
		&item.LinkHeader,
		&item.LinkAPI,
		&item.IsRead,
		&item.CreatedAt,
		&item.SourceEventID,
	); err != nil {
		return domain.Notification{}, err
	}
	return item, nil
}

func scanManual(row rowScanner) (domain.ManualNotification, error) {
	var item domain.ManualNotification
	var raw []byte
	if err := row.Scan(&item.ID, &item.Message, &raw, &item.CreatedAt); err != nil {
		return domain.ManualNotification{}, fmt.Errorf("scan manual notification: %w", err)
	}
	if err := json.Unmarshal(raw, &item.ResidentIDs); err != nil {
		return domain.ManualNotification{}, fmt.Errorf("decode manual notification residents: %w", err)
	}
	if item.ResidentIDs == nil {
		item.ResidentIDs = make([]int64, 0)
	}
	return item, nil
}
