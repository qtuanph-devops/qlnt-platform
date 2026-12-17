package service

import (
	"errors"
	"fmt"
)

var (
	// ErrInvalidInput marks a request that cannot be processed as sent.
	ErrInvalidInput = errors.New("invalid input")
	// ErrNotFound marks a missing user, resident or apartment.
	ErrNotFound = errors.New("not found")
	// ErrForbidden marks a request for a resource the caller does not own.
	ErrForbidden = errors.New("forbidden")
)

// BillingError reports that first-occupancy billing failed for a Property
// PENDING occupancy. Property keeps the row PENDING, so a retry with the same
// occupancy-derived request ID is safe; the caller must not report success.
type BillingError struct {
	ApartmentNumber string
	RequestID       string
	Err             error
}

// Error implements error.
func (e *BillingError) Error() string {
	return fmt.Sprintf(
		"first-occupancy billing failed for apartment %s with request id %s: %v; retry is safe with the same request id",
		e.ApartmentNumber,
		e.RequestID,
		e.Err,
	)
}

// Unwrap exposes the underlying dependency error.
func (e *BillingError) Unwrap() error {
	return e.Err
}

// CleanupError reports that an Identity mutation succeeded but Property
// cleanup failed afterwards. The Identity change is final and must not be
// restored; the caller should retry the Property cleanup.
type CleanupError struct {
	UserID  int64
	Command string
	Err     error
}

// Error implements error.
func (e *CleanupError) Error() string {
	return fmt.Sprintf(
		"user %d %s in identity but property cleanup failed: %v; retry property cleanup",
		e.UserID,
		e.Command,
		e.Err,
	)
}

// Unwrap exposes the underlying dependency error.
func (e *CleanupError) Unwrap() error {
	return e.Err
}
