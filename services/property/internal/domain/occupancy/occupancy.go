// Package occupancy contains the occupancy and resident-projection domain
// model for the internal service-to-service API.
//
// The package is deliberately independent from the public apartment domain:
// internal callers need apartment snapshots, occupants and resident apartment
// sets, while the public API needs the Java-compatible list/admin shapes.
package occupancy

import "errors"

// Occupancy statuses stored in apartment_occupancies.status.
const (
	// StatusActive marks a resident currently living in an apartment.
	StatusActive = "ACTIVE"
	// StatusEnded marks a finished occupancy.
	StatusEnded = "ENDED"
)

// Apartment statuses used by occupancy transitions. They mirror the apartment
// domain enum values exactly (uppercase, case-sensitive).
const (
	StatusVacant   = "VACANT"
	StatusRent     = "RENT"
	StatusOccupied = "OCCUPIED"
)

// Billing statuses stored in apartment_occupancies.billing_status.
const (
	// BillingStatusPending marks a first occupancy whose initial bills have
	// not been acknowledged by billing yet.
	BillingStatusPending = "PENDING"
	// BillingStatusDone marks an occupancy whose billing obligation is settled
	// or not applicable (second and later occupants).
	BillingStatusDone = "DONE"
)

var (
	// ErrApartmentNotFound is returned when the apartment does not exist.
	ErrApartmentNotFound = errors.New("apartment not found")
	// ErrResidentNotFound is returned when the resident projection does not
	// exist.
	ErrResidentNotFound = errors.New("resident not found")
	// ErrInvalidResidentID is returned when a resident ID is not positive.
	ErrInvalidResidentID = errors.New("invalid residentId")
	// ErrResidentIDMismatch is returned when the projection body residentId
	// does not match the path ID.
	ErrResidentIDMismatch = errors.New("residentId does not match path")
	// ErrInvalidProjection is returned when the projection body fails basic
	// read-model validation, such as an empty fullName.
	ErrInvalidProjection = errors.New("invalid projection")
	// ErrRepositoryNotConfigured guards against a nil repository.
	ErrRepositoryNotConfigured = errors.New("occupancy repository is not configured")
	// ErrOccupancyNotFound is returned when the resident has no ACTIVE
	// occupancy in the requested apartment.
	ErrOccupancyNotFound = errors.New("active occupancy not found")
)

// ApartmentNumberNotFoundError reports a sync request containing an apartment
// number that does not exist. The handler renders it as a 400 with the number
// in the error message.
type ApartmentNumberNotFoundError struct {
	Number string
}

// Error implements error.
func (e *ApartmentNumberNotFoundError) Error() string {
	return "apartment not found: " + e.Number
}

// Apartment is the internal snapshot of an apartment row.
//
// Status and Type are nullable in the database, so they stay pointers and are
// rendered as JSON null when unset.
type Apartment struct {
	ID              int64
	ApartmentNumber string
	RoomNumber      string
	Floor           *int32
	Area            *float64
	Status          *string
	Type            *string
}

// Occupant is a resident with an ACTIVE occupancy, enriched from
// resident_projection. A missing projection is skipped by the repository.
type Occupant struct {
	ResidentID int64
	FullName   string
	Email      *string
	Phone      *string
	Age        *int64
	Gender     *string
	Status     *string
	Role       *string
}

// ResidentApartment is an apartment where the resident has an ACTIVE
// occupancy. Status is the apartment status, not the occupancy status.
type ResidentApartment struct {
	ApartmentID     int64
	ApartmentNumber string
	Status          *string
}

// AssignResult is the outcome of assigning a resident to an apartment.
type AssignResult struct {
	// FirstOccupancy is true when this assignment created the first ACTIVE
	// occupancy of the apartment.
	FirstOccupancy bool
	// ApartmentStatus is the apartment status after the assignment.
	ApartmentStatus *string
}

// RemoveResult is the outcome of ending a resident's occupancy.
type RemoveResult struct {
	// BecameVacant is true only when the apartment moved from RENT to VACANT.
	BecameVacant bool
	// ApartmentStatus is the apartment status after the removal.
	ApartmentStatus *string
}

// SyncResult is the outcome of a full-set apartment sync for one resident.
type SyncResult struct {
	Added                          []string
	Removed                        []string
	FirstOccupancyApartmentNumbers []string
	// FirstOccupancy lists every ACTIVE occupancy of the resident with
	// billing_status=PENDING, ordered by apartment ID. It includes pending
	// occupancies created by earlier syncs, so a caller can retry after a
	// billing failure without re-billing second occupants.
	FirstOccupancy []FirstOccupancy
}

// FirstOccupancy identifies an ACTIVE occupancy whose initial bills have not
// been acknowledged by billing yet.
type FirstOccupancy struct {
	ApartmentNumber string
	OccupancyID     int64
}

// Projection is the read model of a resident owned by identity.
type Projection struct {
	ResidentID int64
	FullName   string
	Email      *string
	Phone      *string
	Age        *int64
	Gender     *string
	Status     *string
	Role       *string
}
