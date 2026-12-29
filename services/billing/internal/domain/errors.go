package billing

import "errors"

var (
	// ErrApartmentNotFound means the property service has no such apartment.
	ErrApartmentNotFound = errors.New("apartment not found")
	// ErrPropertyUnavailable means the property service could not be reached.
	ErrPropertyUnavailable = errors.New("property service unavailable")
	// ErrPropertyUnauthorized means the billing service was rejected by
	// property's internal token check.
	ErrPropertyUnauthorized = errors.New("property service unauthorized")

	// ErrHasPayments means a bill still has payment ledger rows and cannot be
	// deleted without losing financial history.
	ErrHasPayments = errors.New("bill has payments")
	// ErrPaidBillCannotDelete means a PAID bill cannot be deleted even when
	// it has no payment ledger row.
	ErrPaidBillCannotDelete = errors.New("paid bill cannot be deleted")
	// ErrPaidBillImmutable means a PAID bill, or a bill with a successful
	// payment, cannot be edited or reverted to UNPAID.
	ErrPaidBillImmutable = errors.New("paid bill is immutable")
	// ErrRequestTypeMismatch means a requestId was first used by a different
	// billing operation.
	ErrRequestTypeMismatch = errors.New("request id already used by another request type")
	// ErrRequestBillMismatch means a payment requestId was first used for a
	// different bill.
	ErrRequestBillMismatch = errors.New("request id already used for another bill")
	// ErrCorruptBillingRequest means a stored idempotency response cannot be
	// decoded or is missing required fields.
	ErrCorruptBillingRequest = errors.New("billing request response is corrupt")
)

// ValidationError is a field-level validation failure. The handler renders it
// using the Spring Boot default 400 body, matching the Java core.
type ValidationError struct {
	Field   string
	Message string
}

// Error implements error.
func (e *ValidationError) Error() string {
	if e.Field == "" {
		return e.Message
	}
	return e.Field + ": " + e.Message
}
