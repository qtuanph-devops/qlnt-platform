package apartment

import (
	"context"
	"strconv"
)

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
	if s.cache != nil {
		key := s.cacheKey(ctx, "apt:id:"+strconv.FormatInt(id, 10))
		var cached Apartment
		if s.cache.Get(ctx, key, &cached) {
			return &cached, nil
		}
		item, err := repository.GetByID(ctx, id)
		if err != nil {
			return nil, err
		}
		s.cache.Set(ctx, key, item, defaultCacheTTL)
		return item, nil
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
	if s.cache != nil {
		key := s.cacheKey(ctx, "apt:num:"+number)
		var cached Apartment
		if s.cache.Get(ctx, key, &cached) {
			return &cached, nil
		}
		item, err := repository.GetByNumber(ctx, number)
		if err != nil {
			return nil, err
		}
		s.cache.Set(ctx, key, item, defaultCacheTTL)
		return item, nil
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
	if s.cache != nil {
		key := s.cacheKey(ctx, "apt:all")
		var cached []Apartment
		if s.cache.Get(ctx, key, &cached) {
			return cached, nil
		}
		items, err := repository.ListAll(ctx)
		if err != nil {
			return nil, err
		}
		s.cache.Set(ctx, key, items, defaultCacheTTL)
		return items, nil
	}
	return repository.ListAll(ctx)
}

// Create inserts an apartment. Status is always VACANT, matching the core.
func (s *Service) Create(ctx context.Context, input CreateInput) (*Apartment, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return nil, err
	}
	created, err := repository.Create(ctx, input)
	if err != nil {
		return nil, err
	}
	s.bumpCache(ctx)
	return created, nil
}

// Update edits an apartment found by apartment number, matching the core.
func (s *Service) Update(ctx context.Context, input UpdateInput) error {
	repository, err := s.repositoryOrError()
	if err != nil {
		return err
	}
	if err := repository.Update(ctx, input); err != nil {
		return err
	}
	s.bumpCache(ctx)
	return nil
}

// Delete removes an apartment. It is idempotent and does not fail when the
// apartment does not exist (core deleteById behavior).
func (s *Service) Delete(ctx context.Context, id int64) error {
	repository, err := s.repositoryOrError()
	if err != nil {
		return err
	}
	if err := repository.Delete(ctx, id); err != nil {
		return err
	}
	if s.cache != nil {
		s.cache.Del(ctx,
			s.cacheKey(ctx, "apt:id:"+strconv.FormatInt(id, 10)),
			s.cacheKey(ctx, "apt:residents:"+strconv.FormatInt(id, 10)),
		)
	}
	s.bumpCache(ctx)
	return nil
}
