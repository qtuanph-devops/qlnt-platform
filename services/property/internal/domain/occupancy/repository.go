package occupancy

import "context"

// Repository is the persistence port for occupancy, internal apartment reads
// and the resident projection read model.
//
// Write operations (Assign, Remove, SyncResidentApartments) must be atomic:
// they lock the affected apartment rows FOR UPDATE, mutate occupancies and
// update the apartment status in one transaction.
type Repository interface {
	// GetApartment returns one apartment snapshot or ErrApartmentNotFound.
	GetApartment(ctx context.Context, id int64) (*Apartment, error)
	// GetApartmentByNumber returns one apartment by exact, case-sensitive
	// apartment number or ErrApartmentNotFound.
	GetApartmentByNumber(ctx context.Context, number string) (*Apartment, error)
	// ListApartments returns every apartment ordered by apartment ID.
	ListApartments(ctx context.Context) ([]Apartment, error)
	// ListApartmentsByFloors returns apartments on the given floors ordered by
	// apartment ID. An empty floor list returns an empty slice.
	ListApartmentsByFloors(ctx context.Context, floors []int32) ([]Apartment, error)
	// ListOccupants returns ACTIVE occupants ordered by resident ID. It
	// returns ErrApartmentNotFound when the apartment does not exist.
	ListOccupants(ctx context.Context, apartmentID int64) ([]Occupant, error)
	// Assign creates an ACTIVE occupancy idempotently per
	// (apartmentID, residentID). It returns ErrApartmentNotFound or
	// ErrResidentNotFound when either side is missing.
	Assign(ctx context.Context, apartmentID, residentID int64, requestID string) (AssignResult, error)
	// Remove ends an ACTIVE occupancy idempotently and returns the apartment
	// status afterwards. It returns ErrApartmentNotFound when the apartment
	// does not exist.
	Remove(ctx context.Context, apartmentID, residentID int64) (RemoveResult, error)
	// ListResidentApartments returns apartments with an ACTIVE occupancy for
	// the resident ordered by apartment ID. It returns ErrResidentNotFound
	// when the projection does not exist.
	ListResidentApartments(ctx context.Context, residentID int64) ([]ResidentApartment, error)
	// SyncResidentApartments applies a full-set sync in one transaction. It
	// returns ErrResidentNotFound for a missing projection and
	// *ApartmentNumberNotFoundError for the first unknown number.
	SyncResidentApartments(ctx context.Context, residentID int64, apartmentNumbers []string) (SyncResult, error)
	// MarkBillingComplete marks the resident's ACTIVE occupancy in
	// apartmentNumber as billed. It is idempotent and returns
	// ErrOccupancyNotFound when no ACTIVE occupancy exists for the pair.
	MarkBillingComplete(ctx context.Context, residentID int64, apartmentNumber string) error
	// UpsertProjection inserts or updates resident_projection. It never
	// touches occupancies or the source residents table.
	UpsertProjection(ctx context.Context, projection Projection) error
	// DeleteProjection removes the projection if present. It is idempotent
	// and never touches occupancies.
	DeleteProjection(ctx context.Context, residentID int64) error
}
