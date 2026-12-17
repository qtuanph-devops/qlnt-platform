// Package notification contains the notification domain model, ports and rules.
package notification

import (
	"context"
	"time"

	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/events"
)

// Notification is one row of the per-resident inbox.
type Notification struct {
	ID            int64
	ResidentID    int64
	Message       string
	LinkHeader    *string
	LinkAPI       *string
	IsRead        bool
	CreatedAt     time.Time
	SourceEventID *string
}

// ManualNotification records one admin broadcast and the resident audience.
type ManualNotification struct {
	ID          int64
	Message     string
	ResidentIDs []int64
	CreatedAt   time.Time
}

// NotificationBatch is the admin's pending batch selection.
type NotificationBatch struct {
	AdminUsername string
	UserIDs       []int64
	CreatedAt     time.Time
	ExpiresAt     time.Time
}

// CreateNotificationInput is the validated input for a new inbox row.
type CreateNotificationInput struct {
	ResidentID    int64
	Message       string
	LinkHeader    *string
	LinkAPI       *string
	SourceEventID *string
}

// SendManualInput is the admin broadcast selection. ResidentIDs may be
// supplied directly, or UserIDs can be resolved through Identity. When both
// are present the audiences are merged and deduplicated.
type SendManualInput struct {
	ResidentIDs []int64
	UserIDs     []int64
	Message     string
}

// SendManualResult reports how many residents received the broadcast and which
// user/resident IDs were skipped because they have no profile.
type SendManualResult struct {
	ResidentCount   int
	FailedUsers     map[string]string
	FailedResidents map[string]string
}

// DeadLetter is an outbox event that exhausted its retry budget.
type DeadLetter struct {
	EventID   int64
	Payload   []byte
	LastError string
	Attempts  int
}

// CheckResult is the split inbox returned by GET /api/notifications/check.
type CheckResult struct {
	Unread []Notification
	Read   []Notification
	Count  int
}

// BatchResult reports the outcome of POST /api/admin/notifications/batch/send.
type BatchResult struct {
	SuccessCount int
	FailedUsers  map[string]string
}

// User is the Identity projection needed to resolve residents.
type User struct {
	ID         int64
	Name       string
	ResidentID *int64
}

// Store is the persistence port for notifications, manual broadcasts and
// admin batch selections.
type Store interface {
	// CreateNotificationIdempotent inserts one notification and reports
	// whether it was new. Repeating the same SourceEventID returns the
	// existing row with created=false.
	CreateNotificationIdempotent(ctx context.Context, input CreateNotificationInput) (Notification, bool, error)
	// CreateManual inserts one notification per resident and one
	// manual_notifications row in a single transaction.
	CreateManual(ctx context.Context, message string, residentIDs []int64) (ManualNotification, error)
	// CompleteBatch removes the batch snapshot and, when residentIDs is not
	// empty, inserts notifications plus the manual row atomically. It returns
	// ErrBatchExpired when the snapshot expired or ErrBatchChanged when it was
	// replaced by a newer prepare-batch.
	CompleteBatch(ctx context.Context, batch NotificationBatch, message string, residentIDs []int64, now time.Time) error
	// RecordDeadLetter persists an event that exhausted its retry budget.
	RecordDeadLetter(ctx context.Context, deadLetter DeadLetter) error
	// ListManual returns manual broadcasts ordered by ID.
	ListManual(ctx context.Context) ([]ManualNotification, error)
	// ListByResident returns the resident inbox newest first.
	ListByResident(ctx context.Context, residentID int64) ([]Notification, error)
	// MarkAllRead marks every unread notification of the resident as read.
	MarkAllRead(ctx context.Context, residentID int64) error
	// MarkRead marks one owned notification as read.
	MarkRead(ctx context.Context, notificationID, residentID int64) error
	// Delete removes one owned notification.
	Delete(ctx context.Context, notificationID, residentID int64) error
	// UpsertBatch replaces the selection of one admin with a new expiry.
	UpsertBatch(ctx context.Context, adminUsername string, userIDs []int64, expiresAt time.Time) error
	// GetActiveBatch returns an unexpired selection or ErrBatchNotFound.
	GetActiveBatch(ctx context.Context, adminUsername string, now time.Time) (*NotificationBatch, error)
}

// IdentityClient resolves users and residents from Identity's internal API.
type IdentityClient interface {
	FindUserByUsername(ctx context.Context, username string) (*User, error)
	FindUserByID(ctx context.Context, userID int64) (*User, error)
	ResidentsByIDs(ctx context.Context, residentIDs []int64) ([]int64, error)
}

// PropertyClient resolves active residents of one apartment through
// Property's internal API.
type PropertyClient interface {
	ResidentIDsForApartment(ctx context.Context, apartmentNumber string) ([]int64, error)
}

// BillingOutboxClient reads and acknowledges Billing outbox events.
type BillingOutboxClient interface {
	PendingEvents(ctx context.Context, limit int) ([]events.Envelope, error)
	AckEvent(ctx context.Context, eventID int64) error
}
