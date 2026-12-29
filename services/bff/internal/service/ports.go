// Package service orchestrates the BFF use cases across Identity, Property and
// Billing. It has no knowledge of HTTP.
package service

import (
	"context"

	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/model"
)

// IdentityAPI is the Identity port used by the BFF.
type IdentityAPI interface {
	GetUser(ctx context.Context, id int64) (*model.User, error)
	GetUserByUsername(ctx context.Context, username string) (*model.User, error)
	GetResident(ctx context.Context, id int64) (*model.Resident, error)
	GetResidentByUser(ctx context.Context, userID int64) (*model.Resident, error)
	ListUsers(ctx context.Context) ([]model.User, error)
	CreateUser(ctx context.Context, actor string, input model.CreateUserInput) (*model.User, error)
	UpdateUser(ctx context.Context, actor string, id int64, input model.UpdateUserInput) error
	DeleteUser(ctx context.Context, actor string, id int64) error
	ActivateUser(ctx context.Context, actor string, id int64) error
	DeactivateUser(ctx context.Context, actor string, id int64) error
	ListResidents(ctx context.Context, filter model.UserFilter) ([]model.Resident, error)
	BatchGetResidents(ctx context.Context, ids []int64) ([]model.Resident, error)
}

// PropertyAPI is the Property port used by the BFF.
type PropertyAPI interface {
	GetApartmentByNumber(ctx context.Context, number string) (*model.Apartment, error)
	ListApartments(ctx context.Context) ([]model.Apartment, error)
	ListOccupants(ctx context.Context, apartmentID int64) ([]model.Occupant, error)
	UpsertProjection(ctx context.Context, projection model.Projection) error
	DeleteProjection(ctx context.Context, residentID int64) error
	SyncResidentApartments(ctx context.Context, residentID int64, apartmentNumbers []string) (*model.SyncResult, error)
	MarkBillingComplete(ctx context.Context, residentID int64, apartmentNumber string) error
}

// BillingAPI is the Billing port used by the BFF.
type BillingAPI interface {
	ListBillsByApartment(ctx context.Context, apartmentNumber string) ([]model.Bill, error)
	CreateFirstOccupancyBills(ctx context.Context, apartmentNumber, requestID string) error
}
