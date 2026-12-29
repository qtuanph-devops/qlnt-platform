// Package billing contains the bill, fee-unit and payment domain model.
package billing

import (
	"context"
	"errors"
	"time"

	"github.com/shopspring/decimal"
)

// BillStatus is the lifecycle status stored in bills.status.
type BillStatus string

const (
	// StatusUnpaid means the bill has not been paid.
	StatusUnpaid BillStatus = "UNPAID"
	// StatusPaid means the bill has been paid.
	StatusPaid BillStatus = "PAID"
)

// BillType mirrors the Java core enum. Values are case-sensitive.
type BillType string

const (
	// TypeFixedCost is a fixed monthly cost.
	TypeFixedCost BillType = "FIXED_COST"
	// TypeServiceCost is a service cost.
	TypeServiceCost BillType = "SERVICE_COST"
	// TypeContribution is a community contribution.
	TypeContribution BillType = "CONTRIBUTION"
	// TypeElectricity is an electricity bill.
	TypeElectricity BillType = "ELECTRICITY"
	// TypeWater is a water bill.
	TypeWater BillType = "WATER"
	// TypeOther is any other bill.
	TypeOther BillType = "OTHER"
)

// IsValidBillType reports whether value is an exact, case-sensitive bill type.
func IsValidBillType(value string) bool {
	switch BillType(value) {
	case TypeFixedCost, TypeServiceCost, TypeContribution, TypeElectricity, TypeWater, TypeOther:
		return true
	default:
		return false
	}
}

// IsValidBillStatus reports whether value is an exact, case-sensitive status.
func IsValidBillStatus(value string) bool {
	switch BillStatus(value) {
	case StatusUnpaid, StatusPaid:
		return true
	default:
		return false
	}
}

var (
	// ErrNotFound means the bill does not exist.
	ErrNotFound = errors.New("bill not found")
	// ErrAlreadyPaid means the bill is already PAID.
	ErrAlreadyPaid = errors.New("bill already paid")
	// ErrInvalidRequest means the request body is invalid.
	ErrInvalidRequest = errors.New("invalid request")
	// ErrRepositoryNotConfigured guards against a nil repository.
	ErrRepositoryNotConfigured = errors.New("billing repository is not configured")
)

// Bill is a row of the bills table.
//
// Amount is NUMERIC(14,2) in PostgreSQL and decimal in Go; the Java core used
// Double. DueDate and the payment timestamps are nullable because legacy rows
// can have NULL values even though the admin DTO requires them.
type Bill struct {
	ID                   int64
	ApartmentNumber      string
	ApartmentID          *int64
	BillType             BillType
	Amount               decimal.Decimal
	DueDate              *time.Time
	Description          *string
	Status               BillStatus
	CreatedAt            time.Time
	QRCodeURL            *string
	TransactionID        *string
	LastCheckTime        *time.Time
	PaymentError         *string
	PaymentReferenceCode *string
	InvoiceID            *int64
}

// IsPaid reports whether the bill status is PAID.
func (b Bill) IsPaid() bool {
	return b.Status == StatusPaid
}

// FeeUnit is the singleton apartment_fee_units row (id=1).
type FeeUnit struct {
	ID                         int64 `json:"id"`
	ApartmentPricePerM2        int64 `json:"apartmentPricePerM2"`
	ServiceFeePerM2            int64 `json:"serviceFeePerM2"`
	MotorbikeParkingFeeByMonth int64 `json:"motorbikeParkingFeeByMonth"`
	MotorbikeParkingFeeByHour  int64 `json:"motorbikeParkingFeeByHour"`
	CarParkingFeeByMonth       int64 `json:"carParkingFeeByMonth"`
	CarParkingFeeByHour        int64 `json:"carParkingFeeByHour"`
	WaterFeePerM3              int64 `json:"waterFeePerM3"`
	ElectricityFeePerKWh       int64 `json:"electricityFeePerKWh"`
}

// DefaultFeeUnit returns the seed values created by the Java core when the
// singleton row is missing.
func DefaultFeeUnit() FeeUnit {
	return FeeUnit{
		ID:                         1,
		ApartmentPricePerM2:        300000,
		ServiceFeePerM2:            15000,
		MotorbikeParkingFeeByMonth: 100000,
		MotorbikeParkingFeeByHour:  5000,
		CarParkingFeeByMonth:       1500000,
		CarParkingFeeByHour:        15000,
		WaterFeePerM3:              15000,
		ElectricityFeePerKWh:       3500,
	}
}

// ApartmentSnapshot is the subset of the property internal API needed by
// billing. It never comes from the billing database.
type ApartmentSnapshot struct {
	ID              int64
	ApartmentNumber string
	Floor           *int32
	Area            *decimal.Decimal
	Status          *string
	Type            *string
}

// PropertyClient is the billing-side port for the property internal API.
type PropertyClient interface {
	GetApartmentByNumber(ctx context.Context, number string) (*ApartmentSnapshot, error)
	GetApartmentByID(ctx context.Context, id int64) (*ApartmentSnapshot, error)
	ListApartments(ctx context.Context) ([]ApartmentSnapshot, error)
	ListApartmentsByFloors(ctx context.Context, floors []int32) ([]ApartmentSnapshot, error)
}
