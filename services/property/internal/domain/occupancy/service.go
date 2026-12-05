package occupancy

import (
	"context"
	"fmt"
	"strings"
)

// Service applies occupancy business rules on top of a Repository.
type Service struct {
	repository Repository
}

// NewService creates an occupancy service.
func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) repositoryOrError() (Repository, error) {
	if s.repository == nil {
		return nil, ErrRepositoryNotConfigured
	}
	return s.repository, nil
}

// GetApartment returns one apartment snapshot.
func (s *Service) GetApartment(ctx context.Context, id int64) (*Apartment, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return nil, err
	}
	if id <= 0 {
		return nil, ErrApartmentNotFound
	}
	return repository.GetApartment(ctx, id)
}

// GetApartmentByNumber returns one apartment by exact apartment number.
func (s *Service) GetApartmentByNumber(ctx context.Context, number string) (*Apartment, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return nil, err
	}
	if number == "" {
		return nil, ErrApartmentNotFound
	}
	return repository.GetApartmentByNumber(ctx, number)
}

// ListApartments returns every apartment ordered by apartment ID. It is used
// by internal read models that need the full portfolio, such as utility bill
// preparation.
func (s *Service) ListApartments(ctx context.Context) ([]Apartment, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return nil, err
	}
	return repository.ListApartments(ctx)
}

// ListApartmentsByFloors returns apartments on the given floors ordered by
// apartment ID. It is used by billing to resolve the core floors filter.
func (s *Service) ListApartmentsByFloors(ctx context.Context, floors []int32) ([]Apartment, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return nil, err
	}
	if len(floors) == 0 {
		return make([]Apartment, 0), nil
	}
	return repository.ListApartmentsByFloors(ctx, floors)
}

// ListOccupants returns the ACTIVE occupants of an apartment ordered by
// resident ID.
func (s *Service) ListOccupants(ctx context.Context, apartmentID int64) ([]Occupant, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return nil, err
	}
	if apartmentID <= 0 {
		return nil, ErrApartmentNotFound
	}
	return repository.ListOccupants(ctx, apartmentID)
}

// Assign adds a resident to an apartment. It is idempotent per
// (apartmentID, residentID); requestID is an optional dedupe/audit key and is
// not persisted by v1.
func (s *Service) Assign(ctx context.Context, apartmentID, residentID int64, requestID string) (AssignResult, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return AssignResult{}, err
	}
	if apartmentID <= 0 {
		return AssignResult{}, ErrApartmentNotFound
	}
	if residentID <= 0 {
		return AssignResult{}, ErrInvalidResidentID
	}
	return repository.Assign(ctx, apartmentID, residentID, requestID)
}

// Remove ends a resident's occupancy. It is idempotent: removing again when
// no ACTIVE occupancy exists returns the current apartment status.
func (s *Service) Remove(ctx context.Context, apartmentID, residentID int64) (RemoveResult, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return RemoveResult{}, err
	}
	if apartmentID <= 0 {
		return RemoveResult{}, ErrApartmentNotFound
	}
	if residentID <= 0 {
		return RemoveResult{}, ErrInvalidResidentID
	}
	return repository.Remove(ctx, apartmentID, residentID)
}

// ListResidentApartments returns apartments where the resident is active,
// ordered by apartment ID.
func (s *Service) ListResidentApartments(ctx context.Context, residentID int64) ([]ResidentApartment, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return nil, err
	}
	if residentID <= 0 {
		return nil, ErrResidentNotFound
	}
	return repository.ListResidentApartments(ctx, residentID)
}

// SyncResidentApartments applies a full-set sync: the supplied numbers become
// the resident's apartment set. Apartment numbers are matched exactly and
// duplicates are collapsed.
func (s *Service) SyncResidentApartments(ctx context.Context, residentID int64, apartmentNumbers []string) (SyncResult, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return SyncResult{}, err
	}
	if residentID <= 0 {
		return SyncResult{}, ErrResidentNotFound
	}
	return repository.SyncResidentApartments(ctx, residentID, apartmentNumbers)
}

// MarkBillingComplete acknowledges that billing created the initial bills for
// the resident's first occupancy in apartmentNumber. It is idempotent and
// returns ErrOccupancyNotFound when no ACTIVE occupancy exists.
func (s *Service) MarkBillingComplete(ctx context.Context, residentID int64, apartmentNumber string) error {
	repository, err := s.repositoryOrError()
	if err != nil {
		return err
	}
	if residentID <= 0 {
		return ErrResidentNotFound
	}
	if strings.TrimSpace(apartmentNumber) == "" {
		return ErrApartmentNotFound
	}
	return repository.MarkBillingComplete(ctx, residentID, apartmentNumber)
}

// UpsertProjection upserts the resident read model. The projection residentId
// must match the path ID; it never touches occupancies.
func (s *Service) UpsertProjection(ctx context.Context, residentID int64, projection Projection) error {
	repository, err := s.repositoryOrError()
	if err != nil {
		return err
	}
	if residentID <= 0 || projection.ResidentID <= 0 {
		return ErrInvalidResidentID
	}
	if projection.ResidentID != residentID {
		return ErrResidentIDMismatch
	}
	if strings.TrimSpace(projection.FullName) == "" {
		return fmt.Errorf("%w: fullName is required", ErrInvalidProjection)
	}
	return repository.UpsertProjection(ctx, projection)
}

// DeleteProjection removes the resident read model if present. It is
// idempotent and leaves occupancies untouched.
func (s *Service) DeleteProjection(ctx context.Context, residentID int64) error {
	repository, err := s.repositoryOrError()
	if err != nil {
		return err
	}
	if residentID <= 0 {
		return nil
	}
	return repository.DeleteProjection(ctx, residentID)
}
