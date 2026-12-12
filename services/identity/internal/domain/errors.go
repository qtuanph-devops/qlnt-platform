package identity

import "errors"

var (
	// ErrNotFound means the requested user, resident or session does not exist.
	ErrNotFound = errors.New("not found")
	// ErrUsernameTaken means users.name is already used.
	ErrUsernameTaken = errors.New("username already exists")
	// ErrEmailTaken means residents.email is already used.
	ErrEmailTaken = errors.New("email already exists")
	// ErrInvalidCredentials means the username/password pair is wrong or the
	// account is inactive. Callers must not distinguish the cases.
	ErrInvalidCredentials = errors.New("invalid username or password")
	// ErrSessionExpired means the registration cookie has no live session.
	ErrSessionExpired = errors.New("registration session expired")
	// ErrOTPInvalid means the code is missing, expired or does not match.
	ErrOTPInvalid = errors.New("invalid otp")
	// ErrOTPTooManyRequests means the per-email send window is exhausted.
	ErrOTPTooManyRequests = errors.New("too many otp requests")
	// ErrMailDelivery means the SMTP transport rejected the message.
	ErrMailDelivery = errors.New("otp mail delivery failed")
	// ErrWrongPassword means the supplied current password does not match.
	ErrWrongPassword = errors.New("wrong old password")
	// ErrForbidden means the authenticated subject may not touch the account.
	ErrForbidden = errors.New("forbidden")
	// ErrInvalidNewPassword means the new password violates the policy.
	ErrInvalidNewPassword = errors.New("invalid new password")
)
