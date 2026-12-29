// Package reminder schedules the daily bill.due-soon outbox job.
package reminder

import (
	"context"
	"log/slog"
	"time"
)

const (
	dateLayout       = "2006-01-02"
	fallbackHour     = 8
	defaultRetryWait = 15 * time.Minute
)

// ReminderService is the billing operation run by the daily job.
type ReminderService interface {
	RemindDueSoonBills(ctx context.Context) (int, error)
}

// Locker guards the daily reminder job across multiple replicas.
type Locker interface {
	TryLock(ctx context.Context, key string, ttl time.Duration) bool
}

// Runner waits until the configured UTC hour each day and then asks Billing to
// emit due-soon reminders. A last-run date guard prevents duplicate runs in the
// same process day, while reminder_sent_on makes the database write idempotent.
type Runner struct {
	service     ReminderService
	locker      Locker
	hour        int
	retryWait   time.Duration
	logger      *slog.Logger
	now         func() time.Time
	lastRunDate string
}

// SetLocker configures an optional distributed lock for multi-replica runs.
func (r *Runner) SetLocker(locker Locker) {
	r.locker = locker
}

// New creates a reminder runner. hour is the UTC hour (0-23).
func New(service ReminderService, hour int, logger *slog.Logger) *Runner {
	if logger == nil {
		logger = slog.Default()
	}
	if hour < 0 || hour > 23 {
		hour = fallbackHour
	}
	return &Runner{
		service:   service,
		hour:      hour,
		retryWait: defaultRetryWait,
		logger:    logger,
		now:       func() time.Time { return time.Now().UTC() },
	}
}

// Start blocks until ctx is canceled. It catches up immediately at startup when
// today's configured hour has passed. A failed run is retried shortly instead
// of being deferred until tomorrow, so a transient database error cannot make
// the day's reminders disappear.
func (r *Runner) Start(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}
		now := r.now().UTC()
		if r.shouldRunAtStartup(now) {
			r.runIfDue(ctx, now)
		}

		wait := r.waitDuration(r.now().UTC())
		if wait < 0 {
			wait = 0
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			stopTimer(timer)
			return
		case <-timer.C:
		}
	}
}

func (r *Runner) waitDuration(now time.Time) time.Duration {
	if r.shouldRunAtStartup(now) {
		return r.retryWait
	}
	return NextRun(now, r.hour).Sub(now)
}

// NextRun returns the next UTC occurrence of hour after now.
func NextRun(now time.Time, hour int) time.Time {
	if hour < 0 || hour > 23 {
		hour = fallbackHour
	}
	now = now.UTC()
	next := time.Date(now.Year(), now.Month(), now.Day(), hour, 0, 0, 0, time.UTC)
	if !next.After(now) {
		next = next.AddDate(0, 0, 1)
	}
	return next
}

func (r *Runner) shouldRunAtStartup(now time.Time) bool {
	now = now.UTC()
	return now.Hour() >= r.hour && r.lastRunDate != now.Format(dateLayout)
}

func (r *Runner) runIfDue(ctx context.Context, now time.Time) {
	if ctx.Err() != nil {
		return
	}
	now = now.UTC()
	day := now.Format(dateLayout)
	if r.lastRunDate == day {
		return
	}
	if r.locker != nil && !r.locker.TryLock(ctx, "lock:due-soon-reminder:"+day, 12*time.Hour) {
		r.lastRunDate = day
		r.logger.Info("bill due-soon reminder skipped; lock held by another replica", "date", day)
		return
	}

	emitted, err := r.service.RemindDueSoonBills(ctx)
	if err != nil {
		r.logger.Error("bill due-soon reminder failed",
			"date", day,
			"error", err,
		)
		return
	}
	r.lastRunDate = day
	r.logger.Info("bill due-soon reminders emitted",
		"date", day,
		"bills", emitted,
	)
}

func stopTimer(timer *time.Timer) {
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}
}
