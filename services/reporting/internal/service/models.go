// Package service implements read-only aggregation and reporting use cases.
package service

import (
	"context"
	"encoding/json"
)

// IdentityAPI reads users and residents from the Identity service.
type IdentityAPI interface {
	ListUsers(ctx context.Context) ([]UserRecord, error)
	ListResidents(ctx context.Context) ([]ResidentRecord, error)
}

// PropertyAPI reads apartments from the Property service.
type PropertyAPI interface {
	ListApartments(ctx context.Context) ([]ApartmentRecord, error)
}

// BillingAPI reads all bills from the Billing service.
type BillingAPI interface {
	ListBills(ctx context.Context) ([]BillRecord, error)
}

// UserRecord mirrors Identity's internal user DTO.
type UserRecord struct {
	ID         int64           `json:"id"`
	Name       string          `json:"name"`
	Role       string          `json:"role"`
	Activation bool            `json:"activation"`
	ResidentID *int64          `json:"residentId"`
	Resident   *ResidentRecord `json:"resident,omitempty"`
}

// ResidentRecord mirrors Identity's internal resident DTO.
type ResidentRecord struct {
	ID               int64    `json:"id"`
	FullName         string   `json:"fullName"`
	Email            string   `json:"email"`
	Phone            *string  `json:"phone"`
	Age              *int64   `json:"age"`
	Gender           *string  `json:"gender"`
	ApartmentNumbers []string `json:"apartmentNumbers"`
	Role             string   `json:"role"`
	Status           *string  `json:"status"`
}

// ApartmentRecord mirrors Property's internal apartment DTO.
type ApartmentRecord struct {
	ID              int64    `json:"id"`
	ApartmentNumber string   `json:"apartmentNumber"`
	RoomNumber      string   `json:"roomNumber"`
	Floor           *int32   `json:"floor"`
	Area            *float64 `json:"area"`
	Status          *string  `json:"status"`
	Type            *string  `json:"type"`
}

// BillRecord mirrors Billing's internal BillFull DTO.
type BillRecord struct {
	ID              int64       `json:"id"`
	ApartmentNumber string      `json:"apartmentNumber"`
	BillType        string      `json:"billType"`
	Amount          json.Number `json:"amount"`
	DueDate         *string     `json:"dueDate"`
	Description     *string     `json:"description"`
	Status          string      `json:"status"`
	CreatedAt       string      `json:"createdAt"`
	Paid            bool        `json:"paid"`
}

// UserExportRow is one flattened row in GET /api/export/users.
type UserExportRow struct {
	ID               int64
	Name             string
	FullName         string
	Email            string
	Phone            string
	Age              *int64
	Role             string
	Activation       bool
	ApartmentNumbers []string
	Status           *string
}

// RevenueReport is the response of GET /api/reports/revenue.
type RevenueReport struct {
	From          string                 `json:"from,omitempty"`
	To            string                 `json:"to,omitempty"`
	GroupBy       string                 `json:"groupBy"`
	TotalBills    int                    `json:"totalBills"`
	PaidBills     int                    `json:"paidBills"`
	UnpaidBills   int                    `json:"unpaidBills"`
	OverdueBills  int                    `json:"overdueBills"`
	TotalAmount   string                 `json:"totalAmount"`
	PaidAmount    string                 `json:"paidAmount"`
	UnpaidAmount  string                 `json:"unpaidAmount"`
	OverdueAmount string                 `json:"overdueAmount"`
	ByType        []RevenueTypeSummary   `json:"byType"`
	ByPeriod      []RevenuePeriodSummary `json:"byPeriod"`
}

// RevenueTypeSummary groups bill counts and amounts by bill type.
type RevenueTypeSummary struct {
	BillType     string `json:"billType"`
	TotalBills   int    `json:"totalBills"`
	PaidBills    int    `json:"paidBills"`
	UnpaidBills  int    `json:"unpaidBills"`
	TotalAmount  string `json:"totalAmount"`
	PaidAmount   string `json:"paidAmount"`
	UnpaidAmount string `json:"unpaidAmount"`
}

// RevenuePeriodSummary groups bill counts and amounts by period key.
type RevenuePeriodSummary struct {
	Period       string `json:"period"`
	TotalBills   int    `json:"totalBills"`
	PaidBills    int    `json:"paidBills"`
	UnpaidBills  int    `json:"unpaidBills"`
	TotalAmount  string `json:"totalAmount"`
	PaidAmount   string `json:"paidAmount"`
	UnpaidAmount string `json:"unpaidAmount"`
}

// ApartmentReport is the response of GET /api/reports/apartments.
type ApartmentReport struct {
	TotalApartments    int            `json:"totalApartments"`
	OccupiedApartments int            `json:"occupiedApartments"`
	VacantApartments   int            `json:"vacantApartments"`
	OccupancyRate      float64        `json:"occupancyRate"`
	TotalArea          float64        `json:"totalArea"`
	AverageArea        float64        `json:"averageArea"`
	ByStatus           map[string]int `json:"byStatus"`
	ByType             map[string]int `json:"byType"`
	ByFloor            []FloorSummary `json:"byFloor"`
}

// FloorSummary breaks down apartments on a single floor.
type FloorSummary struct {
	Floor    int32 `json:"floor"`
	Total    int   `json:"total"`
	Occupied int   `json:"occupied"`
	Vacant   int   `json:"vacant"`
}

// OverviewReport is the response of GET /api/reports/overview.
type OverviewReport struct {
	Users struct {
		Total     int `json:"total"`
		Active    int `json:"active"`
		Inactive  int `json:"inactive"`
		Admins    int `json:"admins"`
		Residents int `json:"residents"`
	} `json:"users"`
	Apartments struct {
		Total         int     `json:"total"`
		Occupied      int     `json:"occupied"`
		Vacant        int     `json:"vacant"`
		OccupancyRate float64 `json:"occupancyRate"`
	} `json:"apartments"`
	Billing struct {
		TotalBills    int    `json:"totalBills"`
		PaidBills     int    `json:"paidBills"`
		UnpaidBills   int    `json:"unpaidBills"`
		OverdueBills  int    `json:"overdueBills"`
		TotalAmount   string `json:"totalAmount"`
		PaidAmount    string `json:"paidAmount"`
		UnpaidAmount  string `json:"unpaidAmount"`
		OverdueAmount string `json:"overdueAmount"`
	} `json:"billing"`
}
