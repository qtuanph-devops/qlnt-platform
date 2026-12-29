package identity

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	// RegistrationTTL is how long a validated registration waits for OTP.
	RegistrationTTL = 15 * time.Minute
	// OTPTTL is the lifetime of one code.
	OTPTTL = 5 * time.Minute
	// OTPWindow is the sliding send window per email.
	OTPWindow = 15 * time.Minute
	// MaxOTPSends is the maximum number of codes per email per OTPWindow.
	MaxOTPSends = 3
	// MaxOTPVerifyAttempts is the maximum number of code checks per email per
	// issued OTP. A new OTP resets the counter.
	MaxOTPVerifyAttempts = 5
	// MaxForgotPasswordAttempts is the per-username forgot-password budget.
	MaxForgotPasswordAttempts = 3
	// ForgotPasswordWindow is the username rate-limit window.
	ForgotPasswordWindow = 15 * time.Minute
)

const dummyLoginPassword = "identity-login-dummy-password"

const dateCreatedLayout = "02/01/2006"

// Dependencies are the service ports. All are required.
type Dependencies struct {
	Repository      Repository
	Hasher          PasswordHasher
	Tokens          TokenIssuer
	Registrations   RegistrationStore
	OTPs            OTPStore
	Mailer          Mailer
	OTPGenerator    CodeGenerator
	RegistrationIDs RegistrationIDGenerator
	Now             func() time.Time
}

// Service implements the identity use cases on top of the ports.
type Service struct {
	repository      Repository
	hasher          PasswordHasher
	tokens          TokenIssuer
	registrations   RegistrationStore
	otps            OTPStore
	mailer          Mailer
	otpGenerator    CodeGenerator
	registrationIDs RegistrationIDGenerator
	dummyHash       string
	now             func() time.Time
}

// NewService validates the dependencies and builds the service.
func NewService(deps Dependencies) (*Service, error) {
	switch {
	case deps.Repository == nil:
		return nil, errors.New("identity repository is required")
	case deps.Hasher == nil:
		return nil, errors.New("password hasher is required")
	case deps.Tokens == nil:
		return nil, errors.New("token issuer is required")
	case deps.Registrations == nil:
		return nil, errors.New("registration store is required")
	case deps.OTPs == nil:
		return nil, errors.New("otp store is required")
	case deps.Mailer == nil:
		return nil, errors.New("mailer is required")
	case deps.OTPGenerator == nil:
		return nil, errors.New("otp generator is required")
	case deps.RegistrationIDs == nil:
		return nil, errors.New("registration id generator is required")
	}
	now := deps.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	dummyHash, err := deps.Hasher.Hash(dummyLoginPassword)
	if err != nil {
		return nil, fmt.Errorf("hash login dummy password: %w", err)
	}
	return &Service{
		repository:      deps.Repository,
		hasher:          deps.Hasher,
		tokens:          deps.Tokens,
		registrations:   deps.Registrations,
		otps:            deps.OTPs,
		mailer:          deps.Mailer,
		otpGenerator:    deps.OTPGenerator,
		registrationIDs: deps.RegistrationIDs,
		dummyHash:       dummyHash,
		now:             now,
	}, nil
}

// Login verifies the credentials (by username or email) and returns a signed JWT.
func (s *Service) Login(ctx context.Context, identifier, password string) (string, error) {
	identifier = strings.TrimSpace(identifier)
	if identifier == "" || password == "" {
		return "", ErrInvalidCredentials
	}

	account, err := s.repository.GetAccountByUsername(ctx, identifier)
	if errors.Is(err, ErrNotFound) && strings.Contains(identifier, "@") {
		account, err = s.repository.GetAccountByEmail(ctx, NormalizeEmail(identifier))
	}
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			// Do the same bcrypt work as the known-user path so timing does not
			// reveal whether the username/email exists.
			_ = s.hasher.Verify(s.dummyHash, password)
			return "", ErrInvalidCredentials
		}
		return "", fmt.Errorf("load login account: %w", err)
	}
	passwordOK := s.hasher.Verify(account.User.PasswordHash, password)
	if !passwordOK || !account.User.Activation {
		return "", ErrInvalidCredentials
	}

	token, err := s.tokens.Issue(account.User.Name, account.User.Role)
	if err != nil {
		return "", fmt.Errorf("issue token: %w", err)
	}
	return token, nil
}

// GetAccountByID returns one account.
func (s *Service) GetAccountByID(ctx context.Context, id int64) (*Account, error) {
	if id <= 0 {
		return nil, ErrNotFound
	}
	return s.repository.GetAccountByID(ctx, id)
}

// GetAccountByUsername returns one account by username.
func (s *Service) GetAccountByUsername(ctx context.Context, name string) (*Account, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrNotFound
	}
	return s.repository.GetAccountByUsername(ctx, name)
}

// ListAccounts returns every account ordered by user ID.
func (s *Service) ListAccounts(ctx context.Context) ([]Account, error) {
	return s.repository.ListAccounts(ctx)
}

