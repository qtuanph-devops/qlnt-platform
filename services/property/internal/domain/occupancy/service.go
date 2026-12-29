package occupancy

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

const defaultCacheTTL = 90 * time.Second

// Cache provides optional fail-open epoch-versioned caching.
type Cache interface {
	Epoch(ctx context.Context) string
	BumpEpoch(ctx context.Context)
	Get(ctx context.Context, key string, dst any) bool
	Set(ctx context.Context, key string, val any, ttl time.Duration)
}

// Service applies occupancy business rules on top of a Repository.
type Service struct {
	repository Repository
	cache      Cache
}

// NewService creates an occupancy service.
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

// GetApartment returns one apartment snapshot.
func (s *Service) GetApartment(ctx context.Context, id int64) (*Apartment, error) {
	repository, err := s.repositoryOrError()
	if err != nil {
		return nil, err
	}
	if id <= 0 {
		return nil, ErrApartmentNotFound
	}
	if s.cache != nil {
		key := s.cacheKey(ctx, "occ:apt:id:"+strconv.FormatInt(id, 10))
		var cached Apartment
		if s.cache.Get(ctx, key, &cached) {
			return &cached, nil
		}
		item, err := repository.GetApartment(ctx, id)
		if err != nil {
			return nil, err
		}
		s.cache.Set(ctx, key, item, defaultCacheTTL)
		return item, nil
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
	if s.cache != nil {
		key := s.cacheKey(ctx, "occ:apt:num:"+number)
		var cached Apartment
		if s.cache.Get(ctx, key, &cached) {
			return &cached, nil
		}
		item, err := repository.GetApartmentByNumber(ctx, number)
		if err != nil {
			return nil, err
		}
		s.cache.Set(ctx, key, item, defaultCacheTTL)
		return item, nil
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
	if s.cache != nil {
		key := s.cacheKey(ctx, "occ:apt:all")
		var cached []Apartment
		if s.cache.Get(ctx, key, &cached) {
			return cached, nil
		}
		items, err := repository.ListApartments(ctx)
		if err != nil {
			return nil, err
		}
		s.cache.Set(ctx, key, items, defaultCacheTTL)
		return items, nil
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
	if s.cache != nil {
		sorted := make([]int, len(floors))
		for i, f := range floors {
			sorted[i] = int(f)
		}
		sort.Ints(sorted)
		parts := make([]string, len(sorted))
		for i, f := range sorted {
			parts[i] = strconv.Itoa(f)
		}
		key := s.cacheKey(ctx, "occ:apt:floors:"+strings.Join(parts, ","))
		var cached []Apartment
		if s.cache.Get(ctx, key, &cached) {
			return cached, nil
		}
		items, err := repository.ListApartmentsByFloors(ctx, floors)
		if err != nil {
			return nil, err
		}
		s.cache.Set(ctx, key, items, defaultCacheTTL)
		return items, nil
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
	if s.cache != nil {
		key := s.cacheKey(ctx, "occ:list:"+strconv.FormatInt(apartmentID, 10))
		var cached []Occupant
		if s.cache.Get(ctx, key, &cached) {
			return cached, nil
		}
		items, err := repository.ListOccupants(ctx, apartmentID)
		if err != nil {
			return nil, err
		}
		s.cache.Set(ctx, key, items, defaultCacheTTL)
		return items, nil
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
	res, err := repository.Assign(ctx, apartmentID, residentID, requestID)
	if err != nil {
		return AssignResult{}, err
	}
	s.bumpCache(ctx)
	return res, nil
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
	res, err := repository.Remove(ctx, apartmentID, residentID)
	if err != nil {
		return RemoveResult{}, err
	}
	s.bumpCache(ctx)
	return res, nil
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
	if s.cache != nil {
		key := s.cacheKey(ctx, "occ:res:"+strconv.FormatInt(residentID, 10))
		var cached []ResidentApartment
		if s.cache.Get(ctx, key, &cached) {
			return cached, nil
		}
		items, err := repository.ListResidentApartments(ctx, residentID)
		if err != nil {
			return nil, err
		}
		s.cache.Set(ctx, key, items, defaultCacheTTL)
		return items, nil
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
	res, err := repository.SyncResidentApartments(ctx, residentID, apartmentNumbers)
	if err != nil {
		return SyncResult{}, err
	}
	s.bumpCache(ctx)
	return res, nil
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
	if err := repository.MarkBillingComplete(ctx, residentID, apartmentNumber); err != nil {
		return err
	}
	s.bumpCache(ctx)
	return nil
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
	if err := repository.UpsertProjection(ctx, projection); err != nil {
		return err
	}
	s.bumpCache(ctx)
	return nil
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
	if err := repository.DeleteProjection(ctx, residentID); err != nil {
		return err
	}
	s.bumpCache(ctx)
	return nil
}
