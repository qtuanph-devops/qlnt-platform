package client_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/client"
)

func TestClientsPropagateHeadersAndDecodeLists(t *testing.T) {
	var gotToken, gotReqID, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotToken = r.Header.Get("X-Internal-Token")
		gotReqID = r.Header.Get("X-Request-ID")
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/internal/v1/users":
			_, _ = w.Write([]byte(`[{"id":1,"name":"alice","role":"USER","activation":true}]`))
		case "/internal/v1/residents":
			_, _ = w.Write([]byte(`[{"id":2,"fullName":"Alice","email":"alice@example.com","role":"RESIDENT"}]`))
		case "/internal/v1/apartments":
			_, _ = w.Write([]byte(`[{"id":3,"apartmentNumber":"A0001","roomNumber":"101"}]`))
		case "/internal/v1/bills/all":
			_, _ = w.Write([]byte(`[{"id":4,"apartmentNumber":"A0001","billType":"WATER","amount":125000,"status":"UNPAID"}]`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	ctx := client.WithRequestID(context.Background(), "req-abc")

	idClient := client.NewIdentityClient(srv.URL, "id-secret", 2*time.Second)
	users, err := idClient.ListUsers(ctx)
	if err != nil || len(users) != 1 || users[0].Name != "alice" {
		t.Fatalf("ListUsers() = %+v, err = %v", users, err)
	}
	if gotToken != "id-secret" || gotReqID != "req-abc" || gotPath != "/internal/v1/users" {
		t.Fatalf("headers/path = %q %q %q", gotToken, gotReqID, gotPath)
	}

	residents, err := idClient.ListResidents(ctx)
	if err != nil || len(residents) != 1 || residents[0].FullName != "Alice" {
		t.Fatalf("ListResidents() = %+v, err = %v", residents, err)
	}

	propClient := client.NewPropertyClient(srv.URL, "prop-secret", 2*time.Second)
	apartments, err := propClient.ListApartments(ctx)
	if err != nil || len(apartments) != 1 || apartments[0].ApartmentNumber != "A0001" {
		t.Fatalf("ListApartments() = %+v, err = %v", apartments, err)
	}

	billClient := client.NewBillingClient(srv.URL, "bill-secret", 2*time.Second)
	bills, err := billClient.ListBills(ctx)
	if err != nil || len(bills) != 1 || bills[0].Amount.String() != "125000" {
		t.Fatalf("ListBills() = %+v, err = %v", bills, err)
	}
}

func TestClientMapsUpstreamFailures(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "downstream boom", http.StatusInternalServerError)
	}))
	defer srv.Close()

	billClient := client.NewBillingClient(srv.URL, "bill-secret", 2*time.Second)
	_, err := billClient.ListBills(context.Background())
	if !errors.Is(err, client.ErrUpstream) {
		t.Fatalf("err = %v, want client.ErrUpstream", err)
	}
}
