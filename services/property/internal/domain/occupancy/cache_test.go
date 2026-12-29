package occupancy

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"
	"time"
)

type stubOccupancyRepo struct {
	Repository
	apartments map[int64]*Apartment
}

func (r *stubOccupancyRepo) GetApartment(_ context.Context, id int64) (*Apartment, error) {
	apt, ok := r.apartments[id]
	if !ok {
		return nil, ErrApartmentNotFound
	}
	return apt, nil
}

func (r *stubOccupancyRepo) Assign(_ context.Context, _, _ int64, _ string) (AssignResult, error) {
	return AssignResult{}, nil
}

type fakeOccupancyCache struct {
	epoch   int
	entries map[string][]byte
	hits    int
	sets    int
	bumps   int
}

func newFakeOccupancyCache() *fakeOccupancyCache {
	return &fakeOccupancyCache{entries: make(map[string][]byte)}
}

func (c *fakeOccupancyCache) Epoch(context.Context) string { return strconv.Itoa(c.epoch) }
func (c *fakeOccupancyCache) BumpEpoch(context.Context)    { c.epoch++; c.bumps++ }
func (c *fakeOccupancyCache) Get(_ context.Context, key string, dst any) bool {
	raw, ok := c.entries[key]
	if !ok {
		return false
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return false
	}
	c.hits++
	return true
}
func (c *fakeOccupancyCache) Set(_ context.Context, key string, val any, _ time.Duration) {
	raw, err := json.Marshal(val)
	if err != nil {
		return
	}
	c.entries[key] = raw
	c.sets++
}

func TestOccupancyCacheHitAndEpochBump(t *testing.T) {
	ctx := context.Background()
	repo := &stubOccupancyRepo{
		apartments: map[int64]*Apartment{
			1: {ID: 1, ApartmentNumber: "A0001"},
		},
	}
	cache := newFakeOccupancyCache()

	svc := NewService(repo)
	svc.SetCache(cache)

	if _, err := svc.GetApartment(ctx, 1); err != nil {
		t.Fatalf("first GetApartment: %v", err)
	}
	if _, err := svc.GetApartment(ctx, 1); err != nil {
		t.Fatalf("second GetApartment: %v", err)
	}
	if cache.sets != 1 || cache.hits != 1 {
		t.Fatalf("expected 1 set / 1 hit, got sets=%d hits=%d", cache.sets, cache.hits)
	}

	if _, err := svc.Assign(ctx, 1, 101, "req-1"); err != nil {
		t.Fatalf("Assign: %v", err)
	}
	if cache.bumps != 1 {
		t.Fatalf("expected 1 epoch bump, got %d", cache.bumps)
	}
	if _, err := svc.GetApartment(ctx, 1); err != nil {
		t.Fatalf("GetApartment after bump: %v", err)
	}
	if cache.sets != 2 {
		t.Fatalf("expected reload after bump (sets=2), got %d", cache.sets)
	}
}
