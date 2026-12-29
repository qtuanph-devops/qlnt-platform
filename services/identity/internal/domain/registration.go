package identity

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// StartRegistration validates a registration, hashes the password and stores
// the session in Redis for RegistrationTTL.
func (s *Service) StartRegistration(ctx context.Context, input RegistrationInput) (string, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.FullName = strings.TrimSpace(input.FullName)
	input.Phone = strings.TrimSpace(input.Phone)
	input.Email = NormalizeEmail(input.Email)

	if errs := ValidateRegistrationInput(input); len(errs) > 0 {
		return "", errs
	}
	errs, err := s.checkUnique(ctx, input.Name, input.Email)
	if err != nil {
		return "", err
	}
	if len(errs) > 0 {
		return "", errs
	}

	hash, err := s.hasher.Hash(input.Password)
	if err != nil {
		return "", fmt.Errorf("hash registration password: %w", err)
	}
	id, err := s.registrationIDs.NewID()
	if err != nil {
		return "", fmt.Errorf("generate registration id: %w", err)
	}
	apartments, _ := NormalizeApartmentNumbers(input.ApartmentNumbers)

	session := RegistrationSession{
		Name:             input.Name,
		PasswordHash:     hash,
		FullName:         input.FullName,
		Age:              input.Age,
		Phone:            input.Phone,
		Email:            input.Email,
		ApartmentNumbers: apartments,
		CreatedAt:        s.now(),
	}
	if err := s.registrations.Save(ctx, id, session, RegistrationTTL); err != nil {
		return "", fmt.Errorf("save registration session: %w", err)
	}
	return id, nil
}

// SendRegistrationOTP sends a fresh code to the email of the session.
func (s *Service) SendRegistrationOTP(ctx context.Context, registrationID string) error {
	session, err := s.loadRegistration(ctx, registrationID)
	if err != nil {
		return err
	}
	return s.sendOTP(ctx, session.Email)
}

// ResendRegistrationOTP behaves like SendRegistrationOTP; the distinct method
// keeps the endpoint intent explicit.
func (s *Service) ResendRegistrationOTP(ctx context.Context, registrationID string) error {
	return s.SendRegistrationOTP(ctx, registrationID)
}

// VerifyRegistrationOTP verifies the code and creates the account.
func (s *Service) VerifyRegistrationOTP(ctx context.Context, registrationID, otp string) error {
	session, err := s.loadRegistration(ctx, registrationID)
	if err != nil {
		return err
	}

	otp = strings.TrimSpace(otp)
	if otp == "" {
		return ErrOTPInvalid
	}
	storedHash, err := s.checkOTP(ctx, session.Email, otp)
	if err != nil {
		return err
	}
	consumed, err := s.consumeOTP(ctx, session.Email, storedHash)
	if err != nil {
		return fmt.Errorf("consume registration otp: %w", err)
	}
	if !consumed {
		return ErrOTPInvalid
	}

	apartments, _ := NormalizeApartmentNumbers(session.ApartmentNumbers)
	_, err = s.repository.CreateAccount(ctx, NewAccount{
		Name:             session.Name,
		PasswordHash:     session.PasswordHash,
		Role:             RoleUser,
		Activation:       true,
		DateCreated:      s.dateCreated(),
		FullName:         session.FullName,
		Email:            session.Email,
		Phone:            optionalString(strings.TrimSpace(session.Phone)),
		Age:              session.Age,
		ApartmentNumbers: apartments,
	})
	if err != nil {
		if errors.Is(err, ErrUsernameTaken) {
			return ValidationErrors{"name": "Name already exists"}
		}
		if errors.Is(err, ErrEmailTaken) {
			return ValidationErrors{"email": "Email already exists"}
		}
		return err
	}

	_ = s.registrations.Delete(ctx, registrationID)
	s.bumpCache(ctx)
	return nil
}

// ForgotPassword records a rate-limited attempt and sends a reset OTP when the
// username exists. Callers must return the same generic response for every
// outcome so the endpoint cannot be used to enumerate accounts. The real
// outcome is returned only for server-side logging.
func (s *Service) ForgotPassword(ctx context.Context, username string) error {
	username = strings.TrimSpace(username)
	attempts, err := s.otps.IncrementForgotAttempts(ctx, username, ForgotPasswordWindow)
	if err != nil {
		return fmt.Errorf("increment forgot-password attempts: %w", err)
	}
	if attempts > MaxForgotPasswordAttempts {
		return ErrOTPTooManyRequests
	}
	if username == "" {
		return ErrNotFound
	}

	account, err := s.repository.GetAccountByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return ErrNotFound
		}
		return fmt.Errorf("load forgot-password account: %w", err)
	}
	if account.Resident == nil || strings.TrimSpace(account.Resident.Email) == "" {
		return ErrNotFound
	}

	if err := s.sendOTP(ctx, account.Resident.Email); err != nil {
		return err
	}
	return nil
}

