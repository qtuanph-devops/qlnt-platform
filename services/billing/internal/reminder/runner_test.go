package reminder

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"
)

type fakeService struct {
	calls int
	errs  []error
}

func (f *fakeService) RemindDueSoonBills(context.Context) (int, error) {
	f.calls++
	if len(f.errs) > 0 {
		err := f.errs[0]
		f.errs = f.errs[1:]
		if err != nil {
			return 0, err
		}
	}
	return 3, nil
}

func testRunner(service ReminderService, now time.Time) *Runner {
	runner := New(service, 8, slog.New(slog.NewTextHandler(io.Discard, nil)))
	runner.now = func() time.Time { return now }
	return runner
}

func TestNextRun(t *testing.T) {
	cases := []struct {
		name string
		now  time.Time
		want time.Time
	}{
		{
			name: "before hour waits until today",
			now:  time.Date(2026, 12, 5, 7, 30, 0, 0, time.UTC),
			want: time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC),
		},
		{
			name: "exactly at hour schedules tomorrow",
			now:  time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC),
			want: time.Date(2026, 12, 6, 8, 0, 0, 0, time.UTC),
		},
		{
			name: "after hour schedules tomorrow",
			now:  time.Date(2026, 12, 5, 9, 15, 0, 0, time.UTC),
			want: time.Date(2026, 12, 6, 8, 0, 0, 0, time.UTC),
		},
		{
			name: "year rollover",
			now:  time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC),
			want: time.Date(2027, 1, 1, 8, 0, 0, 0, time.UTC),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := NextRun(tc.now, 8); !got.Equal(tc.want) {
				t.Fatalf("NextRun = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestRunIfDueIsGuardedPerDay(t *testing.T) {
	service := &fakeService{}
	now := time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC)
	runner := testRunner(service, now)
	ctx := context.Background()

	runner.runIfDue(ctx, now)
	runner.runIfDue(ctx, now)
	if service.calls != 1 {
		t.Fatalf("calls = %d, want 1 after duplicate same-day runs", service.calls)
	}
	if runner.lastRunDate != "2026-12-05" {
		t.Fatalf("lastRunDate = %q", runner.lastRunDate)
	}

	nextDay := now.AddDate(0, 0, 1)
	runner.runIfDue(ctx, nextDay)
	if service.calls != 2 {
		t.Fatalf("calls = %d, want 2 after next day", service.calls)
	}
}

func TestFailedRunRetriesSameDayThenSchedulesTomorrow(t *testing.T) {
	service := &fakeService{errs: []error{errors.New("database down"), nil}}
	now := time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC)
	runner := testRunner(service, now)
	ctx := context.Background()

	runner.runIfDue(ctx, now)
	if runner.lastRunDate != "" {
		t.Fatalf("failed run advanced lastRunDate = %q", runner.lastRunDate)
	}
	if wait := runner.waitDuration(now); wait != runner.retryWait {
		t.Fatalf("retry wait = %s, want %s", wait, runner.retryWait)
	}

	retryAt := now.Add(runner.retryWait)
	runner.runIfDue(ctx, retryAt)
	if service.calls != 2 || runner.lastRunDate != "2026-12-05" {
		t.Fatalf("calls=%d lastRunDate=%q", service.calls, runner.lastRunDate)
	}
	wantNext := NextRun(retryAt, runner.hour).Sub(retryAt)
	if wait := runner.waitDuration(retryAt); wait != wantNext {
		t.Fatalf("next wait = %s, want %s", wait, wantNext)
	}
}

func TestShouldRunAtStartup(t *testing.T) {
	service := &fakeService{}
	now := time.Date(2026, 12, 5, 7, 59, 0, 0, time.UTC)
	runner := testRunner(service, now)

	if runner.shouldRunAtStartup(now) {
		t.Fatal("must not run before the configured hour")
	}
	afterHour := time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC)
	if !runner.shouldRunAtStartup(afterHour) {
		t.Fatal("must run when the configured hour has passed")
	}

	runner.runIfDue(context.Background(), afterHour)
	if runner.shouldRunAtStartup(afterHour.Add(time.Hour)) {
		t.Fatal("must not run twice on the same day")
	}
	if !runner.shouldRunAtStartup(afterHour.AddDate(0, 0, 1)) {
		t.Fatal("must run again the next day")
	}
}

func TestRunIfDueSkipsCanceledContext(t *testing.T) {
	service := &fakeService{}
	now := time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC)
	runner := testRunner(service, now)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	runner.runIfDue(ctx, now)
	if service.calls != 0 {
		t.Fatalf("calls = %d, want 0", service.calls)
	}
}
