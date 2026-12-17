// Package backfill implements the one-shot migration job that copies bills and
// the singleton apartment fee unit from the legacy core database (bluemoon_db)
// into the billing service database (qlnt_billing) and reconciles the result.
//
// The job is idempotent and non-destructive: it only upserts rows keyed by the
// core identifiers. It never deletes or truncates billing data.
package backfill

import (
	"time"

	"github.com/shopspring/decimal"
)

// BillRow is the subset of a core bill copied into billing.bills.
//
// ApartmentID is not present in core.bills. The job resolves it from
// core.apartments when possible; on update an existing target value is kept.
type BillRow struct {
	ID                   int64
	ApartmentNumber      string
	ApartmentID          *int64
	BillType             string
	Amount               decimal.Decimal
	DueDate              *time.Time
	Description          *string
	Status               string
	CreatedAt            time.Time
	QRCodeURL            *string
	TransactionID        *string
	LastCheckTime        *time.Time
	PaymentError         *string
	PaymentReferenceCode *string
	InvoiceID            *int64
}

// FeeUnitRow is the singleton apartment_fee_units row (id=1).
type FeeUnitRow struct {
	ID                         int64
	ApartmentPricePerM2        int64
	ServiceFeePerM2            int64
	MotorbikeParkingFeeByMonth int64
	MotorbikeParkingFeeByHour  int64
	CarParkingFeeByMonth       int64
	CarParkingFeeByHour        int64
	WaterFeePerM3              int64
	ElectricityFeePerKWh       int64
}

// SourceStats carries data-quality counters observed while reading core.
type SourceStats struct {
	MissingCreatedAt int
}

// TargetState is the in-memory snapshot of the billing database used to compute
// an exact idempotent diff before writing.
type TargetState struct {
	Bills   map[int64]BillRow
	FeeUnit *FeeUnitRow
}

// OrphanBill is a billing apartment_number absent from the property database.
type OrphanBill struct {
	ApartmentNumber string `json:"apartmentNumber"`
	Count           int64  `json:"count"`
}

// ReferenceConflict reports a core bill whose payment_reference_code is already
// used by a different target bill ID. The row is skipped; no target row is
// deleted or changed.
type ReferenceConflict struct {
	CoreID               int64   `json:"coreId"`
	PaymentReferenceCode string  `json:"paymentReferenceCode"`
	TargetIDs            []int64 `json:"targetIds"`
	Reason               string  `json:"reason"`
}

// DuplicateReference reports one payment_reference_code used by several core
// bills. It is a source data-quality issue: copying both rows creates the same
// duplicate in the target, which reconciliation reports as FAIL.
type DuplicateReference struct {
	PaymentReferenceCode string  `json:"paymentReferenceCode"`
	BillIDs              []int64 `json:"billIds"`
}

// SequenceUpdate records the outcome of aligning the bills.id sequence with the
// maximum copied ID.
type SequenceUpdate struct {
	Table     string `json:"table"`
	Column    string `json:"column"`
	Sequence  string `json:"sequence,omitempty"`
	MaxID     int64  `json:"maxId"`
	NextValue int64  `json:"nextValue"`
	Applied   bool   `json:"applied"`
	Skipped   bool   `json:"skipped"`
	Detail    string `json:"detail,omitempty"`
}

// IDSequenceState is the observed state of bills.id and its sequence.
type IDSequenceState struct {
	Sequence  string
	MaxID     int64
	LastValue int64
	IsCalled  bool
	NextValue int64
	Missing   bool
	Behind    bool
}

// CheckStatus is the severity of one reconciliation check.
type CheckStatus string

const (
	// CheckPass means the check found no issue.
	CheckPass CheckStatus = "PASS"
	// CheckInfo carries a non-actionable count.
	CheckInfo CheckStatus = "INFO"
	// CheckWarn means the issue is a known data-quality gap that does not
	// block cutover.
	CheckWarn CheckStatus = "WARN"
	// CheckFail means reconciliation failed and the CLI exits 2.
	CheckFail CheckStatus = "FAIL"
)

// Check is one reconciliation check.
type Check struct {
	Name   string      `json:"name"`
	Status CheckStatus `json:"status"`
	Count  int64       `json:"count"`
	Detail string      `json:"detail,omitempty"`
}

// ReconcileReport is the full reconciliation outcome.
type ReconcileReport struct {
	Checks []Check `json:"checks"`
	Failed bool    `json:"failed"`
}

// Add appends a check and keeps Failed in sync.
func (r *ReconcileReport) Add(check Check) {
	r.Checks = append(r.Checks, check)
	if check.Status == CheckFail {
		r.Failed = true
	}
}

// FailedChecks returns the names of all failing checks.
func (r *ReconcileReport) FailedChecks() []string {
	names := make([]string, 0)
	for _, check := range r.Checks {
		if check.Status == CheckFail {
			names = append(names, check.Name)
		}
	}
	return names
}
