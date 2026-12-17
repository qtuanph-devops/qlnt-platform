package backfill

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// ReportFormatVersion is bumped when the JSON report schema changes.
const ReportFormatVersion = 1

// EntityCounts compares one logical entity between core and billing.
type EntityCounts struct {
	Core         int64 `json:"core"`
	TargetBefore int64 `json:"targetBefore"`
	TargetAfter  int64 `json:"targetAfter"`
}

// Counts groups the core/billing counts of the report.
type Counts struct {
	Bills    EntityCounts `json:"bills"`
	FeeUnits EntityCounts `json:"feeUnits"`
}

// PlanStats reports what the diff planned and what was actually written.
// Inserted/Updated are zero in dry-run mode; WouldInsert/WouldUpdate describe
// the simulated outcome.
type PlanStats struct {
	WouldInsert int `json:"wouldInsert"`
	WouldUpdate int `json:"wouldUpdate"`
	Unchanged   int `json:"unchanged"`
	// Skipped counts rows that could not be written because another target row
	// already owns the payment_reference_code.
	Skipped  int `json:"skipped"`
	Inserted int `json:"inserted"`
	Updated  int `json:"updated"`
}

// StatusTotal is the bill count and amount sum for one status.
type StatusTotal struct {
	Status string          `json:"status"`
	Count  int64           `json:"count"`
	Amount decimal.Decimal `json:"amount"`
}

// Totals is the reconciliation summary of the billing database.
type Totals struct {
	Bills     int64           `json:"bills"`
	SumAmount decimal.Decimal `json:"sumAmount"`
	ByStatus  []StatusTotal   `json:"byStatus"`
	FeeUnits  int64           `json:"feeUnits"`
}

// Report is the complete machine-readable outcome of one run.
type Report struct {
	FormatVersion int       `json:"formatVersion"`
	DryRun        bool      `json:"dryRun"`
	StartedAt     time.Time `json:"startedAt"`
	FinishedAt    time.Time `json:"finishedAt"`
	DurationMS    int64     `json:"durationMs"`
	// Error is set by the CLI when the run aborts before reconciliation.
	Error string `json:"error,omitempty"`

	Counts  Counts    `json:"counts"`
	Totals  Totals    `json:"totals"`
	Bills   PlanStats `json:"bills"`
	FeeUnit PlanStats `json:"feeUnit"`

	Sequences []SequenceUpdate `json:"sequences"`

	PaymentReferenceConflictCount int                  `json:"paymentReferenceConflictCount"`
	PaymentReferenceConflicts     []ReferenceConflict  `json:"paymentReferenceConflicts"`
	CoreDuplicateReferenceCount   int                  `json:"coreDuplicateReferenceCount"`
	CoreDuplicateReferences       []DuplicateReference `json:"coreDuplicateReferences"`
	OrphanBillCount               int                  `json:"orphanBillCount"`
	OrphanBills                   []OrphanBill         `json:"orphanBills"`

	Warnings       []string        `json:"warnings"`
	Reconciliation ReconcileReport `json:"reconciliation"`
}

// RenderJSON writes the report as indented JSON.
func RenderJSON(w io.Writer, report *Report) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(report); err != nil {
		return fmt.Errorf("encode backfill report: %w", err)
	}
	return nil
}

