package platform

import "github.com/go-playground/validator/v10"

// NewValidator creates the shared validator used by HTTP handlers.
func NewValidator() *validator.Validate {
	return validator.New(validator.WithRequiredStructEnabled())
}
