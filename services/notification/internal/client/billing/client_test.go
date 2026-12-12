package billing

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	domain "github.com/qtuanph-devops/qlnt-platform/services/notification/internal/domain"
)

func TestPendingEvents(t *testing.T) {
	var gotPath, gotLimit, gotToken string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotLimit = r.URL.Query().Get("limit")
		gotToken = r.Header.Get("X-Internal-Token")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"id":1,"aggregateType":"bill","aggregateId":5,"type":"bill.created","payload":{"billId":5},"createdAt":"2026-12-05T09:00:00"}
		]`))
	}))
	defer server.Close()

	client := New(server.URL, "secret")
	events, err := client.PendingEvents(context.Background(), 50)
	if err != nil {
		t.Fatalf("pending: %v", err)
	}
	if gotPath != "/internal/v1/outbox" || gotLimit != "50" {
		t.Fatalf("path = %q, limit = %q", gotPath, gotLimit)
	}
	if gotToken != "secret" {
		t.Fatalf("token = %q", gotToken)
	}
	if len(events) != 1 || events[0].ID != 1 || events[0].Type != "bill.created" {
		t.Fatalf("events = %+v", events)
	}
	if events[0].CreatedAt.IsZero() {
		t.Fatal("createdAt was not parsed from LocalDateTime shape")
	}
}

func TestPendingEventsEmptyArray(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	}))
	defer server.Close()

	client := New(server.URL, "secret")
	events, err := client.PendingEvents(context.Background(), 0)
	if err != nil {
		t.Fatalf("pending: %v", err)
	}
	if events == nil || len(events) != 0 {
		t.Fatalf("events = %#v", events)
	}
}

func TestAckEvent(t *testing.T) {
	var gotMethod, gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	client := New(server.URL, "secret")
	if err := client.AckEvent(context.Background(), 7); err != nil {
		t.Fatalf("ack: %v", err)
	}
	if gotMethod != http.MethodPost || gotPath != "/internal/v1/outbox/7/ack" {
		t.Fatalf("method = %q, path = %q", gotMethod, gotPath)
	}
}

func TestBillingErrorStatuses(t *testing.T) {
	tests := []struct {
		name   string
		status int
		want   error
	}{
		{name: "not found", status: http.StatusNotFound, want: domain.ErrOutboxEventNotFound},
		{name: "unauthorized", status: http.StatusUnauthorized, want: domain.ErrBillingUnauthorized},
		{name: "server error", status: http.StatusInternalServerError, want: domain.ErrBillingUnavailable},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(testCase.status)
			}))
			client := New(server.URL, "secret")
			err := client.AckEvent(context.Background(), 1)
			server.Close()
			if !errors.Is(err, testCase.want) {
				t.Fatalf("err = %v, want %v", err, testCase.want)
			}
		})
	}
}

func TestInvalidJsonIsUnavailable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{`))
	}))
	defer server.Close()

	client := New(server.URL, "secret")
	if _, err := client.PendingEvents(context.Background(), 10); !errors.Is(err, domain.ErrBillingUnavailable) {
		t.Fatalf("err = %v", err)
	}
}
