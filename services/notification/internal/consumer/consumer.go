// Package consumer polls the Billing outbox and turns bill events into
// notifications.
package consumer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	domain "github.com/qtuanph-devops/qlnt-platform/services/notification/internal/domain"
	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/events"
)

const (
	defaultPollInterval = 2 * time.Second
	defaultBaseBackoff  = time.Second
	defaultMaxBackoff   = 30 * time.Second
	defaultLimit        = 50
	defaultMaxAttempts  = 5
)

// EventProcessor handles one outbox event.
type EventProcessor interface {
	Process(ctx context.Context, event events.Envelope) error
}

// DeadLetterStore persists events that exhausted their retry budget.
type DeadLetterStore interface {
	RecordDeadLetter(ctx context.Context, deadLetter domain.DeadLetter) error
}

// Locker prevents multiple replicas from polling the outbox simultaneously.
type Locker interface {
	TryLock(ctx context.Context, key string, ttl time.Duration) bool
}

// Options configures the outbox worker.
type Options struct {
	PollInterval time.Duration
	BaseBackoff  time.Duration
	MaxBackoff   time.Duration
	Limit        int
	MaxAttempts  int
	DeadLetters  DeadLetterStore
	Locker       Locker
	Logger       *slog.Logger
}

// Worker polls Billing, processes events in order and acknowledges each one
// only after success or a permanent skip. Transient failures are retried up to
// MaxAttempts, then persisted as a dead letter and acknowledged.
type Worker struct {
	outbox       domain.BillingOutboxClient
	processor    EventProcessor
	deadLetters  DeadLetterStore
	locker       Locker
	pollInterval time.Duration
	limit        int
	maxAttempts  int
	attempts     map[int64]int
	logger       *slog.Logger
	backoff      backoff
}

// New creates an outbox worker.
func New(outbox domain.BillingOutboxClient, processor EventProcessor, options Options) *Worker {
	if options.PollInterval <= 0 {
		options.PollInterval = defaultPollInterval
	}
	if options.BaseBackoff <= 0 {
		options.BaseBackoff = defaultBaseBackoff
	}
	if options.MaxBackoff <= 0 {
		options.MaxBackoff = defaultMaxBackoff
	}
	if options.MaxBackoff < options.BaseBackoff {
		options.MaxBackoff = options.BaseBackoff
	}
	if options.Limit <= 0 {
		options.Limit = defaultLimit
	}
	if options.MaxAttempts <= 0 {
		options.MaxAttempts = defaultMaxAttempts
	}
	if options.Logger == nil {
		options.Logger = slog.Default()
	}
	return &Worker{
		outbox:       outbox,
		processor:    processor,
		deadLetters:  options.DeadLetters,
		locker:       options.Locker,
		pollInterval: options.PollInterval,
		limit:        options.Limit,
		maxAttempts:  options.MaxAttempts,
		attempts:     make(map[int64]int),
		logger:       options.Logger,
		backoff: backoff{
			base: options.BaseBackoff,
			max:  options.MaxBackoff,
		},
	}
}

// Run polls until the context is canceled. Transient failures use exponential
// backoff; a successful poll resets it to the configured poll interval.
func (w *Worker) Run(ctx context.Context) {
	var delay time.Duration
	for {
		if ctx.Err() != nil {
			return
		}

		err := w.poll(ctx)
		switch {
		case err == nil:
			w.backoff.reset()
			delay = w.pollInterval
		case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
			return
		default:
			delay = w.backoff.next()
			w.logger.Warn("outbox poll failed; retrying",
				"error", err,
				"delay", delay.String(),
			)
		}

		if !wait(ctx, delay) {
			return
		}
	}
}

func (w *Worker) poll(ctx context.Context) error {
	if w.locker != nil {
		ttl := w.pollInterval * 3 / 4
		if ttl < 500*time.Millisecond {
			ttl = 500 * time.Millisecond
		}
		if !w.locker.TryLock(ctx, "lock:outbox-poll", ttl) {
			return nil
		}
	}
	envelopes, err := w.outbox.PendingEvents(ctx, w.limit)
	if err != nil {
		return fmt.Errorf("fetch billing outbox: %w", err)
	}
	for _, event := range envelopes {
		if err := w.processEvent(ctx, event); err != nil {
			return err
		}
	}
	return nil
}

func (w *Worker) processEvent(ctx context.Context, event events.Envelope) error {
	if event.ID <= 0 {
		w.logger.Warn("skipping outbox event without an id", "type", event.Type)
		return nil
	}

	err := w.processor.Process(ctx, event)
	if err != nil && !errors.Is(err, ErrPermanentSkip) {
		return w.retryEvent(ctx, event, err)
	}
	if err != nil {
		w.logger.Info("skipping outbox event permanently",
			"event_id", event.ID,
			"type", event.Type,
			"reason", err,
		)
	}
	delete(w.attempts, event.ID)

	if ackErr := w.ackEvent(ctx, event.ID); ackErr != nil {
		return ackErr
	}
	return nil
}

// retryEvent increments the per-event attempt count and dead-letters the event
// once the budget is exhausted. Dead-letter persistence and Billing ack both
// happen before the poll continues to later events.
func (w *Worker) retryEvent(ctx context.Context, event events.Envelope, processErr error) error {
	w.attempts[event.ID]++
	attempts := w.attempts[event.ID]
	if attempts > w.maxAttempts {
		attempts = w.maxAttempts
		w.attempts[event.ID] = attempts
	}
	if attempts < w.maxAttempts {
		return fmt.Errorf("process outbox event %d (%s), attempt %d/%d: %w",
			event.ID, event.Type, attempts, w.maxAttempts, processErr)
	}
	if w.deadLetters == nil {
		return fmt.Errorf("process outbox event %d (%s), attempt %d/%d: dead-letter store is not configured: %w",
			event.ID, event.Type, attempts, w.maxAttempts, processErr)
	}
	if err := w.deadLetters.RecordDeadLetter(ctx, domain.DeadLetter{
		EventID:   event.ID,
		Payload:   event.Payload,
		LastError: processErr.Error(),
		Attempts:  attempts,
	}); err != nil {
		return fmt.Errorf("dead-letter outbox event %d after %d attempts: %w", event.ID, attempts, err)
	}

	w.logger.Error("outbox event moved to dead letters",
		"event_id", event.ID,
		"type", event.Type,
		"attempts", attempts,
		"error", processErr,
	)
	if ackErr := w.ackEvent(ctx, event.ID); ackErr != nil {
		return ackErr
	}
	delete(w.attempts, event.ID)
	return nil
}

func (w *Worker) ackEvent(ctx context.Context, eventID int64) error {
	if err := w.outbox.AckEvent(ctx, eventID); err != nil {
		if errors.Is(err, domain.ErrOutboxEventNotFound) {
			w.logger.Warn("outbox event disappeared before ack", "event_id", eventID)
			return nil
		}
		return fmt.Errorf("ack outbox event %d: %w", eventID, err)
	}
	return nil
}

func wait(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

type backoff struct {
	base    time.Duration
	max     time.Duration
	current time.Duration
}

func (b *backoff) next() time.Duration {
	if b.current <= 0 {
		b.current = b.base
	}
	delay := b.current
	b.current *= 2
	if b.current > b.max {
		b.current = b.max
	}
	return delay
}

func (b *backoff) reset() {
	b.current = 0
}
