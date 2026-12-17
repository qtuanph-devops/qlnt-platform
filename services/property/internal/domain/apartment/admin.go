package apartment

import "context"

// CreateInput is the write model for creating an apartment.
//
// Status is intentionally absent: the core ignores status on create and new
// apartments are always VACANT. ApartmentNumber and RoomNumber are pointers so
// a missing JSON field is inserted as NULL and surfaces the same database
// not-null failure as the core instead of silently inserting an empty string.
type CreateInput struct {
	ApartmentNumber *string
	RoomNumber      *string
	Floor           *int32
	Area            *float64
	Type            *string
}

// UpdateInput is the write model for editing an apartment. ApartmentNumber is
// the lookup key (the core ignores id). Only RoomNumber, Floor, Area and
// Status are applied; Type and ApartmentNumber are never updated.
type UpdateInput struct {
	ApartmentNumber string
	RoomNumber      *string
	Floor           *int32
	Area            *float64
	Status          *string
}

// GetByID returns one apartment with ResidentIDs loaded.
func (s *Service) GetByID(ctx context.Context, id int64) (*Apartment, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return nil, err
	}
	return repository.GetByID(ctx, id)
}

// GetByNumber returns one apartment by apartment number with ResidentIDs
// loaded.
func (s *Service) GetByNumber(ctx context.Context, number string) (*Apartment, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return nil, err
	}
	return repository.GetByNumber(ctx, number)
}

// ListAll returns the admin list model: every apartment ordered by ID with
// ResidentIDs loaded.
func (s *Service) ListAll(ctx context.Context) ([]Apartment, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return nil, err
	}
	return repository.ListAll(ctx)
}

// Create inserts an apartment. Status is always VACANT, matching the core.
func (s *Service) Create(ctx context.Context, input CreateInput) (*Apartment, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return nil, err
	}
	return repository.Create(ctx, input)
}

// Update edits an apartment found by apartment number, matching the core.
func (s *Service) Update(ctx context.Context, input UpdateInput) error {
	repository, err := s.repositoryOrError()
	if err != nil {
		return err
	}
	return repository.Update(ctx, input)
}

// Delete removes an apartment. It is idempotent and does not fail when the
// apartment does not exist (core deleteById behavior).
func (s *Service) Delete(ctx context.Context, id int64) error {
	repository, err := s.repositoryOrError()
	if err != nil {
		return err
	}
	return repository.Delete(ctx, id)
}
