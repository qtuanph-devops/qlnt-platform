// Package identity contains the user, resident and authentication domain.
//
// The package is deliberately free of HTTP, PostgreSQL and Redis details: the
// service depends on ports declared in ports.go and the adapters live in
// internal/repository and internal/security.
package identity

import "time"

// Account roles stored in users.role. The JWT layer maps them to ROLE_ADMIN and
// ROLE_USER, while the public admin API exposes the raw values.
const (
	RoleAdmin = "ADMIN"
	RoleUser  = "USER"
)

// Resident role is the legacy residents.role value. Identity never promotes it:
// the user row owns authentication roles.
const ResidentRole = "RESIDENT"

// SuperAdminUsername is the built-in administrator that may edit every other
// account. The rule mirrors the Java core.
const SuperAdminUsername = "admin"

// Resident statuses accepted by the core enum.
const (
	StatusThuongTru = "THUONGTRU"
	StatusTamTru    = "TAMTRU"
	StatusTamVang   = "TAMVANG"
)

// IsValidRole reports whether role is one of the two persisted account roles.
func IsValidRole(role string) bool {
	return role == RoleAdmin || role == RoleUser
}

// IsValidResidentStatus reports whether status is a known resident status.
func IsValidResidentStatus(status string) bool {
	switch status {
	case StatusThuongTru, StatusTamTru, StatusTamVang:
		return true
	default:
		return false
	}
}

// User is a row of users. PasswordHash is never serialized by the HTTP layer.
type User struct {
	ID           int64
	Name         string
	PasswordHash string `json:"-"`
	Role         string
	Activation   bool
	ResidentID   *int64
	DateCreated  string
}

// Resident is a row of residents plus its apartment numbers. ApartmentNumbers
// is always non-nil so JSON renders [] instead of null.
type Resident struct {
	ID               int64
	FullName         string
	Email            string
	Phone            *string
	Age              *int64
	Gender           *string
	ApartmentNumbers []string
	Role             string
	Status           *string
	CreatedAt        time.Time
}

// Account joins a user with its optional resident row.
type Account struct {
	User     User
	Resident *Resident
}

// ResidentWithUser is a resident enriched with the owning user fields required
// by the internal resident list.
type ResidentWithUser struct {
	Resident   Resident
	Username   *string
	Activation *bool
}

// UserSummary is the admin list item defined by the contract.
type UserSummary struct {
	ID               int64
	Name             string
	Role             string
	Activation       bool
	CanEdit          bool
	FullName         string
	ApartmentNumbers []string
	Email            string
	Phone            *string
	Age              *int64
	Status           *string
}

// RegistrationSession is the validated registration stored in Redis until the
// OTP is verified. PasswordHash is stored instead of the plaintext password.
type RegistrationSession struct {
	Name             string    `json:"name"`
	PasswordHash     string    `json:"passwordHash"`
	FullName         string    `json:"fullName"`
	Age              *int64    `json:"age,omitempty"`
	Phone            string    `json:"phone"`
	Email            string    `json:"email"`
	ApartmentNumbers []string  `json:"apartmentNumbers"`
	CreatedAt        time.Time `json:"createdAt"`
}

// RegistrationInput is the validated payload of POST /api/auth/register.
type RegistrationInput struct {
	Name             string
	Password         string
	FullName         string
	Age              *int64
	Phone            string
	Email            string
	ApartmentNumbers []string
}

// ResetPasswordInput is the payload of POST /api/auth/reset-password.
type ResetPasswordInput struct {
	Username    string
	Email       string
	OTP         string
	NewPassword string
}

// ChangePasswordInput is the payload of the change-password endpoints.
type ChangePasswordInput struct {
	UserID      int64
	OldPassword string
	NewPassword string
}

// CreateUserInput is shared by the public admin add endpoint and the internal
// create endpoint. Activation defaults to true when nil.
type CreateUserInput struct {
	Name             string
	Password         string
	Role             string
	Activation       *bool
	FullName         string
	Age              *int64
	Phone            string
	Email            string
	ApartmentNumbers []string
	Status           *string
}

// UpdateUserInput is the full internal update payload. Nil fields are left
// unchanged.
type UpdateUserInput struct {
	Name             *string
	Password         *string
	Role             *string
	Activation       *bool
	FullName         *string
	Age              *int64
	Phone            *string
	Email            *string
	ApartmentNumbers *[]string
	Status           *string
}

// UpdateResidentInput is the public admin edit payload (ResidentDTO). Nil
// fields are left unchanged.
type UpdateResidentInput struct {
	Role             *string
	FullName         *string
	Age              *int64
	Phone            *string
	ApartmentNumbers *[]string
	Status           *string
}

// ResidentFilter is the supported filter set of GET /internal/v1/residents.
// Status filters residents.status; Role filters the owning user's role.
type ResidentFilter struct {
	FullName   string
	Username   string
	Role       string
	Status     string
	Activation *bool
	Logic      string
}

// IsOR reports whether the filter uses OR semantics. Anything other than an
// explicit OR is treated as the default AND.
func (f ResidentFilter) IsOR() bool {
	return f.Logic == "OR"
}

// BatchDeleteResult is the response of POST /api/admin/users/batch/delete.
type BatchDeleteResult struct {
	Success      bool
	DeletedCount int
	FailedIDs    []int64
}

// BatchActivateResult is the response of POST /api/admin/users/batch/activate.
type BatchActivateResult struct {
	Success        bool
	ActivatedCount int
	FailedIDs      []int64
}

// NewAccount is the repository input for a fully resolved account. Password
// hashing happens in the service, never in the repository.
type NewAccount struct {
	Name             string
	PasswordHash     string
	Role             string
	Activation       bool
	DateCreated      string
	FullName         string
	Email            string
	Phone            *string
	Age              *int64
	Gender           *string
	ApartmentNumbers []string
	Status           *string
}

// AccountUpdate describes a partial account update. Nil fields are unchanged;
// a non-nil ApartmentNumbers replaces the whole set.
type AccountUpdate struct {
	Name             *string
	PasswordHash     *string
	Role             *string
	Activation       *bool
	FullName         *string
	Email            *string
	Phone            *string
	Age              *int64
	Gender           *string
	ApartmentNumbers *[]string
	Status           *string
}
