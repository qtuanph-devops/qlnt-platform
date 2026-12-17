package consumer

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	domain "github.com/qtuanph-devops/qlnt-platform/services/notification/internal/domain"
	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/events"
)

type fakeProperty struct {
	residents map[string][]int64
	err       error
}

func (f *fakeProperty) ResidentIDsForApartment(_ context.Context, apartmentNumber string) ([]int64, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.residents[apartmentNumber], nil
}

type fakeNotifier struct {
	seenSources map[string]bool
	inputs      []domain.CreateNotificationInput
	err         error
}

func (f *fakeNotifier) CreateInternal(
	_ context.Context,
	input domain.CreateNotificationInput,
) (domain.Notification, bool, error) {
	if f.err != nil {
		return domain.Notification{}, false, f.err
	}
	if f.seenSources == nil {
		f.seenSources = make(map[string]bool)
	}
	source := ""
	if input.SourceEventID != nil {
		source = *input.SourceEventID
	}
	if f.seenSources[source] {
		return domain.Notification{ID: int64(len(f.inputs))}, false, nil
	}
	f.seenSources[source] = true
	f.inputs = append(f.inputs, input)
	return domain.Notification{ID: int64(len(f.inputs))}, true, nil
}

func testProcessor(property domain.PropertyClient, notifier NotificationCreator) *Processor {
	return NewProcessor(property, notifier)
}

func TestProcessorCreatesOneNotificationPerResident(t *testing.T) {
	property := &fakeProperty{residents: map[string][]int64{"A0001": {1, 2}}}
	notifier := &fakeNotifier{}
	processor := testProcessor(property, notifier)

	event := events.Envelope{
		ID:   10,
		Type: events.BillCreated,
		Payload: []byte(`{
			"billId": 5,
			"apartmentNumber": "A0001",
			"billType": "WATER",
			"amount": 1500000.00,
			"dueDate": "2026-12-10",
			"description": "Tiền nước tháng 12"
		}`),
	}
	if err := processor.Process(context.Background(), event); err != nil {
		t.Fatalf("process: %v", err)
	}
	if len(notifier.inputs) != 2 {
		t.Fatalf("inputs = %d, want 2", len(notifier.inputs))
	}
	for index, residentID := range []int64{1, 2} {
		input := notifier.inputs[index]
		if input.ResidentID != residentID {
			t.Fatalf("input %d resident = %d", index, input.ResidentID)
		}
		if input.SourceEventID == nil || *input.SourceEventID != "10:"+strconv.FormatInt(residentID, 10) {
			t.Fatalf("source event = %v", input.SourceEventID)
		}
		if input.LinkHeader == nil || *input.LinkHeader != "Bill: Tiền nước tháng 12" {
			t.Fatalf("link header = %v", input.LinkHeader)
		}
		if input.LinkAPI == nil || *input.LinkAPI != "/bills/5/payment" {
			t.Fatalf("link api = %v", input.LinkAPI)
		}
		for _, fragment := range []string{"A0001", "1.500.000", "10/12/2026", "WATER"} {
			if !strings.Contains(input.Message, fragment) {
				t.Fatalf("message %q missing %q", input.Message, fragment)
			}
		}
	}

	if err := processor.Process(context.Background(), event); err != nil {
		t.Fatalf("replay: %v", err)
	}
	if len(notifier.inputs) != 2 {
		t.Fatalf("replay created duplicates: %d inputs", len(notifier.inputs))
	}
}

func TestProcessorPaidUsesApartmentDetailLink(t *testing.T) {
	property := &fakeProperty{residents: map[string][]int64{"A0002": {7}}}
	notifier := &fakeNotifier{}
	processor := testProcessor(property, notifier)

	event := events.Envelope{
		ID:   11,
		Type: events.BillPaid,
		Payload: []byte(`{
			"billId": 6,
			"apartmentNumber": "A0002",
			"billType": "ELECTRICITY",
			"amount": "250000",
			"description": "Tiền điện"
		}`),
	}
	if err := processor.Process(context.Background(), event); err != nil {
		t.Fatalf("process: %v", err)
	}
	input := notifier.inputs[0]
	if input.LinkAPI == nil || *input.LinkAPI != "/user/apartment-detail" {
		t.Fatalf("link api = %v", input.LinkAPI)
	}
	if !strings.Contains(input.Message, "Thanh toán thành công") {
		t.Fatalf("message = %q", input.Message)
	}
	if !strings.Contains(input.Message, "250.000") {
		t.Fatalf("message = %q", input.Message)
	}
}

