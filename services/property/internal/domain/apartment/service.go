package apartment

import "context"

// Service applies apartment business rules on top of a Repository.
type Service struct {
	repository Repository
}

// NewService creates an apartment service.
func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) repositoryOrError() (Repository, error) {
	if s.repository == nil {
		return nil, ErrRepositoryNotConfigured
	}
	return s.repository, nil
}

// List returns every apartment ordered by ID.
func (s *Service) List(ctx context.Context) ([]Apartment, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return nil, err
	}
	return repository.List(ctx)
}

// Filter returns apartments matching filter.
//
// Core semantics: AND with no conditions returns every apartment, while OR
// with no conditions returns an empty array (not every apartment).
func (s *Service) Filter(ctx context.Context, filter Filter) ([]Apartment, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return nil, err
	}
	if filter.Logic == FilterLogicOr && !filter.HasConditions() {
		return make([]Apartment, 0), nil
	}
	return repository.Filter(ctx, filter)
}

// Floors returns the distinct apartment floors in ascending order.
func (s *Service) Floors(ctx context.Context) ([]int32, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return nil, err
	}
	return repository.Floors(ctx)
}

// BatchUpdateStatus sets status on the apartments that exist in ids and
// returns the number of updated apartments. IDs that do not exist are ignored.
func (s *Service) BatchUpdateStatus(ctx context.Context, ids []int64, status string) (int64, error) {
	updated, err := s.UpdateStatusByIDs(ctx, ids, status)
	if err != nil {
		return 0, err
	}
	return int64(updated), nil
}
