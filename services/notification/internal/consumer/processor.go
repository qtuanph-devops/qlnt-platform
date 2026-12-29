package consumer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"

	domain "github.com/qtuanph-devops/qlnt-platform/services/notification/internal/domain"
	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/events"
)

// ErrPermanentSkip marks an event that will never succeed (deleted bill,
// unknown type, malformed payload or missing apartment). The worker acks it so
// it cannot block the outbox.
var ErrPermanentSkip = errors.New("permanent skip")

// NotificationCreator creates one idempotent notification. *domain.Service
// satisfies it.
type NotificationCreator interface {
	CreateInternal(ctx context.Context, input domain.CreateNotificationInput) (domain.Notification, bool, error)
}

// Processor turns one Billing outbox event into inbox notifications.
type Processor struct {
	property domain.PropertyClient
	notifier NotificationCreator
}

// NewProcessor creates an outbox event processor.
func NewProcessor(property domain.PropertyClient, notifier NotificationCreator) *Processor {
	return &Processor{property: property, notifier: notifier}
}

type billPayload struct {
	BillID          int64      `json:"billId"`
	ApartmentNumber string     `json:"apartmentNumber"`
	BillType        string     `json:"billType"`
	Amount          amountText `json:"amount"`
	DueDate         *string    `json:"dueDate"`
	Description     *string    `json:"description"`
}

// Process handles one event. nil means "ack". ErrPermanentSkip means "ack and
// never retry". Any other error is transient.
func (p *Processor) Process(ctx context.Context, event events.Envelope) error {
	switch event.Type {
	case events.BillDeleted:
		return nil
	case events.BillCreated, events.BillUpdated, events.BillPaid, events.BillDueSoon:
	default:
		return fmt.Errorf("%w: unsupported event type %q", ErrPermanentSkip, event.Type)
	}

	if p.property == nil || p.notifier == nil {
		return errors.New("outbox processor dependencies are not configured")
	}

	var payload billPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return fmt.Errorf("%w: decode payload: %w", ErrPermanentSkip, err)
	}
	if payload.BillID <= 0 {
		return fmt.Errorf("%w: event %d has invalid billId", ErrPermanentSkip, event.ID)
	}
	apartmentNumber := strings.TrimSpace(payload.ApartmentNumber)
	if apartmentNumber == "" {
		return fmt.Errorf("%w: event %d has no apartmentNumber", ErrPermanentSkip, event.ID)
	}

	residentIDs, err := p.property.ResidentIDsForApartment(ctx, apartmentNumber)
	if err != nil {
		if errors.Is(err, domain.ErrApartmentNotFound) {
			return fmt.Errorf("%w: apartment %q not found", ErrPermanentSkip, apartmentNumber)
		}
		return fmt.Errorf("resolve occupants of apartment %q: %w", apartmentNumber, err)
	}

	message, linkHeader, linkAPI := buildContent(event.Type, payload)
	for _, residentID := range residentIDs {
		sourceEventID := strconv.FormatInt(event.ID, 10) + ":" + strconv.FormatInt(residentID, 10)
		input := domain.CreateNotificationInput{
			ResidentID:    residentID,
			Message:       message,
			LinkHeader:    linkHeader,
			LinkAPI:       linkAPI,
			SourceEventID: &sourceEventID,
		}
		if _, _, err := p.notifier.CreateInternal(ctx, input); err != nil {
			var validation *domain.ValidationError
			if errors.As(err, &validation) {
				return fmt.Errorf("%w: create notification for resident %d: %w", ErrPermanentSkip, residentID, err)
			}
			return fmt.Errorf("create notification for resident %d: %w", residentID, err)
		}
	}
	return nil
}

func buildContent(eventType string, payload billPayload) (string, *string, *string) {
	billType := strings.TrimSpace(payload.BillType)
	if billType == "" {
		billType = "Hóa đơn"
	}
	apartmentNumber := strings.TrimSpace(payload.ApartmentNumber)
	amount := formatAmount(string(payload.Amount))
	dueDate := formatDueDate(payload.DueDate)

	var message string
	switch eventType {
	case events.BillCreated:
		message = fmt.Sprintf("Hóa đơn %s mới cho căn hộ %s. Số tiền: %s VNĐ. Hạn thanh toán: %s.",
			billType, apartmentNumber, amount, dueDate)
	case events.BillUpdated:
		message = fmt.Sprintf("Hóa đơn %s của căn hộ %s đã được cập nhật. Số tiền: %s VNĐ. Hạn thanh toán: %s.",
			billType, apartmentNumber, amount, dueDate)
	case events.BillPaid:
		message = fmt.Sprintf("Thanh toán thành công! Hóa đơn %s cho căn hộ %s đã được thanh toán. Số tiền: %s VNĐ.",
			billType, apartmentNumber, amount)
	case events.BillDueSoon:
		message = fmt.Sprintf("Nhắc nhở thanh toán: Hóa đơn %s cho căn hộ %s sắp đến hạn. Số tiền: %s VNĐ. Hạn thanh toán: %s. Vui lòng thanh toán đúng hạn!",
			billType, apartmentNumber, amount, dueDate)
	}

	linkHeaderText := "Bill #" + strconv.FormatInt(payload.BillID, 10)
	if payload.Description != nil {
		if description := strings.TrimSpace(*payload.Description); description != "" {
			linkHeaderText = "Bill: " + description
		}
	}

	linkAPIText := "/user/apartment-detail"
	if eventType != events.BillPaid && payload.BillID > 0 {
		linkAPIText = fmt.Sprintf("/bills/%d/payment", payload.BillID)
	}
	return message, &linkHeaderText, &linkAPIText
}

// amountText accepts both JSON numbers and JSON strings so a payload change in
// Billing cannot poison the consumer.
type amountText string

func (a *amountText) UnmarshalJSON(data []byte) error {
	raw := strings.TrimSpace(string(data))
	if raw == "" || raw == "null" {
		*a = ""
		return nil
	}
	if strings.HasPrefix(raw, `"`) {
		var value string
		if err := json.Unmarshal(data, &value); err != nil {
			return err
		}
		*a = amountText(value)
		return nil
	}
	*a = amountText(raw)
	return nil
}

// formatAmount renders a non-negative decimal amount as grouped VNĐ digits
// (for example 1500000 -> 1.500.000) without using floating point.
func formatAmount(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "0"
	}
	value, ok := new(big.Rat).SetString(raw)
	if !ok {
		return raw
	}
	value.Add(value, big.NewRat(1, 2))
	whole := new(big.Int).Quo(value.Num(), value.Denom())
	return groupDigits(whole.String())
}

func groupDigits(digits string) string {
	negative := strings.HasPrefix(digits, "-")
	if negative {
		digits = strings.TrimPrefix(digits, "-")
	}
	if len(digits) <= 3 {
		if negative {
			return "-" + digits
		}
		return digits
	}

	var builder strings.Builder
	firstGroup := len(digits) % 3
	if firstGroup == 0 {
		firstGroup = 3
	}
	builder.WriteString(digits[:firstGroup])
	for index := firstGroup; index < len(digits); index += 3 {
		builder.WriteByte('.')
		builder.WriteString(digits[index : index+3])
	}
	if negative {
		return "-" + builder.String()
	}
	return builder.String()
}

func formatDueDate(value *string) string {
	if value == nil {
		return "không xác định"
	}
	raw := strings.TrimSpace(*value)
	if raw == "" {
		return "không xác định"
	}
	parsed, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return raw
	}
	return parsed.Format("02/01/2006")
}
