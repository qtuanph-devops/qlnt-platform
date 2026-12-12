package platform

import "github.com/go-playground/validator/v10"

// NewValidator returns the validator used by HTTP request DTOs.
func NewValidator() *validator.Validate {
	return validator.New()
}
