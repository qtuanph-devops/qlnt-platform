package handler

import (
	"context"

	identity "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/domain"
)

// AuthService is the authentication use-case port used by AuthHandler.
type AuthService interface {
	Login(ctx context.Context, username, password string) (string, error)
	StartRegistration(ctx context.Context, input identity.RegistrationInput) (string, error)
	SendRegistrationOTP(ctx context.Context, registrationID string) error
	VerifyRegistrationOTP(ctx context.Context, registrationID, otp string) error
	ResendRegistrationOTP(ctx context.Context, registrationID string) error
	ForgotPassword(ctx context.Context, username string) error
	ResetPassword(ctx context.Context, input identity.ResetPasswordInput) error
}

// UserService is the self-service port used by UserHandler.
type UserService interface {
	GetAccountByUsername(ctx context.Context, name string) (*identity.Account, error)
	ChangePassword(ctx context.Context, subject string, input identity.ChangePasswordInput) error
}

// AdminService is the admin port used by AdminHandler.
type AdminService interface {
	ListUserSummaries(ctx context.Context, currentUsername string) ([]identity.UserSummary, error)
	GetAccountByID(ctx context.Context, id int64) (*identity.Account, error)
	GetAccountByUsername(ctx context.Context, name string) (*identity.Account, error)
	CreateUserAs(ctx context.Context, actor string, input identity.CreateUserInput) (*identity.Account, error)
	UpdateResidentAs(ctx context.Context, actor string, id int64, input identity.UpdateResidentInput) (*identity.Account, error)
	DeleteOwnedUserAs(ctx context.Context, actor string, id int64) error
	SetActivationAs(ctx context.Context, actor string, id int64, active bool) error
	BatchDeleteUsers(ctx context.Context, actor string, ids []int64) (identity.BatchDeleteResult, error)
	BatchActivateUsers(ctx context.Context, actor string, ids []int64) (identity.BatchActivateResult, error)
	ChangePassword(ctx context.Context, subject string, input identity.ChangePasswordInput) error
	ResidentForUser(ctx context.Context, userID int64) (*identity.Resident, error)
}

// InternalService is the service-to-service port used by the internal
// handlers.
type InternalService interface {
	GetAccountByID(ctx context.Context, id int64) (*identity.Account, error)
	GetAccountByUsername(ctx context.Context, name string) (*identity.Account, error)
	ListAccounts(ctx context.Context) ([]identity.Account, error)
	CreateUserAs(ctx context.Context, actor string, input identity.CreateUserInput) (*identity.Account, error)
	UpdateUserAs(ctx context.Context, actor string, id int64, input identity.UpdateUserInput) (*identity.Account, error)
	DeleteOwnedUserAs(ctx context.Context, actor string, id int64) error
	SetActivationAs(ctx context.Context, actor string, id int64, active bool) error
	ResidentByID(ctx context.Context, id int64) (*identity.Resident, error)
	ResidentForUser(ctx context.Context, userID int64) (*identity.Resident, error)
	ListResidents(ctx context.Context, filter identity.ResidentFilter) ([]identity.ResidentWithUser, error)
	ResidentsByIDs(ctx context.Context, ids []int64) ([]identity.Resident, error)
}
