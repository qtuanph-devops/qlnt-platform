package billing

import (
	"time"

	"github.com/shopspring/decimal"
)

// BatchBillItem is one apartment in an admin batch bill request.
type BatchBillItem struct {
	ApartmentID  int64
	MeterReading *decimal.Decimal
}

// BatchBillInput creates one bill per apartment in a single transaction.
type BatchBillInput struct {
	BillType   BillType
	DueDate    *time.Time
	Apartments []BatchBillItem
}

// BatchStatusUpdateInput changes the status of several bills atomically.
// ConfirmedBy is the JWT subject and is stored on payments created by a
// UNPAID -> PAID transition.
type BatchStatusUpdateInput struct {
	IDs         []int64
	Status      BillStatus
	ConfirmedBy string
}

// UtilityGenerationInput carries the utility readings keyed by
// "water_<apartmentNumber>" or "electricity_<apartmentNumber>".
type UtilityGenerationInput struct {
	Readings map[string]decimal.Decimal
	DueDate  *time.Time
}

// UtilityGenerationResult lists the bills created by utility generation.
type UtilityGenerationResult struct {
	Bills []Bill
}

// UtilityOverview is the data needed to render the utility-bill form.
type UtilityOverview struct {
	Apartments     []ApartmentSnapshot
	FeeUnit        FeeUnit
	DefaultDueDate time.Time
}

// OutboxEvent is a pending row of outbox_events.
type OutboxEvent struct {
	ID            int64
	AggregateType string
	AggregateID   int64
	Type          string
	Payload       []byte
	CreatedAt     time.Time
}
