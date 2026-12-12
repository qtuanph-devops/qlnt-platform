// Package events defines the domain outbox envelope for Billing-produced events
// consumed by Notification.
//
// Billing's outbox HTTP handler currently encodes CreatedAt as the Java
// LocalDateTime shape in a JSON string, while this domain type uses time.Time.
// Consumers must map the wire value at their HTTP boundary; the Notification
// Billing client does that explicitly.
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
//
// CreatedAt is a domain time. Do not deserialize Billing's HTTP response
// directly into this struct: that wire type uses a LocalDateTime string.
type Envelope struct {
	ID            int64           `json:"id"`
	AggregateType string          `json:"aggregateType"`
	AggregateID   int64           `json:"aggregateId"`
	Type          string          `json:"type"`
	Payload       json.RawMessage `json:"payload"`
	CreatedAt     time.Time       `json:"createdAt"`
}
