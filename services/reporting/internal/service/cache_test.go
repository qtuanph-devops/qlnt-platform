package service

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeEpochCache struct {
	mu      sync.Mutex
	epochs  map[string]int
	entries map[string][]byte
	hits    int
	sets    int
}

func newFakeEpochCache() *fakeEpochCache {
	return &fakeEpochCache{
		epochs:  make(map[string]int),
		entries: make(map[string][]byte),
	}
}

func (c *fakeEpochCache) Epochs(_ context.Context, keys ...string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = strconv.Itoa(c.epochs[k])
	}
	return strings.Join(parts, "-")
}

func (c *fakeEpochCache) BumpEpoch(_ context.Context, fullKey string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.epochs[fullKey]++
}

func (c *fakeEpochCache) Get(_ context.Context, key string, dst any) bool {
	c.mu.Lock()
	raw, ok := c.entries[key]
	c.mu.Unlock()
	if !ok {
		return false
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return false
	}
	c.mu.Lock()
	c.hits++
	c.mu.Unlock()
	return true
}

func (c *fakeEpochCache) Set(_ context.Context, key string, val any, _ time.Duration) {
	raw, err := json.Marshal(val)
	if err != nil {
		return
	}
	c.mu.Lock()
	c.entries[key] = raw
	c.sets++
	c.mu.Unlock()
}

func TestReportingCacheHitAndEpochInvalidation(t *testing.T) {
	ctx := context.Background()
	idAPI := &fakeIdentity{users: []UserRecord{{ID: 1, Name: "u1", Activation: true}}}
	propAPI := &fakeProperty{apartments: []ApartmentRecord{{ID: 1, ApartmentNumber: "A0001"}}}
	billAPI := &fakeBilling{bills: []BillRecord{{ID: 1, Status: "PAID"}}}
	cache := newFakeEpochCache()

	svc := New(idAPI, propAPI, billAPI)
	svc.SetCache(cache)

	if _, err := svc.OverviewReport(ctx); err != nil {
		t.Fatalf("first OverviewReport: %v", err)
	}
	if _, err := svc.OverviewReport(ctx); err != nil {
		t.Fatalf("second OverviewReport: %v", err)
	}
	if cache.hits != 1 {
		t.Fatalf("expected 1 overview cache hit, got %d", cache.hits)
	}

	// Bumping billing epoch invalidates overview + revenue while apartment report stays valid.
	cache.BumpEpoch(ctx, epochKeyBilling)
	if _, err := svc.OverviewReport(ctx); err != nil {
		t.Fatalf("OverviewReport after billing bump: %v", err)
	}
	if cache.hits != 2 {
		t.Fatalf("expected cached apartment sub-report hit (hits=2), got %d", cache.hits)
	}
}
