package consumer

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"testing"
	"time"

	domain "github.com/qtuanph-devops/qlnt-platform/services/notification/internal/domain"
	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/events"
)

type fakeOutbox struct {
	pending     [][]events.Envelope
	fetchErr    error
	ackFailures int
	acks        []int64
}

func (f *fakeOutbox) PendingEvents(context.Context, int) ([]events.Envelope, error) {
	if f.fetchErr != nil {
		return nil, f.fetchErr
	}
	if len(f.pending) == 0 {
		return []events.Envelope{}, nil
	}
	batch := f.pending[0]
	f.pending = f.pending[1:]
	return batch, nil
}

func (f *fakeOutbox) AckEvent(_ context.Context, eventID int64) error {
	if f.ackFailures > 0 {
		f.ackFailures--
		return errors.New("ack unavailable")
	}
	f.acks = append(f.acks, eventID)
	return nil
}

type fakeProcessor struct {
	err   error
	count int
}

func (f *fakeProcessor) Process(context.Context, events.Envelope) error {
	f.count++
	return f.err
}

type fakeDeadLetters struct {
	items []domain.DeadLetter
	err   error
}

func (f *fakeDeadLetters) RecordDeadLetter(_ context.Context, deadLetter domain.DeadLetter) error {
	if f.err != nil {
		return f.err
	}
	f.items = append(f.items, deadLetter)
	return nil
}

type poisonOutbox struct {
	events []events.Envelope
	acks   []int64
}

func (f *poisonOutbox) PendingEvents(context.Context, int) ([]events.Envelope, error) {
	acked := make(map[int64]struct{}, len(f.acks))
	for _, eventID := range f.acks {
		acked[eventID] = struct{}{}
	}
	pending := make([]events.Envelope, 0, len(f.events))
	for _, event := range f.events {
		if _, ok := acked[event.ID]; !ok {
			pending = append(pending, event)
		}
	}
	return pending, nil
}

func (f *poisonOutbox) AckEvent(_ context.Context, eventID int64) error {
	f.acks = append(f.acks, eventID)
	return nil
}

type selectiveProcessor struct {
	failEventID int64
	err         error
	count       int
	processed   []int64
}

