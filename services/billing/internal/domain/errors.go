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
