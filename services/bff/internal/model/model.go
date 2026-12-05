// Package model contains the canonical data shapes exchanged between the BFF
// orchestration layer and the downstream service clients.
package model

import "encoding/json"

// User is an Identity user row. Resident is populated by some internal
// endpoints and may be nil when only the user is returned.
type User struct {
	ID         int64     `json:"id"`
	Name       string    `json:"name"`
	Role       string    `json:"role"`
	Activation bool      `json:"activation"`
	ResidentID *int64    `json:"residentId"`
	Resident   *Resident `json:"resident,omitempty"`
}

// Resident is an Identity resident. Username and Activation are only present
// on the internal filter list response.
type Resident struct {
	ID               int64    `json:"id"`
	FullName         string   `json:"fullName"`
	Email            string   `json:"email"`
	Phone            *string  `json:"phone"`
	Age              *int64   `json:"age"`
	Gender           *string  `json:"gender"`
	ApartmentNumbers []string `json:"apartmentNumbers"`
	Role             string   `json:"role"`
	Status           *string  `json:"status"`
	Username         *string  `json:"username,omitempty"`
	Activation       *bool    `json:"activation,omitempty"`
}

// Apartment is a Property apartment snapshot.
type Apartment struct {
	ID              int64    `json:"id"`
	ApartmentNumber string   `json:"apartmentNumber"`
	RoomNumber      string   `json:"roomNumber"`
	Floor           *int32   `json:"floor"`
	Area            *float64 `json:"area"`
	Status          *string  `json:"status"`
	Type            *string  `json:"type"`
}

// Occupant is an ACTIVE resident of an apartment, enriched by Property from
// its resident projection read model.
type Occupant struct {
	ResidentID int64   `json:"residentId"`
	FullName   string  `json:"fullName"`
	Email      *string `json:"email"`
	Phone      *string `json:"phone"`
	Age        *int64  `json:"age"`
	Gender     *string `json:"gender"`
	Status     *string `json:"status"`
	Role       *string `json:"role"`
}

// Bill mirrors the Billing internal BillFull JSON. Amount uses json.Number so
// decimal amounts keep their original JSON representation.
type Bill struct {
	ID                   int64       `json:"id"`
	ApartmentNumber      string      `json:"apartmentNumber"`
	BillType             string      `json:"billType"`
	Amount               json.Number `json:"amount"`
	DueDate              *string     `json:"dueDate"`
	Description          *string     `json:"description"`
	Status               string      `json:"status"`
	CreatedAt            string      `json:"createdAt"`
	QRCodeURL            *string     `json:"qrCodeUrl"`
	TransactionID        *string     `json:"transactionId"`
	LastCheckTime        *string     `json:"lastCheckTime"`
	PaymentError         *string     `json:"paymentError"`
	PaymentReferenceCode *string     `json:"paymentReferenceCode"`
	InvoiceID            *int64      `json:"invoiceId"`
	Paid                 bool        `json:"paid"`
}

// Projection is the Property resident projection upsert body.
type Projection struct {
	ResidentID int64   `json:"residentId"`
	FullName   string  `json:"fullName"`
	Email      *string `json:"email"`
	Phone      *string `json:"phone"`
	Age        *int64  `json:"age"`
	Gender     *string `json:"gender"`
	Status     *string `json:"status"`
	Role       *string `json:"role"`
}

// FirstOccupancy is one ACTIVE occupancy whose initial bills are still
// PENDING in Property. OccupancyID makes the Billing request ID stable per
// tenancy.
type FirstOccupancy struct {
	ApartmentNumber string `json:"apartmentNumber"`
	OccupancyID     int64  `json:"occupancyId"`
}

// SyncResult is the Property full-set apartment sync response.
type SyncResult struct {
	Added                          []string         `json:"added"`
	Removed                        []string         `json:"removed"`
	FirstOccupancy                 []FirstOccupancy `json:"firstOccupancy"`
	FirstOccupancyApartmentNumbers []string         `json:"firstOccupancyApartmentNumbers"`
}

// UserFilter is the subset of resident filters supported by the Identity
// internal list endpoint. The internal status filter accepts one resident
// status; the orchestration layer fans out when several are requested.
type UserFilter struct {
	FullName    string
	Username    string
	Role        string
	Status      string
	FilterLogic string
}

// CreateUserInput is sent to Identity POST /internal/v1/users.
type CreateUserInput struct {
	Name             string   `json:"name"`
	Password         string   `json:"password"`
	Role             string   `json:"role"`
	FullName         string   `json:"fullName"`
	Age              *int64   `json:"age"`
	Phone            *string  `json:"phone"`
	Email            string   `json:"email"`
	ApartmentNumbers []string `json:"apartmentNumbers"`
	Status           *string  `json:"status"`
	Activation       *bool    `json:"activation,omitempty"`
}

// UpdateUserInput is sent to Identity PUT /internal/v1/users/{id}. Email and
// gender are intentionally absent: the public edit DTO does not carry them and
// Identity keeps the existing values.
type UpdateUserInput struct {
	FullName         string   `json:"fullName"`
	Age              *int64   `json:"age"`
	Phone            *string  `json:"phone"`
	Role             string   `json:"role"`
	ApartmentNumbers []string `json:"apartmentNumbers"`
	Status           *string  `json:"status"`
}
