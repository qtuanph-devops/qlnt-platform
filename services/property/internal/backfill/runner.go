package backfill

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// maxDetailedItems bounds how many data-quality items are kept in the report.
// The matching *Count fields always carry the full number.
const maxDetailedItems = 200

// Runner orchestrates one backfill run.
type Runner struct {
	core   *pgxpool.Pool
	target *pgxpool.Pool
	cfg    Config
	logger *slog.Logger
}

// NewRunner creates a backfill runner.
func NewRunner(core, target *pgxpool.Pool, cfg Config, logger *slog.Logger) (*Runner, error) {
	if core == nil {
		return nil, fmt.Errorf("core database pool is required")
	}
	if target == nil {
		return nil, fmt.Errorf("property database pool is required")
	}
	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("invalid backfill config: %w", err)
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Runner{core: core, target: target, cfg: cfg, logger: logger}, nil
}

// Run performs the backfill and reconciliation. It returns a report even when
// it fails so callers can print partial diagnostics; the error always takes
// precedence over the report's reconciliation status.
func (r *Runner) Run(ctx context.Context) (*Report, error) {
	report := newReport(r.cfg.DryRun)
	defer finishReport(report)

	r.logger.Info("backfill starting",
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

	coreApartments, err := LoadCoreApartments(ctx, r.core)
	if err != nil {
		return report, err
	}
	coreResidents, err := LoadCoreResidents(ctx, r.core)
	if err != nil {
		return report, err
	}
	coreApartmentResidents, err := LoadCoreApartmentResidents(ctx, r.core)
	if err != nil {
		return report, err
	}
	coreResidentNumbers, err := LoadCoreResidentApartmentNumbers(ctx, r.core)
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

	report.Counts.Apartments.Core = int64(len(coreApartments))
	report.Counts.Apartments.PropertyBefore = beforeCounts.Apartments
	report.Counts.Residents.Core = int64(len(coreResidents))
	report.Counts.Residents.PropertyBefore = beforeCounts.Residents

	report.MissingApartments = buildIDGap(missingApartmentIDs(coreApartments, targetState.Apartments))
	report.MissingResidentProjections = buildIDGap(missingResidentIDs(coreResidents, targetState.Residents))

	r.logger.Info("source data loaded",
		"core_apartments", len(coreApartments),
		"core_residents", len(coreResidents),
		"core_apartment_residents", len(coreApartmentResidents),
		"core_resident_apartment_numbers", len(coreResidentNumbers),
		"property_apartments", beforeCounts.Apartments,
		"property_residents", beforeCounts.Residents,
	)

	// Apartments.
	apartmentPlan := PlanApartments(coreApartments, targetState.Apartments)
	report.Apartments.WouldInsert = apartmentPlan.WouldInsert
	report.Apartments.WouldUpdate = apartmentPlan.WouldUpdate
	report.Apartments.Unchanged = apartmentPlan.Unchanged
	report.Apartments.Skipped = len(apartmentPlan.Conflicts)
	report.ApartmentNumberConflictCount = len(apartmentPlan.Conflicts)
	report.ApartmentNumberConflicts = truncate(apartmentPlan.Conflicts, maxDetailedItems)
	if apartmentPlan.AreaRounded > 0 {
		report.Warnings = append(report.Warnings, fmt.Sprintf(
			"%d apartment area values were rounded to property NUMERIC(10,2)", apartmentPlan.AreaRounded,
		))
	}

	if !r.cfg.DryRun {
		inserted, err := UpsertApartments(ctx, r.target, apartmentPlan.ToWrite, r.cfg.BatchSize)
		if err != nil {
			return report, err
		}
		report.Apartments.Inserted = inserted
		report.Apartments.Updated = len(apartmentPlan.ToWrite) - inserted
	}
	for _, apartment := range apartmentPlan.ToWrite {
		targetState.Apartments[apartment.ID] = apartment
	}

	// Resident projection.
	residentPlan := PlanResidents(coreResidents, targetState.Residents)
	report.Residents.WouldInsert = residentPlan.WouldInsert
	report.Residents.WouldUpdate = residentPlan.WouldUpdate
	report.Residents.Unchanged = residentPlan.Unchanged
	report.Residents.Skipped = 0
	if !r.cfg.DryRun {
		inserted, err := UpsertResidents(ctx, r.target, residentPlan.ToWrite, r.cfg.BatchSize)
		if err != nil {
			return report, err
		}
		report.Residents.Inserted = inserted
		report.Residents.Updated = len(residentPlan.ToWrite) - inserted
	}
	for _, resident := range residentPlan.ToWrite {
		targetState.Residents[resident.ID] = resident
	}

	// Membership union: handle and resolve both legacy sources.
	coreResidentSet := make(map[int64]struct{}, len(coreResidents))
	for _, resident := range coreResidents {
		coreResidentSet[resident.ID] = struct{}{}
	}

	merged, err := MergeMemberships(coreApartments, coreApartmentResidents, coreResidentNumbers)
	if err != nil {
		return report, err
	}
	// Conflicts are only meaningful for residents that exist in core. Rows for
	// unknown residents are reported as orphan memberships instead.
	merged.Conflicts = filterKnownResidentConflicts(merged.Conflicts, coreResidentSet)
	report.Merge = MergeSummary{
		ApartmentResidentRows:       merged.Stats.ApartmentResidentRows,
		ApartmentResidentDuplicates: merged.Stats.ApartmentResidentDuplicates,
		ResidentNumberRows:          merged.Stats.ResidentNumberRows,
		ResidentNumberDuplicates:    merged.Stats.ResidentNumberDuplicates,
		UniqueMemberships:           len(merged.Memberships),
		ConflictCount:               len(merged.Conflicts),
		UnknownApartmentNumberCount: len(merged.UnknownApartmentNumbers),
	}
	report.Conflicts = truncate(merged.Conflicts, maxDetailedItems)
	report.UnknownApartmentNumbers = truncate(merged.UnknownApartmentNumbers, maxDetailedItems)

	if merged.Stats.ApartmentResidentDuplicates > 0 || merged.Stats.ResidentNumberDuplicates > 0 {
		r.logger.Warn("legacy membership tables contain duplicate rows",
			"apartment_residents_duplicates", merged.Stats.ApartmentResidentDuplicates,
			"resident_apartment_numbers_duplicates", merged.Stats.ResidentNumberDuplicates,
		)
	}
	if len(merged.Conflicts) > 0 {
		r.logger.Warn("membership sources disagree; union will be applied",
			"conflicts", len(merged.Conflicts),
		)
		report.Warnings = append(report.Warnings, fmt.Sprintf(
			"%d residents have different apartment sets in apartment_residents and resident_apartment_numbers; the union is applied",
			len(merged.Conflicts),
		))
	}
	if len(merged.UnknownApartmentNumbers) > 0 {
		report.Warnings = append(report.Warnings, fmt.Sprintf(
			"%d resident_apartment_numbers rows reference apartment numbers that do not exist in core.apartments",
			len(merged.UnknownApartmentNumbers),
		))
	}

	orphanMemberships, unknownResidentIDs := collectOrphans(
		coreApartmentResidents,
		coreResidentNumbers,
		merged.OrphanApartmentRefs,
		coreResidentSet,
	)
	report.Merge.OrphanMembershipCount = len(orphanMemberships)
	report.OrphanMemberships = truncate(orphanMemberships, maxDetailedItems)
	report.UnknownResidentIDs = buildIDGap(unknownResidentIDs)
	if len(orphanMemberships) > 0 {
		report.Warnings = append(report.Warnings, fmt.Sprintf(
			"%d legacy membership rows reference a missing apartment or resident", len(orphanMemberships),
		))
	}

	writableApartmentIDs := make(map[int64]struct{}, len(coreApartments))
	for _, apartment := range coreApartments {
		if _, ok := targetState.Apartments[apartment.ID]; ok {
			writableApartmentIDs[apartment.ID] = struct{}{}
		}
	}
	occupancyPlan := PlanOccupancies(merged.Memberships, writableApartmentIDs, targetState.ActiveOccupancies)
	report.Occupancies.WouldInsert = occupancyPlan.WouldInsert
	report.Occupancies.Unchanged = occupancyPlan.AlreadyActive
	report.Occupancies.Skipped = len(occupancyPlan.Unresolved)
	report.Counts.ActiveOccupancies.Core = int64(len(merged.Memberships))
	report.Counts.ActiveOccupancies.PropertyBefore = beforeCounts.ActiveOccupancies

	if !r.cfg.DryRun {
		inserted, err := InsertActiveOccupancies(ctx, r.target, occupancyPlan.ToInsert, r.cfg.BatchSize)
		if err != nil {
			return report, err
		}
		report.Occupancies.Inserted = inserted
	}
	for _, membership := range occupancyPlan.ToInsert {
		targetState.ActiveOccupancies[MembershipKey(membership)] = struct{}{}
	}

	// Align BIGSERIAL sequences. This is a write, so dry-run only reports the
	// plan.
	for _, table := range []string{"apartments", "apartment_occupancies"} {
		update, err := SyncIDSequence(ctx, r.target, table, r.cfg.DryRun)
		if err != nil {
			return report, err
		}
		report.Sequences = append(report.Sequences, update)
		if update.Skipped {
			report.Warnings = append(report.Warnings, fmt.Sprintf(
				"sequence for %s.id was not found: %s", table, update.Detail,
			))
		}
	}

	if r.cfg.DryRun {
		report.Counts.Apartments.PropertyAfter = beforeCounts.Apartments
		report.Counts.Residents.PropertyAfter = beforeCounts.Residents
		report.Counts.ActiveOccupancies.PropertyAfter = beforeCounts.ActiveOccupancies
		report.Warnings = append(report.Warnings, "DRY_RUN=true: no rows or sequences were written")
	} else {
		afterCounts, err := CountTarget(ctx, r.target)
		if err != nil {
			return report, err
		}
		report.Counts.Apartments.PropertyAfter = afterCounts.Apartments
		report.Counts.Residents.PropertyAfter = afterCounts.Residents
		report.Counts.ActiveOccupancies.PropertyAfter = afterCounts.ActiveOccupancies
	}

	// Reconciliation: cross-database checks first, then structural checks.
	reconciliation, err := r.reconcile(
		ctx,
		coreApartments,
		coreResidents,
		merged,
		targetState,
		apartmentPlan.Conflicts,
		unknownResidentIDs,
		orphanMemberships,
	)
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

	r.logger.Info("backfill finished",
		"dry_run", r.cfg.DryRun,
		"apartments_inserted", report.Apartments.Inserted,
		"apartments_updated", report.Apartments.Updated,
		"residents_inserted", report.Residents.Inserted,
		"residents_updated", report.Residents.Updated,
		"occupancies_inserted", report.Occupancies.Inserted,
		"reconcile_failed", report.Reconciliation.Failed,
	)

	return report, nil
}

func (r *Runner) reconcile(
	ctx context.Context,
	coreApartments []ApartmentRow,
	coreResidents []ResidentRow,
	merged MergeResult,
	targetState TargetState,
	apartmentConflicts []ApartmentNumberConflict,
	unknownResidentIDs []int64,
	orphanMemberships []OrphanMembership,
) (ReconcileReport, error) {
	rec := ReconcileReport{Checks: make([]Check, 0)}

	missingApartments := missingApartmentIDs(coreApartments, targetState.Apartments)
	rec.Add(Check{
		Name:   "apartments_missing_in_property",
		Status: failWhenPositive(int64(len(missingApartments))),
		Count:  int64(len(missingApartments)),
		Detail: gapDetail("core apartment IDs not present in property", missingApartments),
	})

	missingResidents := missingResidentIDs(coreResidents, targetState.Residents)
	rec.Add(Check{
		Name:   "resident_projections_missing",
		Status: failWhenPositive(int64(len(missingResidents))),
		Count:  int64(len(missingResidents)),
		Detail: gapDetail("core resident IDs without a resident_projection row", missingResidents),
	})

	missingOccupancies := make([]Membership, 0)
	for _, membership := range merged.Memberships {
		key := MembershipKey(membership)
		if _, ok := targetState.ActiveOccupancies[key]; !ok {
			missingOccupancies = append(missingOccupancies, membership)
		}
	}
	rec.Add(Check{
		Name:   "occupancies_missing_for_core_memberships",
		Status: failWhenPositive(int64(len(missingOccupancies))),
		Count:  int64(len(missingOccupancies)),
		Detail: occupancyGapDetail(missingOccupancies),
	})

	rec.Add(Check{
		Name:   "apartment_number_conflicts",
		Status: failWhenPositive(int64(len(apartmentConflicts))),
		Count:  int64(len(apartmentConflicts)),
		Detail: "apartments skipped because the number already belongs to another property id",
	})
	rec.Add(Check{
		Name:   "unknown_apartment_numbers",
		Status: warnWhenPositive(int64(len(merged.UnknownApartmentNumbers))),
		Count:  int64(len(merged.UnknownApartmentNumbers)),
		Detail: "resident_apartment_numbers values not present in core.apartments",
	})
	rec.Add(Check{
		Name:   "orphan_memberships",
		Status: warnWhenPositive(int64(len(orphanMemberships))),
		Count:  int64(len(orphanMemberships)),
		Detail: "legacy membership rows referencing a missing apartment or resident",
	})
	rec.Add(Check{
		Name:   "unknown_resident_ids",
		Status: warnWhenPositive(int64(len(unknownResidentIDs))),
		Count:  int64(len(unknownResidentIDs)),
		Detail: "memberships referencing resident IDs that do not exist in core.residents",
	})

	structural, err := RunStructuralChecks(ctx, r.target)
	if err != nil {
		return ReconcileReport{}, err
	}
	for _, check := range structural {
		rec.Add(check)
	}

	return rec, nil
}

func newReport(dryRun bool) *Report {
	return &Report{
		FormatVersion:              ReportFormatVersion,
		DryRun:                     dryRun,
		StartedAt:                  time.Now().UTC(),
		Sequences:                  make([]SequenceUpdate, 0),
		ApartmentNumberConflicts:   make([]ApartmentNumberConflict, 0),
		Conflicts:                  make([]MergeConflict, 0),
		UnknownApartmentNumbers:    make([]UnknownApartmentNumber, 0),
		OrphanMemberships:          make([]OrphanMembership, 0),
		MissingResidentProjections: IDGap{IDs: make([]int64, 0)},
		MissingApartments:          IDGap{IDs: make([]int64, 0)},
		UnknownResidentIDs:         IDGap{IDs: make([]int64, 0)},
		Warnings:                   make([]string, 0),
		Reconciliation:             ReconcileReport{Checks: make([]Check, 0)},
	}
}

func finishReport(report *Report) {
	report.FinishedAt = time.Now().UTC()
	report.DurationMS = report.FinishedAt.Sub(report.StartedAt).Milliseconds()
}

func missingApartmentIDs(core []ApartmentRow, target map[int64]ApartmentRow) []int64 {
	missing := make([]int64, 0)
	for _, apartment := range core {
		if _, ok := target[apartment.ID]; !ok {
			missing = append(missing, apartment.ID)
		}
	}
	sort.Slice(missing, func(i, j int) bool { return missing[i] < missing[j] })
	return missing
}

func missingResidentIDs(core []ResidentRow, target map[int64]ResidentRow) []int64 {
	missing := make([]int64, 0)
	for _, resident := range core {
		if _, ok := target[resident.ID]; !ok {
			missing = append(missing, resident.ID)
		}
	}
	sort.Slice(missing, func(i, j int) bool { return missing[i] < missing[j] })
	return missing
}

func filterKnownResidentConflicts(conflicts []MergeConflict, coreResidentIDs map[int64]struct{}) []MergeConflict {
	filtered := make([]MergeConflict, 0, len(conflicts))
	for _, conflict := range conflicts {
		if _, ok := coreResidentIDs[conflict.ResidentID]; ok {
			filtered = append(filtered, conflict)
		}
	}
	return filtered
}

func collectOrphans(
	apartmentResidents []SourceMembership,
	residentNumbers []NumberMembership,
	orphanApartmentRefs []SourceMembership,
	coreResidentIDs map[int64]struct{},
) ([]OrphanMembership, []int64) {
	orphans := make([]OrphanMembership, 0)
	seen := make(map[string]struct{})
	unknownResidents := make(map[int64]struct{})

	add := func(orphan OrphanMembership, dedupeKey string) {
		if _, ok := seen[dedupeKey]; ok {
			return
		}
		seen[dedupeKey] = struct{}{}
		orphans = append(orphans, orphan)
		if _, ok := coreResidentIDs[orphan.ResidentID]; !ok {
			unknownResidents[orphan.ResidentID] = struct{}{}
		}
	}

	for _, ref := range orphanApartmentRefs {
		apartmentID := ref.ApartmentID
		add(OrphanMembership{
			Source:      "apartment_residents",
			ApartmentID: &apartmentID,
			ResidentID:  ref.ResidentID,
			Reason:      "apartment not found in core.apartments",
		}, "missing_apartment|"+strconv.FormatInt(ref.ApartmentID, 10)+"|"+strconv.FormatInt(ref.ResidentID, 10))
	}
	for _, row := range apartmentResidents {
		if _, ok := coreResidentIDs[row.ResidentID]; ok {
			continue
		}
		apartmentID := row.ApartmentID
		add(OrphanMembership{
			Source:      "apartment_residents",
			ApartmentID: &apartmentID,
			ResidentID:  row.ResidentID,
			Reason:      "resident not found in core.residents",
		}, "missing_resident|apartment_residents|"+strconv.FormatInt(row.ApartmentID, 10)+"|"+strconv.FormatInt(row.ResidentID, 10))
	}
	for _, row := range residentNumbers {
		if _, ok := coreResidentIDs[row.ResidentID]; ok {
			continue
		}
		add(OrphanMembership{
			Source:          "resident_apartment_numbers",
			ApartmentNumber: row.ApartmentNumber,
			ResidentID:      row.ResidentID,
			Reason:          "resident not found in core.residents",
		}, "missing_resident|resident_apartment_numbers|"+row.ApartmentNumber+"|"+strconv.FormatInt(row.ResidentID, 10))
	}

	sort.Slice(orphans, func(i, j int) bool {
		if orphans[i].ResidentID != orphans[j].ResidentID {
			return orphans[i].ResidentID < orphans[j].ResidentID
		}
		if orphans[i].Source != orphans[j].Source {
			return orphans[i].Source < orphans[j].Source
		}
		if orphans[i].ApartmentID == nil || orphans[j].ApartmentID == nil {
			return orphans[i].ApartmentNumber < orphans[j].ApartmentNumber
		}
		return *orphans[i].ApartmentID < *orphans[j].ApartmentID
	})

	unknownIDs := make([]int64, 0, len(unknownResidents))
	for residentID := range unknownResidents {
		unknownIDs = append(unknownIDs, residentID)
	}
	sort.Slice(unknownIDs, func(i, j int) bool { return unknownIDs[i] < unknownIDs[j] })
	return orphans, unknownIDs
}

func buildIDGap(ids []int64) IDGap {
	truncated := truncate(ids, maxDetailedItems)
	return IDGap{
		Count:     len(ids),
		IDs:       truncated,
		Truncated: len(ids) > maxDetailedItems,
	}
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

func occupancyGapDetail(memberships []Membership) string {
	if len(memberships) == 0 {
		return ""
	}
	const shown = 20
	parts := make([]string, 0, min(len(memberships), shown))
	for index, membership := range memberships {
		if index >= shown {
			break
		}
		parts = append(parts, strconv.FormatInt(membership.ApartmentID, 10)+":"+strconv.FormatInt(membership.ResidentID, 10))
	}
	return "missing apartment:resident pairs: [" + strings.Join(parts, ",") + "]"
}
