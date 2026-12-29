// Package apartment contains the apartment domain model, filters and services.
//
// The vocabulary mirrors the Java core (services/core): enum values are
// uppercase and case-sensitive, including the historical PENHOUSE spelling.
package apartment

import "errors"

// Status is the lifecycle status of an apartment.
type Status string

const (
	// StatusOccupied means the apartment has permanent residents.
	StatusOccupied Status = "OCCUPIED"
	// StatusVacant means the apartment has no resident.
	StatusVacant Status = "VACANT"
	// StatusRent means the apartment is rented.
	StatusRent Status = "RENT"
)

// Type is the apartment type.
type Type string

const (
	// TypeKiot is a kiosk apartment.
	TypeKiot Type = "KIOT"
	// TypeStandard is a standard apartment.
	TypeStandard Type = "STANDARD"
	// TypePenhouse keeps the core spelling (not PENTHOUSE) for contract parity.
	TypePenhouse Type = "PENHOUSE"
)

var (
	// ErrNotFound is returned when an apartment does not exist.
	ErrNotFound = errors.New("apartment not found")
	// ErrEmptyIDs is returned when a batch update has no apartment IDs.
	ErrEmptyIDs = errors.New("apartment IDs must not be empty")
	// ErrEmptyStatus is returned when a batch update has no status.
	ErrEmptyStatus = errors.New("apartment status must not be empty")
	// ErrInvalidStatus is returned when a batch update uses an unknown status.
	ErrInvalidStatus = errors.New("invalid apartment status")
	// ErrRepositoryNotConfigured guards against a nil repository.
	ErrRepositoryNotConfigured = errors.New("apartment repository is not configured")
)

// Apartment is a row of the apartments table enriched with the resident names
// projected from the identity service.
//
// Status and Type are nullable in the database, so they are pointers. The
// public list DTO calls .name() on them in the Java core and fails with a 500
// when either is null; the handler reproduces that behavior.
type Apartment struct {
	ID              int64
	ApartmentNumber string
	RoomNumber      string
	Floor           *int32
	Area            *float64
	Status          *string
	Type            *string
	ResidentName    string
	// ResidentIDs is populated by admin-oriented reads (GetByID/GetByNumber/
	// ListAll) so T4 handlers do not need a second query.
	ResidentIDs []int64
}

// IsValidStatus reports whether value is an exact, case-sensitive status.
func IsValidStatus(value string) bool {
	switch Status(value) {
	case StatusOccupied, StatusVacant, StatusRent:
		return true
	default:
		return false
	}
}

// IsValidType reports whether value is an exact, case-sensitive type.
func IsValidType(value string) bool {
	switch Type(value) {
	case TypeKiot, TypeStandard, TypePenhouse:
		return true
	default:
		return false
	}
}

// FilterLogic selects how filter conditions are combined.
type FilterLogic string

const (
	// FilterLogicAnd requires every condition to match (core default).
	FilterLogicAnd FilterLogic = "AND"
	// FilterLogicOr matches the union of the conditions.
	FilterLogicOr FilterLogic = "OR"
)

// Filter holds already-parsed apartment filter values. Invalid query values
// are dropped before a Filter reaches the repository.
type Filter struct {
	ApartmentNumber string
	RoomNumber      string
	Floors          []int32
	MinArea         *float64
	MaxArea         *float64
	Statuses        []string
	Types           []string
	Logic           FilterLogic
}

// HasConditions reports whether at least one filter condition is present.
func (f Filter) HasConditions() bool {
	return f.ApartmentNumber != "" ||
		f.RoomNumber != "" ||
		len(f.Floors) > 0 ||
		f.MinArea != nil ||
		f.MaxArea != nil ||
		len(f.Statuses) > 0 ||
		len(f.Types) > 0
}
