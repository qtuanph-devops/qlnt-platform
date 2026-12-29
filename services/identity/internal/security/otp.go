package security

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math/big"
)

const (
	// OTPDigits is the fixed OTP length.
	OTPDigits           = 6
	registrationIDBytes = 32
)

// OTPGenerator produces cryptographically random 6-digit codes.
type OTPGenerator struct{}

// NewOTPGenerator returns the production generator.
func NewOTPGenerator() *OTPGenerator {
	return &OTPGenerator{}
}

// Generate returns a zero-padded 6-digit code.
func (*OTPGenerator) Generate() (string, error) {
	limit := new(big.Int).Exp(big.NewInt(10), big.NewInt(OTPDigits), nil)
	value, err := rand.Int(rand.Reader, limit)
	if err != nil {
		return "", fmt.Errorf("random otp: %w", err)
	}
	return fmt.Sprintf("%0*d", OTPDigits, value.Int64()), nil
}

// RegistrationIDGenerator produces 256-bit hex session IDs.
type RegistrationIDGenerator struct{}

// NewRegistrationIDGenerator returns the production generator.
func NewRegistrationIDGenerator() *RegistrationIDGenerator {
	return &RegistrationIDGenerator{}
}

// NewID returns a 64-character hex identifier.
func (*RegistrationIDGenerator) NewID() (string, error) {
	buffer := make([]byte, registrationIDBytes)
	if _, err := rand.Read(buffer); err != nil {
		return "", fmt.Errorf("random registration id: %w", err)
	}
	return hex.EncodeToString(buffer), nil
}
