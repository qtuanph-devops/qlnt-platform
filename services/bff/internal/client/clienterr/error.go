// Package clienterr defines the downstream error contract shared by the BFF
// HTTP clients.
package clienterr

import (
	"errors"
	"fmt"
)

var (
	// ErrUnavailable means the dependency could not be reached or returned 5xx.
	ErrUnavailable = errors.New("dependency unavailable")
	// ErrInvalid means the dependency rejected the request with 400/422.
	ErrInvalid = errors.New("dependency rejected request")
	// ErrConflict means the dependency reported a conflict (409).
	ErrConflict = errors.New("dependency conflict")
	// ErrNotFound means the dependency returned 404.
	ErrNotFound = errors.New("dependency resource not found")
	// ErrUnauthorized means the dependency rejected our internal token (401).
	ErrUnauthorized = errors.New("dependency unauthorized")
	// ErrForbidden means the dependency refused the actor's authority (403).
	ErrForbidden = errors.New("dependency forbidden")
)

// Error describes one failed downstream call.
type Error struct {
	Service    string
	Operation  string
	StatusCode int
	Message    string
	Err        error
}

// Error implements error.
func (e *Error) Error() string {
	message := e.Message
	if message == "" {
		message = e.Err.Error()
	}
	if e.Operation != "" {
		return fmt.Sprintf("%s %s: %s", e.Service, e.Operation, message)
	}
	return fmt.Sprintf("%s: %s", e.Service, message)
}

// Unwrap exposes the sentinel so callers can use errors.Is.
func (e *Error) Unwrap() error {
	return e.Err
}

// IsNotFound reports whether err is a downstream 404.
func IsNotFound(err error) bool {
	return errors.Is(err, ErrNotFound)
}

// IsInvalid reports whether err is a downstream 400/422.
func IsInvalid(err error) bool {
	return errors.Is(err, ErrInvalid)
}

// IsConflict reports whether err is a downstream 409.
func IsConflict(err error) bool {
	return errors.Is(err, ErrConflict)
}

// IsUnauthorized reports whether err is a downstream 401.
func IsUnauthorized(err error) bool {
	return errors.Is(err, ErrUnauthorized)
}

// IsForbidden reports whether err is a downstream 403.
func IsForbidden(err error) bool {
	return errors.Is(err, ErrForbidden)
}

// IsUnavailable reports whether err is a transport or 5xx failure.
func IsUnavailable(err error) bool {
	return errors.Is(err, ErrUnavailable)
}
