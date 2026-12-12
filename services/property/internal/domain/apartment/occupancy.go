package apartment

import "context"

// ResidentView is the resident shape expected by the admin apartment residents
// endpoint. Nullable projection columns stay pointers so handlers can preserve
// JSON nulls.
type ResidentView struct {
	ID               int64
	FullName         string
	Email            *string
	Phone            *string
	Age              *int64
	Gender           *string
	ApartmentNumbers []string
	Role             *string
	Status           *string
}

// ListResidents returns the resident projection rows attached to the
// apartment. Missing projections are skipped, matching the core admin
// endpoint. ErrNotFound distinguishes an unknown apartment (404 []) from an
// existing apartment without residents (200 []).
func (s *Service) ListResidents(ctx context.Context, apartmentID int64) ([]ResidentView, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return nil, err
	}
	return repository.ListResidents(ctx, apartmentID)
}

// SetStatus updates one apartment status. It is used by the internal occupancy
// API (T5).
func (s *Service) SetStatus(ctx context.Context, id int64, status string) error {
	repository, err := s.repositoryOrError()
	if err != nil {
		return err
	}
	if status == "" {
		return ErrEmptyStatus
	}
	if !IsValidStatus(status) {
		return ErrInvalidStatus
	}
	return repository.SetStatus(ctx, id, status)
}

// UpdateStatusByIDs updates the status of the given apartments and returns the
// number of apartments that actually exist. Unknown IDs are ignored.
func (s *Service) UpdateStatusByIDs(ctx context.Context, ids []int64, status string) (int, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, ErrEmptyIDs
	}
	if status == "" {
		return 0, ErrEmptyStatus
	}
	if !IsValidStatus(status) {
		return 0, ErrInvalidStatus
	}
	return repository.UpdateStatusByIDs(ctx, ids, status)
}

// ListOccupantIDs returns the active resident IDs of an apartment. It is used
// by the internal occupancy API (T5).
func (s *Service) ListOccupantIDs(ctx context.Context, apartmentID int64) ([]int64, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return nil, err
	}
	return repository.ListOccupantIDs(ctx, apartmentID)
}
