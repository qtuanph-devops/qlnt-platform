package backfill

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// maxDetailedItems bounds how many data-quality items are kept in the report.
// The matching *Count fields always carry the full number.
const maxDetailedItems = 200

// Runner orchestrates one billing backfill run.
type Runner struct {
	core     *pgxpool.Pool
	target   *pgxpool.Pool
	property *pgxpool.Pool
	cfg      Config
	logger   *slog.Logger
}

// NewRunner creates a backfill runner. property may be nil; the orphan-bill
// check is then reported as skipped.
func NewRunner(core, target, property *pgxpool.Pool, cfg Config, logger *slog.Logger) (*Runner, error) {
	if core == nil {
		return nil, fmt.Errorf("core database pool is required")
	}
	if target == nil {
		return nil, fmt.Errorf("billing database pool is required")
	}
	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("invalid backfill config: %w", err)
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Runner{core: core, target: target, property: property, cfg: cfg, logger: logger}, nil
}

// Run performs the backfill and reconciliation. It returns a report even when
// it fails so callers can print partial diagnostics; the error always takes
// precedence over the report's reconciliation status.
func (r *Runner) Run(ctx context.Context) (*Report, error) {
	report := newReport(r.cfg.DryRun)
	defer finishReport(report)

	r.logger.Info("billing backfill starting",
		"dry_run", r.cfg.DryRun,
		"batch_size", r.cfg.BatchSize,
	)

	if err := CheckSourceSchema(ctx, r.core); err != nil {
		return report, err
	}
	if err := CheckTargetSchema(ctx, r.target); err != nil {
		return report, err
	}
	r.logger.Info("database schemas verified")

	coreBills, sourceStats, err := LoadCoreBills(ctx, r.core)
	if err != nil {
		return report, err
	}
	coreFeeUnit, err := LoadCoreFeeUnit(ctx, r.core)
	if err != nil {
		return report, err
	}
	apartmentIDs, apartmentsAvailable, err := LoadCoreApartmentIDs(ctx, r.core)
	if err != nil {
		return report, err
	}
	targetState, err := LoadTargetState(ctx, r.target)
	if err != nil {
		return report, err
	}
	beforeCounts, err := CountTarget(ctx, r.target)
	if err != nil {
		return report, err
	}

	report.Counts.Bills.Core = int64(len(coreBills))
	report.Counts.Bills.TargetBefore = beforeCounts.Bills
	if coreFeeUnit != nil {
		report.Counts.FeeUnits.Core = 1
	}
	report.Counts.FeeUnits.TargetBefore = beforeCounts.FeeUnits

	unresolvedNumbers := make(map[string]int)
	for index := range coreBills {
		if !apartmentsAvailable {
			break
		}
		if id, ok := apartmentIDs[coreBills[index].ApartmentNumber]; ok {
			coreBills[index].ApartmentID = &id
		} else {
			unresolvedNumbers[coreBills[index].ApartmentNumber]++
		}
	}

	r.logger.Info("source data loaded",
		"core_bills", len(coreBills),
		"core_fee_unit", coreFeeUnit != nil,
		"billing_bills", beforeCounts.Bills,
		"billing_fee_units", beforeCounts.FeeUnits,
	)

	// Bills.
	plan, err := PlanBills(coreBills, targetState.Bills)
	if err != nil {
		return report, err
	}
	report.Bills.WouldInsert = plan.WouldInsert
	report.Bills.WouldUpdate = plan.WouldUpdate
	report.Bills.Unchanged = plan.Unchanged
	report.Bills.Skipped = plan.Skipped
	report.PaymentReferenceConflictCount = len(plan.Conflicts)
	report.PaymentReferenceConflicts = truncate(plan.Conflicts, maxDetailedItems)

	coreDuplicates := FindDuplicateCoreReferences(coreBills)
	report.CoreDuplicateReferenceCount = len(coreDuplicates)
	report.CoreDuplicateReferences = truncate(coreDuplicates, maxDetailedItems)

	if plan.AmountRounded > 0 {
		report.Warnings = append(report.Warnings, fmt.Sprintf(
			"%d bill amounts were rounded to NUMERIC(14,2)", plan.AmountRounded,
		))
	}
	if sourceStats.MissingCreatedAt > 0 {
		report.Warnings = append(report.Warnings, fmt.Sprintf(
			"%d core bills had NULL created_at; the Unix epoch was used so the target NOT NULL column can be filled deterministically",
			sourceStats.MissingCreatedAt,
		))
	}
	if len(coreDuplicates) > 0 {
		report.Warnings = append(report.Warnings, fmt.Sprintf(
			"%d payment_reference_code values are duplicated in core; both rows are copied and reconciliation will fail until the source data is fixed",
			len(coreDuplicates),
		))
	}
	if len(plan.Conflicts) > 0 {
		report.Warnings = append(report.Warnings, fmt.Sprintf(
			"%d core bills were skipped because their payment_reference_code belongs to a different target bill id",
			len(plan.Conflicts),
		))
	}
	if len(unresolvedNumbers) > 0 {
		report.Warnings = append(report.Warnings, fmt.Sprintf(
			"%d apartment_number values in core bills have no core.apartments row; apartment_id will be NULL for new target rows",
			len(unresolvedNumbers),
		))
	}

	if !r.cfg.DryRun {
		inserted, err := UpsertBills(ctx, r.target, plan.ToWrite, r.cfg.BatchSize)
		if err != nil {
			return report, err
		}
		report.Bills.Inserted = inserted
		report.Bills.Updated = len(plan.ToWrite) - inserted
	}
	for _, bill := range plan.ToWrite {
		if existing, ok := targetState.Bills[bill.ID]; ok && existing.ApartmentID != nil {
			// The upsert preserves an existing target apartment_id.
			bill.ApartmentID = existing.ApartmentID
		}
		targetState.Bills[bill.ID] = bill
	}

	// Fee unit.
	feeUnitPlan := PlanFeeUnit(coreFeeUnit, targetState.FeeUnit)
	report.FeeUnit.WouldInsert = feeUnitPlan.WouldInsert
	report.FeeUnit.WouldUpdate = feeUnitPlan.WouldUpdate
	report.FeeUnit.Unchanged = feeUnitPlan.Unchanged
	if !r.cfg.DryRun && feeUnitPlan.ToWrite && feeUnitPlan.Row != nil {
		if err := UpsertFeeUnit(ctx, r.target, *feeUnitPlan.Row); err != nil {
			return report, err
		}
		report.FeeUnit.Inserted = feeUnitPlan.WouldInsert
		report.FeeUnit.Updated = feeUnitPlan.WouldUpdate
	}
	if feeUnitPlan.ToWrite && feeUnitPlan.Row != nil {
		targetState.FeeUnit = feeUnitPlan.Row
	}

	// Align bills_id_seq with max(id). This is a write, so dry-run only reports
	// the plan.
	sequence, err := SyncIDSequence(ctx, r.target, r.cfg.DryRun)
	if err != nil {
		return report, err
	}
	report.Sequences = append(report.Sequences, sequence)
	if sequence.Skipped {
		report.Warnings = append(report.Warnings, fmt.Sprintf(
			"sequence for bills.id was not found: %s", sequence.Detail,
		))
	}

	if r.cfg.DryRun {
		report.Counts.Bills.TargetAfter = beforeCounts.Bills
		report.Counts.FeeUnits.TargetAfter = beforeCounts.FeeUnits
		report.Warnings = append(report.Warnings, "DRY_RUN=true: no rows or sequences were written")
	} else {
		afterCounts, err := CountTarget(ctx, r.target)
		if err != nil {
			return report, err
		}
		report.Counts.Bills.TargetAfter = afterCounts.Bills
		report.Counts.FeeUnits.TargetAfter = afterCounts.FeeUnits
	}

	totals, err := LoadTargetTotals(ctx, r.target)
	if err != nil {
		return report, err
	}
	report.Totals = totals

	reconciliation, err := r.reconcile(ctx, coreBills, plan, coreDuplicates, targetState, report)
	if err != nil {
		return report, err
	}
	report.Reconciliation = reconciliation
	if report.Reconciliation.Failed {
		r.logger.Error("reconciliation failed",
			"failed_checks", strings.Join(report.Reconciliation.FailedChecks(), ", "),
		)
	} else {
		r.logger.Info("reconciliation passed")
	}

	r.logger.Info("billing backfill finished",
		"dry_run", r.cfg.DryRun,
		"bills_inserted", report.Bills.Inserted,
		"bills_updated", report.Bills.Updated,
		"fee_unit_inserted", report.FeeUnit.Inserted,
		"fee_unit_updated", report.FeeUnit.Updated,
		"reconcile_failed", report.Reconciliation.Failed,
	)

	return report, nil
}