// ListUserSummaries builds the admin list relative to the current subject.
func (s *Service) ListUserSummaries(ctx context.Context, currentUsername string) ([]UserSummary, error) {
	current, err := s.adminActor(ctx, currentUsername)
	if err != nil {
		return nil, err
	}
	accounts, err := s.repository.ListAccounts(ctx)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}

	summaries := make([]UserSummary, 0, len(accounts))
	for _, account := range accounts {
		summaries = append(summaries, Summary(account, CanEditUser(*current, account)))
	}
	return summaries, nil
}

// CreateUser validates and inserts a user plus resident.
func (s *Service) CreateUser(ctx context.Context, input CreateUserInput) (*Account, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.FullName = strings.TrimSpace(input.FullName)
	input.Phone = strings.TrimSpace(input.Phone)
	input.Email = NormalizeEmail(input.Email)
	input.Role = strings.TrimSpace(input.Role)
	input.Status = normalizeOptionalString(input.Status)
	if input.Role == "" {
		input.Role = RoleUser
	}
	if errs := ValidateCreateUserInput(input); len(errs) > 0 {
		return nil, errs
	}

	apartments, _ := NormalizeApartmentNumbers(input.ApartmentNumbers)
	errs, err := s.checkUnique(ctx, input.Name, input.Email)
	if err != nil {
		return nil, err
	}
	if len(errs) > 0 {
		return nil, errs
	}

	hash, err := s.hasher.Hash(input.Password)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}
	activation := true
	if input.Activation != nil {
		activation = *input.Activation
	}

	account, err := s.repository.CreateAccount(ctx, NewAccount{
		Name:             input.Name,
		PasswordHash:     hash,
		Role:             input.Role,
		Activation:       activation,
		DateCreated:      s.dateCreated(),
		FullName:         input.FullName,
		Email:            input.Email,
		Phone:            optionalString(input.Phone),
		Age:              input.Age,
		ApartmentNumbers: apartments,
		Status:           input.Status,
	})
	if err != nil {
		return nil, err
	}
	return account, nil
}

// UpdateUser applies the internal full update payload.
func (s *Service) UpdateUser(ctx context.Context, id int64, input UpdateUserInput) (*Account, error) {
	current, err := s.GetAccountByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if errs := ValidateUpdateUserInput(input); len(errs) > 0 {
		return nil, errs
	}

	update := AccountUpdate{
		Role:       normalizeOptionalString(input.Role),
		Activation: input.Activation,
	}
	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if name != current.User.Name {
			exists, err := s.repository.NameExists(ctx, name)
			if err != nil {
				return nil, fmt.Errorf("check username: %w", err)
			}
			if exists {
				return nil, ValidationErrors{"name": "Name already exists"}
			}
			update.Name = &name
		}
	}
	if input.Password != nil && *input.Password != "" {
		hash, err := s.hasher.Hash(*input.Password)
		if err != nil {
			return nil, fmt.Errorf("hash password: %w", err)
		}
		update.PasswordHash = &hash
	}
	if input.FullName != nil {
		value := strings.TrimSpace(*input.FullName)
		update.FullName = &value
	}
	if input.Age != nil {
		value := *input.Age
		update.Age = &value
	}
	if input.Phone != nil {
		value := strings.TrimSpace(*input.Phone)
		update.Phone = &value
	}
	if input.Email != nil {
		email := NormalizeEmail(*input.Email)
		if current.Resident != nil && email != NormalizeEmail(current.Resident.Email) {
			exists, err := s.repository.EmailExists(ctx, email)
			if err != nil {
				return nil, fmt.Errorf("check email: %w", err)
			}
			if exists {
				return nil, ValidationErrors{"email": "Email already exists"}
			}
		}
		update.Email = &email
	}
	if input.ApartmentNumbers != nil {
		apartments, _ := NormalizeApartmentNumbers(*input.ApartmentNumbers)
		update.ApartmentNumbers = &apartments
	}
	if input.Status != nil {
		update.Status = normalizeOptionalString(input.Status)
	}

	account, err := s.repository.UpdateAccount(ctx, id, update)
	if err != nil {
		return nil, err
	}
	return account, nil
}

// UpdateResident applies the public admin ResidentDTO edit.
func (s *Service) UpdateResident(ctx context.Context, id int64, input UpdateResidentInput) (*Account, error) {
	current, err := s.GetAccountByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if current.Resident == nil {
		return nil, ErrNotFound
	}
	if errs := ValidateUpdateResidentInput(input); len(errs) > 0 {
		return nil, errs
	}

	update := AccountUpdate{
		Role: normalizeOptionalString(input.Role),
	}
	if input.FullName != nil {
		value := strings.TrimSpace(*input.FullName)
		update.FullName = &value
	}
	if input.Age != nil {
		value := *input.Age
		update.Age = &value
	}
	if input.Phone != nil {
		value := strings.TrimSpace(*input.Phone)
		update.Phone = &value
	}
	if input.ApartmentNumbers != nil {
		apartments, _ := NormalizeApartmentNumbers(*input.ApartmentNumbers)
		update.ApartmentNumbers = &apartments
	}
	if input.Status != nil {
		update.Status = normalizeOptionalString(input.Status)
	}

	account, err := s.repository.UpdateAccount(ctx, id, update)
	if err != nil {
		return nil, err
	}
	return account, nil
}

