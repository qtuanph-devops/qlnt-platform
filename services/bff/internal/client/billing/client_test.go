package billing

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCreateFirstOccupancyBillsRequest(t *testing.T) {
	var body struct {
		ApartmentNumber string `json:"apartmentNumber"`
		RequestID       string `json:"requestId"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/internal/v1/bills/first-occupancy" {
			t.Fatalf("%s %s", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"requestId":"first-occupancy:A1:42","created":true,"bills":[]}`))
	}))
	defer server.Close()

	client := New(server.URL, "secret", time.Second)
	if err := client.CreateFirstOccupancyBills(context.Background(), "A1", "first-occupancy:A1:42"); err != nil {
		t.Fatalf("first occupancy: %v", err)
	}
	if body.ApartmentNumber != "A1" || body.RequestID != "first-occupancy:A1:42" {
		t.Fatalf("body = %+v", body)
	}
}

func TestListBillsByApartment(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("apartmentNumber") != "A1" {
			t.Fatalf("query = %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":1,"apartmentNumber":"A1","billType":"WATER","amount":125000.5,"status":"UNPAID","paid":false}]`))
	}))
	defer server.Close()

	client := New(server.URL, "secret", time.Second)
	bills, err := client.ListBillsByApartment(context.Background(), "A1")
	if err != nil {
		t.Fatalf("list bills: %v", err)
	}
	if len(bills) != 1 || bills[0].Amount.String() != "125000.5" || bills[0].BillType != "WATER" {
		t.Fatalf("bills = %+v", bills)
	}
}