func (r *Runner) reconcile(
	ctx context.Context,
	coreBills []BillRow,
	plan BillPlan,
	coreDuplicates []DuplicateReference,
	targetState TargetState,
	report *Report,
) (ReconcileReport, error) {
	rec := ReconcileReport{Checks: make([]Check, 0)}

	missing := make([]int64, 0)
	mismatched := make([]int64, 0)
	coreIDs := make(map[int64]struct{}, len(coreBills))
	for _, bill := range coreBills {
		coreIDs[bill.ID] = struct{}{}
		normalized, _, err := normalizeBill(bill)
		if err != nil {
			return ReconcileReport{}, err
		}
		existing, ok := targetState.Bills[bill.ID]
		if !ok {
			missing = append(missing, bill.ID)
			continue
		}
		normalized.ApartmentID = existing.ApartmentID
		if !billEqual(normalized, existing) {
			mismatched = append(mismatched, bill.ID)
		}
	}
	rec.Add(Check{
		Name:   "bills_missing_in_target",
		Status: failWhenPositive(int64(len(missing))),
		Count:  int64(len(missing)),
		Detail: gapDetail("core bill IDs not present in the target after the plan", missing),
	})
	rec.Add(Check{
		Name:   "bills_content_mismatch",
		Status: failWhenPositive(int64(len(mismatched))),
		Count:  int64(len(mismatched)),
		Detail: gapDetail("core bill IDs whose target row still differs after the plan", mismatched),
	})

	rec.Add(Check{
		Name:   "payment_reference_conflicts",
		Status: failWhenPositive(int64(len(plan.Conflicts))),
		Count:  int64(len(plan.Conflicts)),
		Detail: "core bills skipped because another target row owns the payment_reference_code",
	})
	rec.Add(Check{
		Name:   "core_duplicate_references",
		Status: warnWhenPositive(int64(len(coreDuplicates))),
		Count:  int64(len(coreDuplicates)),
		Detail: "payment_reference_code values duplicated in core; copied as-is",
	})

	extra := make([]int64, 0)
	for id := range targetState.Bills {
		if _, ok := coreIDs[id]; !ok {
			extra = append(extra, id)
		}
	}
	sort.Slice(extra, func(i, j int) bool { return extra[i] < extra[j] })
	rec.Add(Check{
		Name:   "bills_not_in_core",
		Status: CheckInfo,
		Count:  int64(len(extra)),
		Detail: gapDetail("target bill IDs that do not exist in core (kept)", extra),
	})

	// Totals from the target database.
	rec.Add(Check{
		Name:   "bills_total",
		Status: CheckInfo,
		Count:  report.Totals.Bills,
		Detail: "bills currently stored in the target database",
	})
	rec.Add(Check{
		Name:   "bills_sum_amount",
		Status: CheckInfo,
		Detail: "sum(amount)=" + report.Totals.SumAmount.StringFixed(2),
	})
	for _, status := range report.Totals.ByStatus {
		rec.Add(Check{
			Name:   "bills_status_" + status.Status,
			Status: CheckInfo,
			Count:  status.Count,
			Detail: "sum(amount)=" + status.Amount.StringFixed(2),
		})
	}
	rec.Add(Check{
		Name:   "fee_units_total",
		Status: CheckInfo,
		Count:  report.Totals.FeeUnits,
		Detail: "apartment_fee_units rows with id=1",
	})

	duplicates, err := CountDuplicateReferences(ctx, r.target)
	if err != nil {
		return ReconcileReport{}, err
	}
	rec.Add(Check{
		Name:   "duplicate_payment_reference_code",
		Status: failWhenPositive(int64(len(duplicates))),
		Count:  int64(len(duplicates)),
		Detail: duplicateDetail(duplicates),
	})

	sequence, err := ReadBillSequence(ctx, r.target)
	if err != nil {
		return ReconcileReport{}, err
	}
	rec.Add(sequenceCheck(sequence))

	feeUnitExists, err := FeeUnitExists(ctx, r.target)
	if err != nil {
		return ReconcileReport{}, err
	}
	if feeUnitExists {
		rec.Add(Check{Name: "fee_unit_id_1_present", Status: CheckPass, Detail: "apartment_fee_units id=1 exists"})
	} else {
		rec.Add(Check{Name: "fee_unit_id_1_present", Status: CheckFail, Count: 1, Detail: "apartment_fee_units id=1 is missing"})
	}

	if r.property == nil {
		rec.Add(Check{
			Name:   "orphan_bills",
			Status: CheckInfo,
			Detail: "skipped: property database URL not configured (set PROPERTY_DATABASE_URL or PROPERTY_SERVICE_DATABASE_URL)",
		})
	} else {
		numbers, err := LoadPropertyApartmentNumbers(ctx, r.property)
		if err != nil {
			return ReconcileReport{}, err
		}
		orphans, err := FindOrphanBills(ctx, r.target, numbers)
		if err != nil {
			return ReconcileReport{}, err
		}
		var orphanRows int64
		for _, orphan := range orphans {
			orphanRows += orphan.Count
		}
		report.OrphanBillCount = int(orphanRows)
		report.OrphanBills = truncate(orphans, maxDetailedItems)
		rec.Add(Check{
			Name:   "orphan_bills",
			Status: warnWhenPositive(orphanRows),
			Count:  orphanRows,
			Detail: orphanDetail(orphans),
		})
	}

	return rec, nil
}