// DeleteOwnedUser deletes a public account and its resident. Accounts without
// a resident are reported as missing, matching the core admin endpoints.
func (s *Service) DeleteOwnedUser(ctx context.Context, id int64) error {
	account, err := s.GetAccountByID(ctx, id)
	if err != nil {
		return err
	}
	if account.User.ResidentID == nil || account.Resident == nil {
		return ErrNotFound
	}
	return s.repository.DeleteAccount(ctx, id)
}

// SetActivation enables or disables an account idempotently.
func (s *Service) SetActivation(ctx context.Context, id int64, active bool) error {
	if id <= 0 {
		return ErrNotFound
	}
	return s.repository.SetActivation(ctx, id, active)
}

// ChangePassword changes the password of the authenticated owner.
func (s *Service) ChangePassword(ctx context.Context, subject string, input ChangePasswordInput) error {
	account, err := s.GetAccountByUsername(ctx, subject)
	if err != nil {
		return err
	}
	if account.User.ID != input.UserID {
		return ErrForbidden
	}
	if !s.hasher.Verify(account.User.PasswordHash, input.OldPassword) {
		return ErrWrongPassword
	}
	if err := CheckPassword(input.NewPassword); err != nil {
		return err
	}

	hash, err := s.hasher.Hash(input.NewPassword)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	if _, err := s.repository.UpdateAccount(ctx, input.UserID, AccountUpdate{PasswordHash: &hash}); err != nil {
		return err
	}
	return nil
}

// ResidentForUser returns the resident of a user or ErrNotFound.
func (s *Service) ResidentForUser(ctx context.Context, userID int64) (*Resident, error) {
	account, err := s.GetAccountByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if account.Resident == nil {
		return nil, ErrNotFound
	}
	return account.Resident, nil
}

// ResidentByID returns one resident.
func (s *Service) ResidentByID(ctx context.Context, id int64) (*Resident, error) {
	if id <= 0 {
		return nil, ErrNotFound
	}
	return s.repository.GetResidentByID(ctx, id)
}

// ListResidents applies the internal filter contract.
func (s *Service) ListResidents(ctx context.Context, filter ResidentFilter) ([]ResidentWithUser, error) {
	filter.FullName = strings.TrimSpace(filter.FullName)
	filter.Username = strings.TrimSpace(filter.Username)
	filter.Role = strings.TrimSpace(filter.Role)
	filter.Status = strings.TrimSpace(filter.Status)
	filter.Logic = strings.ToUpper(strings.TrimSpace(filter.Logic))
	if filter.Logic == "" {
		filter.Logic = "AND"
	}
	return s.repository.ListResidents(ctx, filter)
}

// ResidentsByIDs returns the residents that exist, ordered by ID.
func (s *Service) ResidentsByIDs(ctx context.Context, ids []int64) ([]Resident, error) {
	if len(ids) == 0 {
		return make([]Resident, 0), nil
	}
	return s.repository.GetResidentsByIDs(ctx, ids)
}

// EnsureAdmin creates the built-in admin when it does not exist.
func (s *Service) EnsureAdmin(ctx context.Context, password string) (bool, error) {
	if password == "" {
		return false, errors.New("APP_ADMIN_PASSWORD must not be empty")
	}
	hash, err := s.hasher.Hash(password)
	if err != nil {
		return false, fmt.Errorf("hash admin password: %w", err)
	}
	return s.repository.EnsureAdminAccount(ctx, NewAccount{
		Name:             SuperAdminUsername,
		PasswordHash:     hash,
		Role:             RoleAdmin,
		Activation:       true,
		DateCreated:      s.dateCreated(),
		FullName:         "Admin User",
		Email:            "admin@gmail.com",
		Phone:            stringPtr("0123456789"),
		ApartmentNumbers: make([]string, 0),
	})
}

func (s *Service) checkUnique(ctx context.Context, name, email string) (ValidationErrors, error) {
	errs := ValidationErrors{}
	nameExists, err := s.repository.NameExists(ctx, name)
	if err != nil {
		return nil, fmt.Errorf("check username: %w", err)
	}
	if nameExists {
		errs.Add("name", "Name already exists")
	}
	emailExists, err := s.repository.EmailExists(ctx, email)
	if err != nil {
		return nil, fmt.Errorf("check email: %w", err)
	}
	if emailExists {
		errs.Add("email", "Email already exists")
	}
	return errs, nil
}

func (s *Service) dateCreated() string {
	return s.now().UTC().Format(dateCreatedLayout)
}

func normalizeOptionalString(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func optionalString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func stringPtr(value string) *string {
	return &value
}
