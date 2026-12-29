package reminder

import (
	"context"
	"testing"
	"time"
)

type fakeReminderSvc struct{ calls int }

func (f *fakeReminderSvc) RemindDueSoonBills(context.Context) (int, error) {
	f.calls++
	return 1, nil
}

type fakeLocker struct {
	allow bool
	key   string
}

func (f *fakeLocker) TryLock(_ context.Context, key string, _ time.Duration) bool {
	f.key = key
	return f.allow
}

func TestRunnerRespectsDistributedLock(t *testing.T) {
	now := time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)

	svc := &fakeReminderSvc{}
	runner := New(svc, 8, nil)
	locker := &fakeLocker{allow: false}
	runner.SetLocker(locker)
	runner.runIfDue(context.Background(), now)

	if svc.calls != 0 {
		t.Fatalf("expected reminder skipped when lock not acquired, got %d calls", svc.calls)
	}
	if locker.key != "lock:due-soon-reminder:2026-12-29" {
		t.Fatalf("unexpected lock key %q", locker.key)
	}
	if runner.lastRunDate != "2026-12-29" {
		t.Fatalf("expected lastRunDate set to avoid retry storm, got %q", runner.lastRunDate)
	}

	svc2 := &fakeReminderSvc{}
	runner2 := New(svc2, 8, nil)
	runner2.SetLocker(&fakeLocker{allow: true})
	runner2.runIfDue(context.Background(), now)
	if svc2.calls != 1 {
		t.Fatalf("expected reminder executed when lock acquired, got %d calls", svc2.calls)
	}
}