func sequenceCheck(state IDSequenceState) Check {
	if state.Missing {
		return Check{
			Name:   "bills_id_sequence_next",
			Status: CheckFail,
			Count:  1,
			Detail: "bills.id sequence was not found",
		}
	}
	if state.Behind {
		return Check{
			Name:   "bills_id_sequence_next",
			Status: CheckFail,
			Count:  1,
			Detail: fmt.Sprintf("next value %d is not greater than max(id) %d (sequence %s)",
				state.NextValue, state.MaxID, state.Sequence),
		}
	}
	return Check{
		Name:   "bills_id_sequence_next",
		Status: CheckPass,
		Detail: fmt.Sprintf("next value %d is greater than max(id) %d (sequence %s)",
			state.NextValue, state.MaxID, state.Sequence),
	}
}

func newReport(dryRun bool) *Report {
	return &Report{
		FormatVersion:             ReportFormatVersion,
		DryRun:                    dryRun,
		StartedAt:                 time.Now().UTC(),
		Sequences:                 make([]SequenceUpdate, 0),
		PaymentReferenceConflicts: make([]ReferenceConflict, 0),
		CoreDuplicateReferences:   make([]DuplicateReference, 0),
		OrphanBills:               make([]OrphanBill, 0),
		Warnings:                  make([]string, 0),
		Reconciliation:            ReconcileReport{Checks: make([]Check, 0)},
		Totals:                    Totals{ByStatus: make([]StatusTotal, 0)},
	}
}