// ResetPassword verifies the email-bound OTP and replaces the password.
func (s *Service) ResetPassword(ctx context.Context, input ResetPasswordInput) error {
	username := strings.TrimSpace(input.Username)
	email := NormalizeEmail(input.Email)
	otp := strings.TrimSpace(input.OTP)
	if username == "" || email == "" || otp == "" {
		return ErrOTPInvalid
	}

	account, err := s.repository.GetAccountByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return ErrOTPInvalid
		}
		return fmt.Errorf("load reset account: %w", err)
	}
	if account.Resident == nil || NormalizeEmail(account.Resident.Email) != email {
		return ErrOTPInvalid
	}
	storedHash, err := s.checkOTP(ctx, email, otp)
	if err != nil {
		return err
	}
	if err := CheckPassword(input.NewPassword); err != nil {
		return err
	}

	hash, err := s.hasher.Hash(input.NewPassword)
	if err != nil {
		return fmt.Errorf("hash reset password: %w", err)
	}
	consumed, err := s.consumeOTP(ctx, email, storedHash)
	if err != nil {
		return fmt.Errorf("consume reset otp: %w", err)
	}
	if !consumed {
		return ErrOTPInvalid
	}
	if _, err := s.repository.UpdateAccount(ctx, account.User.ID, AccountUpdate{PasswordHash: &hash}); err != nil {
		return err
	}
	s.bumpCache(ctx)
	return nil
}

func (s *Service) loadRegistration(ctx context.Context, id string) (RegistrationSession, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return RegistrationSession{}, ErrSessionExpired
	}
	session, err := s.registrations.Get(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return RegistrationSession{}, ErrSessionExpired
		}
		return RegistrationSession{}, fmt.Errorf("load registration session: %w", err)
	}
	if !session.CreatedAt.IsZero() && s.now().Sub(session.CreatedAt) > RegistrationTTL {
		_ = s.registrations.Delete(ctx, id)
		return RegistrationSession{}, ErrSessionExpired
	}
	return session, nil
}

func (s *Service) sendOTP(ctx context.Context, email string) error {
	count, err := s.otps.IncrementAttempts(ctx, email, OTPWindow)
	if err != nil {
		return fmt.Errorf("increment otp attempts: %w", err)
	}
	if count > MaxOTPSends {
		return ErrOTPTooManyRequests
	}

	code, err := s.otpGenerator.Generate()
	if err != nil {
		return fmt.Errorf("generate otp: %w", err)
	}
	hash, err := s.hasher.Hash(code)
	if err != nil {
		return fmt.Errorf("hash otp: %w", err)
	}
	if err := s.otps.Save(ctx, email, hash, OTPTTL); err != nil {
		return fmt.Errorf("save otp: %w", err)
	}
	if err := s.otps.ClearVerifyAttempts(ctx, email); err != nil {
		return fmt.Errorf("reset otp verify attempts: %w", err)
	}
	if err := s.mailer.SendOTP(ctx, email, code); err != nil {
		_ = s.otps.Delete(ctx, email)
		return fmt.Errorf("%w: %v", ErrMailDelivery, err)
	}
	return nil
}

// checkOTP counts the attempt and verifies the code without consuming it. It
// returns the stored hash so the caller can atomically consume exactly the
// code that was verified.
func (s *Service) checkOTP(ctx context.Context, email, code string) (string, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return "", ErrOTPInvalid
	}
	attempts, err := s.otps.IncrementVerifyAttempts(ctx, email, OTPTTL)
	if err != nil {
		return "", fmt.Errorf("increment otp verify attempts: %w", err)
	}
	if attempts > MaxOTPVerifyAttempts {
		return "", ErrOTPTooManyRequests
	}

	storedHash, err := s.otps.Get(ctx, email)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return "", ErrOTPInvalid
		}
		return "", fmt.Errorf("load otp: %w", err)
	}
	if !s.hasher.Verify(storedHash, code) {
		return "", ErrOTPInvalid
	}
	return storedHash, nil
}

// consumeOTP atomically deletes only the verified hash. Two callers that
// verified the same code can race; exactly one gets consumed=true.
func (s *Service) consumeOTP(ctx context.Context, email, verifiedHash string) (bool, error) {
	consumed, err := s.otps.Consume(ctx, email, verifiedHash)
	if err != nil {
		return false, err
	}
	if consumed {
		_ = s.otps.ClearVerifyAttempts(ctx, email)
	}
	return consumed, nil
}
