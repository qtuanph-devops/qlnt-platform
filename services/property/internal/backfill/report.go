package backfill

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// ReportFormatVersion is bumped when the JSON report schema changes.
const ReportFormatVersion = 1

// EntityCounts compares one logical entity between core and property.
type EntityCounts struct {
	Core           int64 `json:"core"`
	PropertyBefore int64 `json:"propertyBefore"`
	PropertyAfter  int64 `json:"propertyAfter"`
}

// Counts groups the core/property counts of the report.
type Counts struct {
	Apartments        EntityCounts `json:"apartments"`
	Residents         EntityCounts `json:"residents"`
	ActiveOccupancies EntityCounts `json:"activeOccupancies"`
}

// PlanStats reports what the diff planned and what was actually written.
// Inserted/Updated are zero in dry-run mode; WouldInsert/WouldUpdate describe
// the simulated outcome.
type PlanStats struct {
	WouldInsert int `json:"wouldInsert"`
	WouldUpdate int `json:"wouldUpdate"`
	Unchanged   int `json:"unchanged"`
	// Skipped counts rows that could not be written because of an ownership
	// conflict (currently only apartment numbers).
	Skipped  int `json:"skipped"`
	Inserted int `json:"inserted"`
	Updated  int `json:"updated"`
}

// MergeSummary describes the volume and data-quality outcome of the legacy
// membership union.
type MergeSummary struct {
	ApartmentResidentRows       int `json:"apartmentResidentRows"`
	ApartmentResidentDuplicates int `json:"apartmentResidentDuplicates"`
	ResidentNumberRows          int `json:"residentNumberRows"`
	ResidentNumberDuplicates    int `json:"residentNumberDuplicates"`
	UniqueMemberships           int `json:"uniqueMemberships"`
	ConflictCount               int `json:"conflictCount"`
	UnknownApartmentNumberCount int `json:"unknownApartmentNumberCount"`
	OrphanMembershipCount       int `json:"orphanMembershipCount"`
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

	Counts      Counts           `json:"counts"`
	Apartments  PlanStats        `json:"apartments"`
	Residents   PlanStats        `json:"residents"`
	Occupancies PlanStats        `json:"occupancies"`
	Merge       MergeSummary     `json:"merge"`
	Sequences   []SequenceUpdate `json:"sequences"`

	ApartmentNumberConflictCount int                       `json:"apartmentNumberConflictCount"`
	ApartmentNumberConflicts     []ApartmentNumberConflict `json:"apartmentNumberConflicts"`
	Conflicts                    []MergeConflict           `json:"conflicts"`
	UnknownApartmentNumbers      []UnknownApartmentNumber  `json:"unknownApartmentNumbers"`
	OrphanMemberships            []OrphanMembership        `json:"orphanMemberships"`
	MissingResidentProjections   IDGap                     `json:"missingResidentProjections"`
	MissingApartments            IDGap                     `json:"missingApartments"`
	UnknownResidentIDs           IDGap                     `json:"unknownResidentIds"`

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

	line(&b, "property backfill")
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
	line(&b, "  apartments         core=%d property_before=%d property_after=%d",
		report.Counts.Apartments.Core, report.Counts.Apartments.PropertyBefore, report.Counts.Apartments.PropertyAfter)
	line(&b, "  residents          core=%d property_before=%d property_after=%d",
		report.Counts.Residents.Core, report.Counts.Residents.PropertyBefore, report.Counts.Residents.PropertyAfter)
	line(&b, "  active_occupancies core=%d property_before=%d property_after=%d",
		report.Counts.ActiveOccupancies.Core, report.Counts.ActiveOccupancies.PropertyBefore, report.Counts.ActiveOccupancies.PropertyAfter)
	line(&b, "")

	line(&b, "plans")
	line(&b, "  apartments: would_insert=%d would_update=%d unchanged=%d skipped=%d inserted=%d updated=%d",
		report.Apartments.WouldInsert, report.Apartments.WouldUpdate, report.Apartments.Unchanged,
		report.Apartments.Skipped, report.Apartments.Inserted, report.Apartments.Updated)
	line(&b, "  residents:  would_insert=%d would_update=%d unchanged=%d skipped=%d inserted=%d updated=%d",
		report.Residents.WouldInsert, report.Residents.WouldUpdate, report.Residents.Unchanged,
		report.Residents.Skipped, report.Residents.Inserted, report.Residents.Updated)
	line(&b, "  occupancies: would_insert=%d unchanged=%d skipped=%d inserted=%d",
		report.Occupancies.WouldInsert, report.Occupancies.Unchanged,
		report.Occupancies.Skipped, report.Occupancies.Inserted)
	line(&b, "  membership merge: apartment_residents_rows=%d duplicates=%d resident_number_rows=%d duplicates=%d unique=%d",
		report.Merge.ApartmentResidentRows, report.Merge.ApartmentResidentDuplicates,
		report.Merge.ResidentNumberRows, report.Merge.ResidentNumberDuplicates,
		report.Merge.UniqueMemberships)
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
	line(&b, "  apartment_number_conflicts: %d (showing %d)", report.ApartmentNumberConflictCount, len(report.ApartmentNumberConflicts))
	for _, conflict := range report.ApartmentNumberConflicts {
		line(&b, "    core_id=%d core_number=%s property_id=%d property_number=%s reason=%s",
			conflict.CoreID, conflict.CoreApartmentNumber, conflict.PropertyID,
			conflict.PropertyApartmentNumber, conflict.Reason)
	}
	line(&b, "  membership_conflicts: %d (showing %d)", report.Merge.ConflictCount, len(report.Conflicts))
	for _, conflict := range report.Conflicts {
		line(&b, "    resident_id=%d only_apartment_residents=%s only_resident_numbers=%s",
			conflict.ResidentID, formatIDList(conflict.ApartmentResidentIDs),
			formatIDList(conflict.ResidentNumberIDs))
	}
	line(&b, "  unknown_apartment_numbers: %d (showing %d)", report.Merge.UnknownApartmentNumberCount, len(report.UnknownApartmentNumbers))
	for _, unknown := range report.UnknownApartmentNumbers {
		line(&b, "    resident_id=%d apartment_number=%s", unknown.ResidentID, unknown.ApartmentNumber)
	}
	line(&b, "  orphan_memberships: %d (showing %d)", report.Merge.OrphanMembershipCount, len(report.OrphanMemberships))
	for _, orphan := range report.OrphanMemberships {
		line(&b, "    source=%s resident_id=%d apartment_id=%s apartment_number=%s reason=%s",
			orphan.Source, orphan.ResidentID, formatOptionalID(orphan.ApartmentID),
			orphan.ApartmentNumber, orphan.Reason)
	}
	line(&b, "  missing_resident_projections: %d %s", report.MissingResidentProjections.Count, formatIDGap(report.MissingResidentProjections))
	line(&b, "  missing_apartments: %d %s", report.MissingApartments.Count, formatIDGap(report.MissingApartments))
	line(&b, "  unknown_resident_ids: %d %s", report.UnknownResidentIDs.Count, formatIDGap(report.UnknownResidentIDs))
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

func formatOptionalID(id *int64) string {
	if id == nil {
		return "-"
	}
	return strconv.FormatInt(*id, 10)
}

func formatIDGap(gap IDGap) string {
	if gap.Count == 0 {
		return ""
	}
	text := "ids=" + formatIDList(gap.IDs)
	if gap.Truncated {
		text += fmt.Sprintf(" (showing %d of %d)", len(gap.IDs), gap.Count)
	}
	return text
}