func TestProcessorPermanentSkips(t *testing.T) {
	tests := []struct {
		name   string
		event  events.Envelope
		reason string
	}{
		{
			name:   "deleted bill",
			event:  events.Envelope{ID: 1, Type: events.BillDeleted, Payload: []byte(`{"billId":5}`)},
			reason: "deleted",
		},
		{
			name:   "unknown type",
			event:  events.Envelope{ID: 2, Type: "bill.archived", Payload: []byte(`{}`)},
			reason: "unknown",
		},
		{
			name:   "malformed payload",
			event:  events.Envelope{ID: 3, Type: events.BillCreated, Payload: []byte(`{`)},
			reason: "malformed",
		},
		{
			name:   "missing apartment",
			event:  events.Envelope{ID: 4, Type: events.BillCreated, Payload: []byte(`{"billId":5}`)},
			reason: "missing",
		},
		{
			name:   "missing bill id",
			event:  events.Envelope{ID: 5, Type: events.BillCreated, Payload: []byte(`{"apartmentNumber":"A0001"}`)},
			reason: "bill id",
		},
		{
			name:   "zero bill id",
			event:  events.Envelope{ID: 6, Type: events.BillUpdated, Payload: []byte(`{"billId":0,"apartmentNumber":"A0001"}`)},
			reason: "bill id",
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			notifier := &fakeNotifier{}
			processor := testProcessor(&fakeProperty{}, notifier)
			err := processor.Process(context.Background(), testCase.event)
			if testCase.event.Type == events.BillDeleted {
				if err != nil {
					t.Fatalf("deleted err = %v", err)
				}
			} else if !errors.Is(err, ErrPermanentSkip) {
				t.Fatalf("err = %v, want ErrPermanentSkip", err)
			}
			if len(notifier.inputs) != 0 {
				t.Fatalf("notifier called for %s", testCase.reason)
			}
		})
	}
}

func TestProcessorApartmentNotFoundIsPermanent(t *testing.T) {
	property := &fakeProperty{err: domain.ErrApartmentNotFound}
	processor := testProcessor(property, &fakeNotifier{})

	err := processor.Process(context.Background(), events.Envelope{
		ID:      5,
		Type:    events.BillCreated,
		Payload: []byte(`{"billId":5,"apartmentNumber":"Z999"}`),
	})
	if !errors.Is(err, ErrPermanentSkip) {
		t.Fatalf("err = %v, want ErrPermanentSkip", err)
	}
}

func TestProcessorTransientPropertyErrorIsRetried(t *testing.T) {
	property := &fakeProperty{err: domain.ErrPropertyUnavailable}
	processor := testProcessor(property, &fakeNotifier{})

	err := processor.Process(context.Background(), events.Envelope{
		ID:      5,
		Type:    events.BillUpdated,
		Payload: []byte(`{"billId":5,"apartmentNumber":"A0001"}`),
	})
	if err == nil || errors.Is(err, ErrPermanentSkip) {
		t.Fatalf("err = %v, want transient", err)
	}
	if !errors.Is(err, domain.ErrPropertyUnavailable) {
		t.Fatalf("err = %v, want ErrPropertyUnavailable", err)
	}
}

func TestProcessorNotificationErrorIsTransient(t *testing.T) {
	property := &fakeProperty{residents: map[string][]int64{"A0001": {1}}}
	notifier := &fakeNotifier{err: errors.New("store down")}
	processor := testProcessor(property, notifier)

	err := processor.Process(context.Background(), events.Envelope{
		ID:      6,
		Type:    events.BillDueSoon,
		Payload: []byte(`{"billId":5,"apartmentNumber":"A0001"}`),
	})
	if err == nil || errors.Is(err, ErrPermanentSkip) {
		t.Fatalf("err = %v, want transient", err)
	}
}

func TestProcessorTreatsNotificationValidationAsPermanent(t *testing.T) {
	property := &fakeProperty{residents: map[string][]int64{"A0001": {1}}}
	notifier := &fakeNotifier{err: domain.NewValidationError("message không được để trống")}
	processor := testProcessor(property, notifier)

	err := processor.Process(context.Background(), events.Envelope{
		ID:      7,
		Type:    events.BillCreated,
		Payload: []byte(`{"billId":5,"apartmentNumber":"A0001"}`),
	})
	if !errors.Is(err, ErrPermanentSkip) {
		t.Fatalf("err = %v, want ErrPermanentSkip", err)
	}
}

func TestProcessorEmptyApartmentAcks(t *testing.T) {
	property := &fakeProperty{residents: map[string][]int64{"A0001": {}}}
	notifier := &fakeNotifier{}
	processor := testProcessor(property, notifier)

	if err := processor.Process(context.Background(), events.Envelope{
		ID:      7,
		Type:    events.BillCreated,
		Payload: []byte(`{"billId":5,"apartmentNumber":"A0001"}`),
	}); err != nil {
		t.Fatalf("process: %v", err)
	}
	if len(notifier.inputs) != 0 {
		t.Fatal("notifier should not be called")
	}
}