func finishReport(report *Report) {
	report.FinishedAt = time.Now().UTC()
	report.DurationMS = report.FinishedAt.Sub(report.StartedAt).Milliseconds()
}

func failWhenPositive(count int64) CheckStatus {
	if count > 0 {
		return CheckFail
	}
	return CheckPass
}

func warnWhenPositive(count int64) CheckStatus {
	if count > 0 {
		return CheckWarn
	}
	return CheckPass
}

func truncate[T any](items []T, limit int) []T {
	if len(items) <= limit {
		out := make([]T, len(items))
		copy(out, items)
		return out
	}
	out := make([]T, limit)
	copy(out, items[:limit])
	return out
}

func gapDetail(prefix string, ids []int64) string {
	if len(ids) == 0 {
		return ""
	}
	const shown = 20
	return prefix + ": " + formatIDList(truncate(ids, shown))
}

func duplicateDetail(duplicates []DuplicateReference) string {
	if len(duplicates) == 0 {
		return ""
	}
	const shown = 20
	parts := make([]string, 0, min(len(duplicates), shown))
	for index, duplicate := range duplicates {
		if index >= shown {
			break
		}
		parts = append(parts, duplicate.PaymentReferenceCode+"="+formatIDList(duplicate.BillIDs))
	}
	return "duplicated codes: " + strings.Join(parts, ", ")
}

func orphanDetail(orphans []OrphanBill) string {
	if len(orphans) == 0 {
		return ""
	}
	const shown = 20
	parts := make([]string, 0, min(len(orphans), shown))
	for index, orphan := range orphans {
		if index >= shown {
			break
		}
		parts = append(parts, fmt.Sprintf("%s(%d)", orphan.ApartmentNumber, orphan.Count))
	}
	return "apartment_number not present in property: " + strings.Join(parts, ", ")
}
