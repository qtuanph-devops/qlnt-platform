package billing

import (
	"context"
	"time"
)

// Repository is the persistence port for bills, fee units, payments and the
// outbox. Every write that changes a bill and emits an event must be atomic.
type Repository interface {
	// List returns bills matching filter ordered by ID.
	List(ctx context.Context, filter ResolvedFilter) ([]Bill, error)
	// ListAll returns every bill ordered by ID.
	ListAll(ctx context.Context) ([]Bill, error)
	// GetByID returns one bill or ErrNotFound.
	GetByID(ctx context.Context, id int64) (*Bill, error)
	// Create inserts a bill, generates its payment reference/QR and emits
	// bill.created in the same transaction.
	Create(ctx context.Context, input CreateBillInput) (*Bill, error)
	// Update changes the editable bill fields and returns the updated bill.
	Update(ctx context.Context, id int64, input UpdateBillInput) (*Bill, error)
	// Delete removes a bill if present and emits bill.deleted. It is idempotent.
	Delete(ctx context.Context, id int64) error
	// MarkPaid sets status=PAID without touching payment metadata.
	MarkPaid(ctx context.Context, id int64) (*Bill, error)
	// ConfirmPayment records a MANUAL payment, sets PAID/lastCheckTime and
	// emits bill.paid in one transaction. The requestId is idempotent.
	ConfirmPayment(ctx context.Context, input ManualPaymentInput) (*Bill, error)
	// GetFeeUnit returns the singleton fee unit, creating the default row when
	// it does not exist.
	GetFeeUnit(ctx context.Context) (*FeeUnit, error)
	// UpdateFeeUnit replaces the singleton fee unit.
	UpdateFeeUnit(ctx context.Context, unit FeeUnit) (*FeeUnit, error)
	// CreateBatch inserts every bill and its bill.created event atomically.
	CreateBatch(ctx context.Context, inputs []CreateBillInput) ([]Bill, error)
	// UpdateStatusBatch changes the status of the given bills atomically and
	// emits bill.updated for each bill whose status changed. Moving to PAID
	// records a successful MANUAL payment when one does not exist yet.
	UpdateStatusBatch(ctx context.Context, ids []int64, status BillStatus, confirmedBy string) (int, error)
	// RemindDueSoonBills emits bill.due-soon for UNPAID bills due five days
	// after today and stamps reminder_sent_on in the same transaction.
	RemindDueSoonBills(ctx context.Context, today time.Time) (int, error)
	// PendingOutbox returns unpublished events ordered by ID.
	PendingOutbox(ctx context.Context, limit int) ([]OutboxEvent, error)
	// AckOutbox marks one event published. Repeating the call is a no-op.
	AckOutbox(ctx context.Context, id int64) error
	// FirstOccupancy creates the initial bill set idempotently by requestId.
	FirstOccupancy(ctx context.Context, input FirstOccupancyInput) (FirstOccupancyResult, error)
	// ListByApartment returns bills of one apartment ordered by ID.
	ListByApartment(ctx context.Context, apartmentNumber string, statuses []string) ([]Bill, error)
	// ListByReference returns bills sharing a payment reference code.
	ListByReference(ctx context.Context, referenceCode string) ([]Bill, error)
}
