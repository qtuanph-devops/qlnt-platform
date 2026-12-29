package notification

import (
	"errors"
	"fmt"
)

var (
	// ErrNotFound means the notification does not exist for the resident.
	ErrNotFound = errors.New("notification not found")
	// ErrResidentNotFound means the authenticated user has no resident profile.
	ErrResidentNotFound = errors.New("resident not found")
	// ErrBatchNotFound means the admin has no batch selection at all.
	ErrBatchNotFound = errors.New("notification batch not found")
	// ErrBatchExpired means the admin batch selection passed its expiry.
	ErrBatchExpired = errors.New("notification batch expired")
	// ErrBatchChanged means the admin batch was replaced before completion.
	ErrBatchChanged = errors.New("notification batch changed")
	// ErrRepositoryNotConfigured guards against a nil store.
	ErrRepositoryNotConfigured = errors.New("notification store is not configured")

	// ErrUserNotFound means Identity has no such user.
	ErrUserNotFound = errors.New("identity user not found")
	// ErrIdentityUnavailable means Identity could not be reached.
	ErrIdentityUnavailable = errors.New("identity service unavailable")
	// ErrIdentityUnauthorized means Identity rejected the internal token.
	ErrIdentityUnauthorized = errors.New("identity service unauthorized")

	// ErrApartmentNotFound means Property has no such apartment.
	ErrApartmentNotFound = errors.New("apartment not found")
	// ErrPropertyUnavailable means Property could not be reached.
	ErrPropertyUnavailable = errors.New("property service unavailable")
	// ErrPropertyUnauthorized means Property rejected the internal token.
	ErrPropertyUnauthorized = errors.New("property service unauthorized")

	// ErrBillingUnavailable means Billing could not be reached.
	ErrBillingUnavailable = errors.New("billing service unavailable")
	// ErrBillingUnauthorized means Billing rejected the internal token.
	ErrBillingUnauthorized = errors.New("billing service unauthorized")
	// ErrOutboxEventNotFound means Billing no longer has the outbox row.
	ErrOutboxEventNotFound = errors.New("outbox event not found")
)

// ValidationError is a user-facing request validation failure.
type ValidationError struct {
	Message string
}

// Error implements error.
func (e *ValidationError) Error() string {
	return e.Message
}

// NewValidationError builds a validation error with a user-facing message.
func NewValidationError(format string, args ...any) *ValidationError {
	return &ValidationError{Message: fmt.Sprintf(format, args...)}
}
