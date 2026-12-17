// Package events defines the domain outbox envelope for Billing-produced events
// consumed by Notification.
package events

import (
	"encoding/json"
	"time"
)

// Event type names published by Billing.
const (
	BillCreated = "bill.created"
	BillUpdated = "bill.updated"
	BillPaid    = "bill.paid"
	BillDeleted = "bill.deleted"
	BillDueSoon = "bill.due-soon"
)

// Envelope is one row of Billing's outbox_events table.
type Envelope struct {
	ID            int64           `json:"id"`
	AggregateType string          `json:"aggregateType"`
	AggregateID   int64           `json:"aggregateId"`
	Type          string          `json:"type"`
	Payload       json.RawMessage `json:"payload"`
	CreatedAt     time.Time       `json:"createdAt"`
}
