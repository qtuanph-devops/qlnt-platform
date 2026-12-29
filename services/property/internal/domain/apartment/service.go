package apartment

import (
	"context"
	"time"
)

const defaultCacheTTL = 90 * time.Second

// Cache provides optional fail-open epoch-versioned caching.
type Cache interface {
	Epoch(ctx context.Context) string
	BumpEpoch(ctx context.Context)
	Get(ctx context.Context, key string, dst any) bool
	Set(ctx context.Context, key string, val any, ttl time.Duration)
	Del(ctx context.Context, keys ...string)
}

// Service applies apartment business rules on top of a Repository.
type Service struct {
	repository Repository
	cache      Cache
}

// NewService creates an apartment service.
func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

// SetCache configures optional fail-open Redis caching.
func (s *Service) SetCache(cache Cache) {
	s.cache = cache
}

func (s *Service) cacheKey(ctx context.Context, suffix string) string {
	return "v" + s.cache.Epoch(ctx) + ":" + suffix
}

func (s *Service) bumpCache(ctx context.Context) {
	if s.cache != nil {
		s.cache.BumpEpoch(ctx)
	}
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
	if s.cache != nil {
		key := s.cacheKey(ctx, "apt:list")
		var cached []Apartment
		if s.cache.Get(ctx, key, &cached) {
			return cached, nil
		}
		items, err := repository.List(ctx)
		if err != nil {
			return nil, err
		}
		s.cache.Set(ctx, key, items, defaultCacheTTL)
		return items, nil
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
	if s.cache != nil {
		key := s.cacheKey(ctx, "apt:floors")
		var cached []int32
		if s.cache.Get(ctx, key, &cached) {
			return cached, nil
		}
		floors, err := repository.Floors(ctx)
		if err != nil {
			return nil, err
		}
		s.cache.Set(ctx, key, floors, defaultCacheTTL)
		return floors, nil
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
