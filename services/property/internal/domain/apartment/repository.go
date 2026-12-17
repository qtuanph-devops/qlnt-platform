package apartment

import "context"

// Repository is the persistence port for the apartment domain.
type Repository interface {
	// List returns every apartment ordered by ID.
	List(ctx context.Context) ([]Apartment, error)
	// ListAll returns every apartment ordered by ID with ResidentIDs loaded.
	// It is the admin read model; BillIDs are owned by billing and are left to
	// the handler to render as an empty array.
	ListAll(ctx context.Context) ([]Apartment, error)
	// Filter returns apartments matching filter ordered by ID. An OR filter
	// with no conditions must return an empty slice.
	Filter(ctx context.Context, filter Filter) ([]Apartment, error)
	// Floors returns the distinct apartment floors in ascending order.
	Floors(ctx context.Context) ([]int32, error)
	// GetByID returns one apartment with ResidentIDs loaded.
	GetByID(ctx context.Context, id int64) (*Apartment, error)
	// GetByNumber returns one apartment by apartment number with ResidentIDs
	// loaded.
	GetByNumber(ctx context.Context, number string) (*Apartment, error)
	// Create inserts an apartment. New apartments are always VACANT; the core
	// ignores status on create.
	Create(ctx context.Context, input CreateInput) (*Apartment, error)
	// Update applies the core edit semantics: apartmentNumber is the lookup
	// key; only roomNumber, floor, area and status are changed.
	Update(ctx context.Context, input UpdateInput) error
	// Delete removes an apartment and its occupancies. It is idempotent.
	Delete(ctx context.Context, id int64) error
	// ListResidents returns the resident projection rows attached to the
	// apartment. It returns ErrNotFound when the apartment does not exist.
	ListResidents(ctx context.Context, apartmentID int64) ([]ResidentView, error)
	// SetStatus updates one apartment status and returns ErrNotFound when the
	// apartment does not exist.
	SetStatus(ctx context.Context, id int64, status string) error
	// UpdateStatusByIDs updates the status of the given apartments and returns
	// the number of rows actually matched.
	UpdateStatusByIDs(ctx context.Context, ids []int64, status string) (int, error)
	// ListOccupantIDs returns the active resident IDs of an apartment.
	ListOccupantIDs(ctx context.Context, apartmentID int64) ([]int64, error)
}
