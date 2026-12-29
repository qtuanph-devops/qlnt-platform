package billing

import "context"

// UpdateFeeUnit validates and replaces the singleton fee unit. The ID is always
// forced to 1 because the table is a singleton.
func (s *Service) UpdateFeeUnit(ctx context.Context, unit FeeUnit) (*FeeUnit, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return nil, err
	}
	if err := unit.ValidateRates(); err != nil {
		return nil, err
	}
	unit.ID = 1
	updated, err := repository.UpdateFeeUnit(ctx, unit)
	if err != nil {
		return nil, err
	}
	s.bumpCache(ctx)
	return updated, nil
}

// PendingOutbox returns unpublished outbox events. The limit is clamped to a
// safe range so a caller cannot request an unbounded response.
func (s *Service) PendingOutbox(ctx context.Context, limit int) ([]OutboxEvent, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	events, err := repository.PendingOutbox(ctx, limit)
	if err != nil {
		return nil, err
	}
	if events == nil {
		events = make([]OutboxEvent, 0)
	}
	return events, nil
}

// AckOutbox marks an event published. Repeating the call for the same ID is a
// no-op so an at-least-once consumer can retry safely.
func (s *Service) AckOutbox(ctx context.Context, id int64) error {
	if id <= 0 {
		return &ValidationError{Field: "id", Message: "must be a positive integer"}
	}
	repository, err := s.repositoryOrError()
	if err != nil {
		return err
	}
	return repository.AckOutbox(ctx, id)
}