// RenderText writes a human-readable report.
func RenderText(w io.Writer, report *Report) error {
	var b strings.Builder

	line(&b, "billing backfill")
	line(&b, "format_version: %d", report.FormatVersion)
	if report.DryRun {
		line(&b, "mode: DRY RUN (no writes)")
	} else {
		line(&b, "mode: apply")
	}
	line(&b, "started: %s", report.StartedAt.Format(time.RFC3339))
	line(&b, "finished: %s", report.FinishedAt.Format(time.RFC3339))
	line(&b, "duration: %dms", report.DurationMS)
	if report.Error != "" {
		line(&b, "error: %s", report.Error)
	}
	line(&b, "")

	line(&b, "counts")
	line(&b, "  bills     core=%d target_before=%d target_after=%d",
		report.Counts.Bills.Core, report.Counts.Bills.TargetBefore, report.Counts.Bills.TargetAfter)
	line(&b, "  fee_units core=%d target_before=%d target_after=%d",
		report.Counts.FeeUnits.Core, report.Counts.FeeUnits.TargetBefore, report.Counts.FeeUnits.TargetAfter)
	line(&b, "")

	line(&b, "totals")
	line(&b, "  bills=%d sum_amount=%s fee_units=%d",
		report.Totals.Bills, report.Totals.SumAmount.StringFixed(2), report.Totals.FeeUnits)
	for _, status := range report.Totals.ByStatus {
		line(&b, "  status=%s count=%d amount=%s",
			status.Status, status.Count, status.Amount.StringFixed(2))
	}
	line(&b, "")

	line(&b, "plans")
	line(&b, "  bills:    would_insert=%d would_update=%d unchanged=%d skipped=%d inserted=%d updated=%d",
		report.Bills.WouldInsert, report.Bills.WouldUpdate, report.Bills.Unchanged,
		report.Bills.Skipped, report.Bills.Inserted, report.Bills.Updated)
	line(&b, "  fee_unit: would_insert=%d would_update=%d unchanged=%d inserted=%d updated=%d",
		report.FeeUnit.WouldInsert, report.FeeUnit.WouldUpdate, report.FeeUnit.Unchanged,
		report.FeeUnit.Inserted, report.FeeUnit.Updated)
	line(&b, "")

	line(&b, "sequences")
	if len(report.Sequences) == 0 {
		line(&b, "  (none)")
	}
	for _, sequence := range report.Sequences {
		line(&b, "  %s.%s: max=%d next=%d applied=%t skipped=%t sequence=%s %s",
			sequence.Table, sequence.Column, sequence.MaxID, sequence.NextValue,
			sequence.Applied, sequence.Skipped, sequence.Sequence, sequence.Detail)
	}
	line(&b, "")

	line(&b, "data quality")
	line(&b, "  payment_reference_conflicts: %d (showing %d)",
		report.PaymentReferenceConflictCount, len(report.PaymentReferenceConflicts))
	for _, conflict := range report.PaymentReferenceConflicts {
		line(&b, "    core_id=%d code=%s target_ids=%s reason=%s",
			conflict.CoreID, conflict.PaymentReferenceCode,
			formatIDList(conflict.TargetIDs), conflict.Reason)
	}
	line(&b, "  core_duplicate_references: %d (showing %d)",
		report.CoreDuplicateReferenceCount, len(report.CoreDuplicateReferences))
	for _, duplicate := range report.CoreDuplicateReferences {
		line(&b, "    code=%s bill_ids=%s",
			duplicate.PaymentReferenceCode, formatIDList(duplicate.BillIDs))
	}
	line(&b, "  orphan_bills: %d (showing %d)", report.OrphanBillCount, len(report.OrphanBills))
	for _, orphan := range report.OrphanBills {
		line(&b, "    apartment_number=%s bills=%d", orphan.ApartmentNumber, orphan.Count)
	}
	for _, warning := range report.Warnings {
		line(&b, "  warning: %s", warning)
	}
	line(&b, "")

	if report.Reconciliation.Failed {
		line(&b, "reconciliation: FAIL")
	} else {
		line(&b, "reconciliation: PASS")
	}
	for _, check := range report.Reconciliation.Checks {
		line(&b, "  [%s] %s count=%d %s", check.Status, check.Name, check.Count, check.Detail)
	}

	_, err := io.WriteString(w, b.String())
	if err != nil {
		return fmt.Errorf("write backfill report: %w", err)
	}
	return nil
}

func line(b *strings.Builder, format string, args ...any) {
	_, _ = fmt.Fprintf(b, format, args...)
	_, _ = b.WriteString("\n")
}

func formatIDList(ids []int64) string {
	if len(ids) == 0 {
		return "[]"
	}
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, strconv.FormatInt(id, 10))
	}
	return "[" + strings.Join(parts, ",") + "]"
}
