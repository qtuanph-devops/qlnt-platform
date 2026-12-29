package billing

import (
	"time"

	"github.com/shopspring/decimal"
)

// Filter holds already-parsed bill filter values. Invalid query tokens are
// dropped before a Filter reaches the repository, matching the Java core.
type Filter struct {
	ApartmentNumber string
	Description     string
	MinAmount       *decimal.Decimal
	MaxAmount       *decimal.Decimal
	BillTypes       []string
	FromDueDate     *time.Time
	ToDueDate       *time.Time
	Statuses        []string
	Floors          []int32
	Logic           string
}

// ResolvedFilter is a Filter after the service has resolved floor numbers
// through the property internal API.
type ResolvedFilter struct {
	Filter
	FloorRequested        bool
	FloorApartmentNumbers []string
}

// HasNonFloorConditions reports whether at least one non-floor condition is
// present.
func (f Filter) HasNonFloorConditions() bool {
	return f.ApartmentNumber != "" ||
		f.Description != "" ||
		f.MinAmount != nil ||
		f.MaxAmount != nil ||
		len(f.BillTypes) > 0 ||
		f.FromDueDate != nil ||
		f.ToDueDate != nil ||
		len(f.Statuses) > 0
}

// HasConditions reports whether at least one condition, including floors, is
// present.
func (f Filter) HasConditions() bool {
	return f.HasNonFloorConditions() || len(f.Floors) > 0
}

// IsOR reports whether the filter uses OR logic. Any value other than OR is
// treated as AND, matching the core.
func (f Filter) IsOR() bool {
	return f.Logic == "OR"
}

// CreateBillInput is the admin create input.
type CreateBillInput struct {
	ApartmentNumber string
	ApartmentID     *int64
	BillType        BillType
	Amount          decimal.Decimal
	DueDate         *time.Time
	Description     *string
}

// UpdateBillInput is the admin edit input. Status is intentionally not updated.
type UpdateBillInput struct {
	ApartmentNumber string
	ApartmentID     *int64
	BillType        BillType
	Amount          decimal.Decimal
	DueDate         *time.Time
	Description     *string
}

// ManualPaymentInput records a manual payment for one bill.
type ManualPaymentInput struct {
	BillID      int64
	RequestID   string
	ConfirmedBy string
}

// FirstOccupancyInput creates the initial bills for an apartment.
type FirstOccupancyInput struct {
	RequestID  string
	Apartment  ApartmentSnapshot
	FeeUnit    FeeUnit
	OccurredAt time.Time
	QRBaseURL  string
}

// FirstOccupancyResult is returned by the first-occupancy operation. Created is
// false when the same requestId was already processed.
type FirstOccupancyResult struct {
	RequestID string
	Created   bool
	Bills     []Bill
}
