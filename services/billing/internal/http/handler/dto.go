package handler

import (
	"time"

	"github.com/shopspring/decimal"

	domain "github.com/qtuanph-devops/qlnt-platform/services/billing/internal/domain"
	"github.com/qtuanph-devops/qlnt-platform/services/billing/internal/platform"
)

// jsonDecimal marshals a decimal as a JSON number. The Java core returns
// amount as a JSON number, not a string.
type jsonDecimal decimal.Decimal

// MarshalJSON implements json.Marshaler.
func (d jsonDecimal) MarshalJSON() ([]byte, error) {
	return []byte(decimal.Decimal(d).String()), nil
}

// BillFullResponse mirrors the Java core Bill entity JSON.
type BillFullResponse struct {
	ID                   int64       `json:"id"`
	ApartmentNumber      string      `json:"apartmentNumber"`
	BillType             string      `json:"billType"`
	Amount               jsonDecimal `json:"amount"`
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

// BillListResponse mirrors the trimmed DTO returned by /api/bills/list and
// /api/bills/filter. It intentionally omits payment metadata.
type BillListResponse struct {
	ID              int64       `json:"id"`
	ApartmentNumber string      `json:"apartmentNumber"`
	BillType        string      `json:"billType"`
	Amount          jsonDecimal `json:"amount"`
	DueDate         *string     `json:"dueDate"`
	Description     string      `json:"description"`
	Status          string      `json:"status"`
}

// BillDTO is the admin create/edit body.
type BillDTO struct {
	ApartmentNumber *string          `json:"apartmentNumber"`
	BillType        *string          `json:"billType"`
	Description     *string          `json:"description"`
	Amount          *decimal.Decimal `json:"amount"`
	DueDate         *string          `json:"dueDate"`
}

// FirstOccupancyRequest is the internal first-occupancy body.
type FirstOccupancyRequest struct {
	ApartmentNumber string `json:"apartmentNumber"`
	RequestID       string `json:"requestId"`
}

// ManualPaymentRequest is the internal manual-payment body.
type ManualPaymentRequest struct {
	RequestID   string `json:"requestId"`
	ConfirmedBy string `json:"confirmedBy"`
}

// ProcessPaymentRequest is the body of POST /api/payments/process.
type ProcessPaymentRequest struct {
	BillID        *int64 `json:"billId"`
	ID            *int64 `json:"id"`
	PaymentMethod string `json:"paymentMethod"`
	Note          string `json:"note"`
	Reference     string `json:"reference"`
}

func toBillFullResponse(bill domain.Bill) BillFullResponse {
	return BillFullResponse{
		ID:                   bill.ID,
		ApartmentNumber:      bill.ApartmentNumber,
		BillType:             string(bill.BillType),
		Amount:               jsonDecimal(bill.Amount),
		DueDate:              formatDatePtr(bill.DueDate),
		Description:          bill.Description,
		Status:               string(bill.Status),
		CreatedAt:            platform.FormatDateTime(bill.CreatedAt),
		QRCodeURL:            bill.QRCodeURL,
		TransactionID:        bill.TransactionID,
		LastCheckTime:        formatDateTimePtr(bill.LastCheckTime),
		PaymentError:         bill.PaymentError,
		PaymentReferenceCode: bill.PaymentReferenceCode,
		InvoiceID:            bill.InvoiceID,
		Paid:                 bill.IsPaid(),
	}
}

func toBillListResponse(bill domain.Bill) BillListResponse {
	description := ""
	if bill.Description != nil {
		description = *bill.Description
	}
	return BillListResponse{
		ID:              bill.ID,
		ApartmentNumber: bill.ApartmentNumber,
		BillType:        string(bill.BillType),
		Amount:          jsonDecimal(bill.Amount),
		DueDate:         formatDatePtr(bill.DueDate),
		Description:     description,
		Status:          string(bill.Status),
	}
}

func toBillFullResponses(bills []domain.Bill) []BillFullResponse {
	items := make([]BillFullResponse, 0, len(bills))
	for _, bill := range bills {
		items = append(items, toBillFullResponse(bill))
	}
	return items
}

func toBillListResponses(bills []domain.Bill) []BillListResponse {
	items := make([]BillListResponse, 0, len(bills))
	for _, bill := range bills {
		items = append(items, toBillListResponse(bill))
	}
	return items
}

func formatDatePtr(value *time.Time) *string {
	if value == nil {
		return nil
	}
	formatted := platform.FormatDate(*value)
	return &formatted
}

func formatDateTimePtr(value *time.Time) *string {
	if value == nil {
		return nil
	}
	formatted := platform.FormatDateTime(*value)
	return &formatted
}
