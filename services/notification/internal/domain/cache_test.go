package notification

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

type fakeNotifCache struct {
	entries map[string][]byte
	epochs  map[string]string
	hits    int
	sets    int
	dels    []string
}

func newFakeNotifCache() *fakeNotifCache {
	return &fakeNotifCache{
		entries: make(map[string][]byte),
		epochs:  map[string]string{"identity:ver": "1"},
	}
}

func (c *fakeNotifCache) Get(_ context.Context, key string, dst any) bool {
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

func (c *fakeNotifCache) Set(_ context.Context, key string, val any, _ time.Duration) {
	raw, err := json.Marshal(val)
	if err != nil {
		return
	}
	c.entries[key] = raw
	c.sets++
}

func (c *fakeNotifCache) Del(_ context.Context, keys ...string) {
	for _, k := range keys {
		delete(c.entries, k)
		c.dels = append(c.dels, k)
	}
}

func (c *fakeNotifCache) GetEpoch(_ context.Context, fullKey string) string {
	if v, ok := c.epochs[fullKey]; ok {
		return v
	}
	return "0"
}

func TestCheckInboxCacheAndInvalidateOnMarkReadAndDelete(t *testing.T) {
	ctx := context.Background()
	resID := int64(42)
	store := &fakeStore{
		notifications: []Notification{
			{ID: 1, ResidentID: resID, Message: "hello", IsRead: false},
		},
	}
	idClient := &fakeIdentity{
		byUsername: map[string]*User{
			"an.nguyen": {ID: 1, Name: "an.nguyen", ResidentID: &resID},
		},
	}
	cache := newFakeNotifCache()

	svc := NewService(store, idClient)
	svc.SetCache(cache)

	res1, err := svc.Check(ctx, "an.nguyen")
	if err != nil || res1.Count != 1 {
		t.Fatalf("first Check: count=%d err=%v", res1.Count, err)
	}
	res2, err := svc.Check(ctx, "an.nguyen")
	if err != nil || res2.Count != 1 {
		t.Fatalf("second Check: count=%d err=%v", res2.Count, err)
	}
	if cache.hits < 2 {
		t.Fatalf("expected user-res and inbox cache hits, got hits=%d", cache.hits)
	}

	if err := svc.MarkRead(ctx, "an.nguyen", 1); err != nil {
		t.Fatalf("MarkRead: %v", err)
	}
	if _, ok := cache.entries["inbox:42"]; ok {
		t.Fatalf("expected inbox:42 invalidated after MarkRead")
	}

	// Re-populate inbox cache then verify Delete also invalidates it.
	if _, err := svc.Check(ctx, "an.nguyen"); err != nil {
		t.Fatalf("Check before Delete: %v", err)
	}
	if err := svc.Delete(ctx, "an.nguyen", 1); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, ok := cache.entries["inbox:42"]; ok {
		t.Fatalf("expected inbox:42 invalidated after Delete")
	}
}
