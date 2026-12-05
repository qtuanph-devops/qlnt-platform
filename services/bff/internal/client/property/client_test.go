package property

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/model"
)

func TestSyncResidentApartmentsSendsFullSet(t *testing.T) {
	var body struct {
		ApartmentNumbers []string `json:"apartmentNumbers"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Fatalf("method = %s", r.Method)
		}
		if r.URL.Path != "/internal/v1/residents/42/apartments" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"added":["A1"],"removed":[],"firstOccupancy":[{"apartmentNumber":"A1","occupancyId":77}],"firstOccupancyApartmentNumbers":["A1"]}`))
	}))
	defer server.Close()

	client := New(server.URL, "secret", time.Second)
	result, err := client.SyncResidentApartments(context.Background(), 42, []string{"A1"})
	if err != nil {
		t.Fatalf("sync: %v", err)
	}
	if len(body.ApartmentNumbers) != 1 || body.ApartmentNumbers[0] != "A1" {
		t.Fatalf("body = %+v", body)
	}
	if len(result.FirstOccupancy) != 1 || result.FirstOccupancy[0].ApartmentNumber != "A1" || result.FirstOccupancy[0].OccupancyID != 77 {
		t.Fatalf("firstOccupancy = %+v", result.FirstOccupancy)
	}
	if len(result.FirstOccupancyApartmentNumbers) != 1 || result.FirstOccupancyApartmentNumbers[0] != "A1" {
		t.Fatalf("result = %+v", result)
	}
	if result.Removed == nil {
		t.Fatal("removed must be non-nil")
	}
}

func TestMarkBillingCompleteSendsPost(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s", r.Method)
		}
		if r.URL.Path != "/internal/v1/residents/42/apartments/A01/billing-complete" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	client := New(server.URL, "secret", time.Second)
	if err := client.MarkBillingComplete(context.Background(), 42, "A01"); err != nil {
		t.Fatalf("mark billing complete: %v", err)
	}
}

func TestSyncResidentApartmentsSendsEmptyArray(t *testing.T) {
	var raw map[string]json.RawMessage
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
			t.Fatalf("decode: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"added":[],"removed":["A1"],"firstOccupancyApartmentNumbers":[]}`))
	}))
	defer server.Close()

	client := New(server.URL, "secret", time.Second)
	if _, err := client.SyncResidentApartments(context.Background(), 42, nil); err != nil {
		t.Fatalf("sync: %v", err)
	}
	if strings.TrimSpace(string(raw["apartmentNumbers"])) != "[]" {
		t.Fatalf("apartmentNumbers = %s", raw["apartmentNumbers"])
	}
}

func TestUpsertProjectionSendsResidentID(t *testing.T) {
	var projection model.Projection
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/v1/residents/42/projection" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&projection); err != nil {
			t.Fatalf("decode: %v", err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	client := New(server.URL, "secret", time.Second)
	role := "RESIDENT"
	if err := client.UpsertProjection(context.Background(), model.Projection{
		ResidentID: 42,
		FullName:   "Alice",
		Role:       &role,
	}); err != nil {
		t.Fatalf("upsert projection: %v", err)
	}
	if projection.ResidentID != 42 || projection.FullName != "Alice" || projection.Role == nil || *projection.Role != "RESIDENT" {
		t.Fatalf("projection = %+v", projection)
	}
}