func (f *selectiveProcessor) Process(_ context.Context, event events.Envelope) error {
	f.count++
	if event.ID == f.failEventID {
		return f.err
	}
	f.processed = append(f.processed, event.ID)
	return nil
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestPollAcksSuccessfulEvent(t *testing.T) {
	outbox := &fakeOutbox{pending: [][]events.Envelope{{
		{ID: 1, Type: events.BillCreated},
		{ID: 2, Type: events.BillPaid},
	}}}
	processor := &fakeProcessor{}
	worker := New(outbox, processor, Options{Logger: discardLogger()})

	if err := worker.poll(context.Background()); err != nil {
		t.Fatalf("poll: %v", err)
	}
	if processor.count != 2 {
		t.Fatalf("processed = %d", processor.count)
	}
	if len(outbox.acks) != 2 || outbox.acks[0] != 1 || outbox.acks[1] != 2 {
		t.Fatalf("acks = %v", outbox.acks)
	}
}

func TestPollDoesNotAckTransientFailure(t *testing.T) {
	outbox := &fakeOutbox{pending: [][]events.Envelope{{
		{ID: 1, Type: events.BillCreated},
		{ID: 2, Type: events.BillPaid},
	}}}
	processor := &fakeProcessor{err: domain.ErrPropertyUnavailable}
	worker := New(outbox, processor, Options{Logger: discardLogger()})

	err := worker.poll(context.Background())
	if err == nil || errors.Is(err, ErrPermanentSkip) {
		t.Fatalf("err = %v, want transient", err)
	}
	if len(outbox.acks) != 0 {
		t.Fatalf("acks = %v, want none", outbox.acks)
	}
}

func TestPollAcksPermanentSkip(t *testing.T) {
	outbox := &fakeOutbox{pending: [][]events.Envelope{{
		{ID: 3, Type: events.BillDeleted},
	}}}
	processor := &fakeProcessor{err: ErrPermanentSkip}
	worker := New(outbox, processor, Options{Logger: discardLogger()})

	if err := worker.poll(context.Background()); err != nil {
		t.Fatalf("poll: %v", err)
	}
	if len(outbox.acks) != 1 || outbox.acks[0] != 3 {
		t.Fatalf("acks = %v", outbox.acks)
	}
}

func TestReplayAfterAckFailureDoesNotDuplicateNotifications(t *testing.T) {
	event := events.Envelope{
		ID:      10,
		Type:    events.BillCreated,
		Payload: []byte(`{"billId":5,"apartmentNumber":"A0001","billType":"WATER","amount":1000}`),
	}
	outbox := &fakeOutbox{
		pending:     [][]events.Envelope{{event}, {event}},
		ackFailures: 1,
	}
	notifier := &fakeNotifier{}
	processor := NewProcessor(&fakeProperty{residents: map[string][]int64{"A0001": {1, 2}}}, notifier)
	worker := New(outbox, processor, Options{Logger: discardLogger()})

	if err := worker.poll(context.Background()); err == nil {
		t.Fatal("first poll should fail on ack")
	}
	if len(notifier.inputs) != 2 {
		t.Fatalf("notifications after first poll = %d", len(notifier.inputs))
	}

	if err := worker.poll(context.Background()); err != nil {
		t.Fatalf("second poll: %v", err)
	}
	if len(notifier.inputs) != 2 {
		t.Fatalf("replay duplicated notifications: %d", len(notifier.inputs))
	}
	if len(outbox.acks) != 1 || outbox.acks[0] != 10 {
		t.Fatalf("acks = %v", outbox.acks)
	}
}

func TestPollTreatsMissingEventOnAckAsSuccess(t *testing.T) {
	worker := New(&missingAckOutbox{}, &fakeProcessor{}, Options{Logger: discardLogger()})
	if err := worker.poll(context.Background()); err != nil {
		t.Fatalf("missing event ack should be treated as success: %v", err)
	}
}

type missingAckOutbox struct{}

func (f *missingAckOutbox) PendingEvents(context.Context, int) ([]events.Envelope, error) {
	return []events.Envelope{{ID: 5, Type: events.BillDeleted}}, nil
}

func (f *missingAckOutbox) AckEvent(context.Context, int64) error {
	return domain.ErrOutboxEventNotFound
}

func TestPoisonEventDeadLetterUnblocksLaterEvents(t *testing.T) {
	deadLetters := &fakeDeadLetters{}
	outbox := &poisonOutbox{events: []events.Envelope{
		{ID: 1, Type: events.BillCreated, Payload: []byte(`{"billId":1}`)},
		{ID: 2, Type: events.BillPaid, Payload: []byte(`{"billId":2}`)},
	}}
	processor := &selectiveProcessor{failEventID: 1, err: errors.New("poison event")}
	worker := New(outbox, processor, Options{
		MaxAttempts: 5,
		DeadLetters: deadLetters,
		Logger:      discardLogger(),
	})

	for attempt := 1; attempt < 5; attempt++ {
		if err := worker.poll(context.Background()); err == nil {
			t.Fatalf("attempt %d should fail before dead-lettering", attempt)
		}
	}
	if err := worker.poll(context.Background()); err != nil {
		t.Fatalf("fifth poll should dead-letter and continue: %v", err)
	}

	if len(deadLetters.items) != 1 {
		t.Fatalf("dead letters = %+v", deadLetters.items)
	}
	deadLetter := deadLetters.items[0]
	if deadLetter.EventID != 1 || deadLetter.Attempts != 5 || deadLetter.LastError != "poison event" {
		t.Fatalf("dead letter = %+v", deadLetter)
	}
	if !reflect.DeepEqual(outbox.acks, []int64{1, 2}) {
		t.Fatalf("acks = %v, want [1 2]", outbox.acks)
	}
	if !reflect.DeepEqual(processor.processed, []int64{2}) {
		t.Fatalf("processed = %v, want [2]", processor.processed)
	}
	if len(worker.attempts) != 0 {
		t.Fatalf("attempt state leaked: %v", worker.attempts)
	}
}

func TestRunStopsWhenContextIsCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	worker := New(&fakeOutbox{}, &fakeProcessor{}, Options{
		PollInterval: time.Millisecond,
		Logger:       discardLogger(),
	})
	done := make(chan struct{})
	go func() {
		defer close(done)
		worker.Run(ctx)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run did not stop after context cancellation")
	}
}

func TestBackoffGrowsAndCaps(t *testing.T) {
	value := backoff{base: time.Second, max: 5 * time.Second}
	want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 5 * time.Second, 5 * time.Second}
	for index, expected := range want {
		if got := value.next(); got != expected {
			t.Fatalf("next %d = %s, want %s", index, got, expected)
		}
	}
	value.reset()
	if got := value.next(); got != time.Second {
		t.Fatalf("after reset = %s", got)
	}
}
