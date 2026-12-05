package billing

import "context"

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
	// FirstOccupancy creates the initial bill set idempotently by requestId.
	FirstOccupancy(ctx context.Context, input FirstOccupancyInput) (FirstOccupancyResult, error)
	// ListByApartment returns bills of one apartment ordered by ID.
	ListByApartment(ctx context.Context, apartmentNumber string, statuses []string) ([]Bill, error)
	// ListByReference returns bills sharing a payment reference code.
	ListByReference(ctx context.Context, referenceCode string) ([]Bill, error)
}
