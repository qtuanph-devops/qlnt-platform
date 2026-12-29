package occupancy

import (
	"context"
	"errors"
	"testing"
)

// unusedRepository satisfies Repository through the embedded interface; the
// validation test never reaches a repository call.
type unusedRepository struct {
	Repository
}

func TestRemoveRejectsNonPositiveResidentID(t *testing.T) {
	service := NewService(unusedRepository{})

	for _, residentID := range []int64{0, -1} {
		_, err := service.Remove(context.Background(), 1, residentID)
		if !errors.Is(err, ErrInvalidResidentID) {
			t.Fatalf("residentID %d: err = %v, want ErrInvalidResidentID", residentID, err)
		}
	}
}

func TestMarkBillingCompleteRejectsInvalidInput(t *testing.T) {
	service := NewService(unusedRepository{})

	if err := service.MarkBillingComplete(context.Background(), 0, "A0001"); !errors.Is(err, ErrResidentNotFound) {
		t.Fatalf("residentID 0: err = %v, want ErrResidentNotFound", err)
	}
	if err := service.MarkBillingComplete(context.Background(), 1, "  "); !errors.Is(err, ErrApartmentNotFound) {
		t.Fatalf("blank apartment number: err = %v, want ErrApartmentNotFound", err)
	}
}
