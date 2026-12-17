package backfill

import (
	"fmt"
	"sort"
	"time"

	"github.com/shopspring/decimal"
)

// numericMaxMagnitude is the largest absolute value NUMERIC(14,2) can store.
var numericMaxMagnitude = decimal.New(1, 12)

// BillPlan is the diff between core bills and the billing table.
type BillPlan struct {
	ToWrite       []BillRow
	WouldInsert   int
	WouldUpdate   int
	Unchanged     int
	Skipped       int
	Conflicts     []ReferenceConflict
	AmountRounded int
	RowsExamined  int
}

// FeeUnitPlan is the diff between the core singleton fee unit and billing.
type FeeUnitPlan struct {
	Row         *FeeUnitRow
	ToWrite     bool
	WouldInsert int
	WouldUpdate int
	Unchanged   int
}

// PlanBills computes the upsert set by primary key.
//
// A core bill whose payment_reference_code is already used by a different
// target ID is skipped and reported as a conflict: the job never deletes the
// existing row and never creates a duplicate reference on purpose. When the
// target has the same ID, differing data is an update, not a conflict.
func PlanBills(core []BillRow, target map[int64]BillRow) (BillPlan, error) {
	plan := BillPlan{
		ToWrite:      make([]BillRow, 0),
		Conflicts:    make([]ReferenceConflict, 0),
		RowsExamined: len(core),
	}

	targetReferences := make(map[string][]int64)
	targetIDs := make([]int64, 0, len(target))
	for id := range target {
		targetIDs = append(targetIDs, id)
	}
	sort.Slice(targetIDs, func(i, j int) bool { return targetIDs[i] < targetIDs[j] })
	for _, id := range targetIDs {
		reference := normalizeReference(target[id].PaymentReferenceCode)
		if reference == nil {
			continue
		}
		targetReferences[*reference] = append(targetReferences[*reference], id)
	}

	rows := make([]BillRow, len(core))
	copy(rows, core)
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })

	for _, raw := range rows {
		row, rounded, err := normalizeBill(raw)
		if err != nil {
			return BillPlan{}, err
		}
		if rounded {
			plan.AmountRounded++
		}

		if row.PaymentReferenceCode != nil {
			otherIDs := make([]int64, 0)
			for _, targetID := range targetReferences[*row.PaymentReferenceCode] {
				if targetID != row.ID {
					otherIDs = append(otherIDs, targetID)
				}
			}
			if len(otherIDs) > 0 {
				plan.Conflicts = append(plan.Conflicts, ReferenceConflict{
					CoreID:               row.ID,
					PaymentReferenceCode: *row.PaymentReferenceCode,
					TargetIDs:            otherIDs,
					Reason:               "payment_reference_code already belongs to a different target bill id; row skipped",
				})
				plan.Skipped++
				continue
			}
		}

		existing, exists := target[row.ID]
		if !exists {
			plan.ToWrite = append(plan.ToWrite, row)
			plan.WouldInsert++
			continue
		}
		if billEqual(row, existing) {
			plan.Unchanged++
			continue
		}
		plan.ToWrite = append(plan.ToWrite, row)
		plan.WouldUpdate++
	}

	return plan, nil
}

// PlanFeeUnit computes the singleton upsert. A missing core row means "nothing
// to copy": the migration seed in the target is left untouched.
func PlanFeeUnit(core *FeeUnitRow, target *FeeUnitRow) FeeUnitPlan {
	plan := FeeUnitPlan{}
	if core == nil {
		return plan
	}
	row := *core
	plan.Row = &row
	if target == nil {
		plan.ToWrite = true
		plan.WouldInsert = 1
		return plan
	}
	if feeUnitEqual(row, *target) {
		plan.Unchanged = 1
		return plan
	}
	plan.ToWrite = true
	plan.WouldUpdate = 1
	return plan
}

// FindDuplicateCoreReferences reports reference codes shared by several core
// bills. Both rows are copied (the job does not silently drop data); the
// duplicate is surfaced as a warning and reconciliation fails on the target.
func FindDuplicateCoreReferences(bills []BillRow) []DuplicateReference {
	byReference := make(map[string][]int64)
	for _, bill := range bills {
		reference := normalizeReference(bill.PaymentReferenceCode)
		if reference == nil {
			continue
		}
		byReference[*reference] = append(byReference[*reference], bill.ID)
	}

	duplicates := make([]DuplicateReference, 0)
	for code, ids := range byReference {
		if len(ids) < 2 {
			continue
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		duplicates = append(duplicates, DuplicateReference{PaymentReferenceCode: code, BillIDs: ids})
	}
	sort.Slice(duplicates, func(i, j int) bool {
		return duplicates[i].PaymentReferenceCode < duplicates[j].PaymentReferenceCode
	})
	return duplicates
}

func normalizeBill(row BillRow) (BillRow, bool, error) {
	if row.Amount.Abs().GreaterThanOrEqual(numericMaxMagnitude) {
		return BillRow{}, false, fmt.Errorf(
			"core bill %d amount %s does not fit NUMERIC(14,2)",
			row.ID, row.Amount.String(),
		)
	}

	roundedAmount := row.Amount.Round(2)
	rounded := !roundedAmount.Equal(row.Amount)
	row.Amount = roundedAmount
	row.PaymentReferenceCode = normalizeReference(row.PaymentReferenceCode)
	row.CreatedAt = row.CreatedAt.UTC()
	if row.LastCheckTime != nil {
		value := row.LastCheckTime.UTC()
		row.LastCheckTime = &value
	}
	if row.DueDate != nil {
		year, month, day := row.DueDate.Date()
		value := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
		row.DueDate = &value
	}
	return row, rounded, nil
}

func normalizeReference(value *string) *string {
	if value == nil || *value == "" {
		return nil
	}
	return value
}

func billEqual(left, right BillRow) bool {
	return left.ApartmentNumber == right.ApartmentNumber &&
		left.BillType == right.BillType &&
		left.Amount.Round(2).Equal(right.Amount.Round(2)) &&
		dateEqual(left.DueDate, right.DueDate) &&
		stringPointerEqual(left.Description, right.Description) &&
		left.Status == right.Status &&
		left.CreatedAt.Equal(right.CreatedAt) &&
		stringPointerEqual(left.QRCodeURL, right.QRCodeURL) &&
		stringPointerEqual(left.TransactionID, right.TransactionID) &&
		timePointerEqual(left.LastCheckTime, right.LastCheckTime) &&
		stringPointerEqual(left.PaymentError, right.PaymentError) &&
		stringPointerEqual(
			normalizeReference(left.PaymentReferenceCode),
			normalizeReference(right.PaymentReferenceCode),
		) &&
		int64PointerEqual(left.InvoiceID, right.InvoiceID)
}

func feeUnitEqual(left, right FeeUnitRow) bool {
	return left.ID == right.ID &&
		left.ApartmentPricePerM2 == right.ApartmentPricePerM2 &&
		left.ServiceFeePerM2 == right.ServiceFeePerM2 &&
		left.MotorbikeParkingFeeByMonth == right.MotorbikeParkingFeeByMonth &&
		left.MotorbikeParkingFeeByHour == right.MotorbikeParkingFeeByHour &&
		left.CarParkingFeeByMonth == right.CarParkingFeeByMonth &&
		left.CarParkingFeeByHour == right.CarParkingFeeByHour &&
		left.WaterFeePerM3 == right.WaterFeePerM3 &&
		left.ElectricityFeePerKWh == right.ElectricityFeePerKWh
}

func stringPointerEqual(left, right *string) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

func int64PointerEqual(left, right *int64) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

func timePointerEqual(left, right *time.Time) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return left.Equal(*right)
}

func dateEqual(left, right *time.Time) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	leftYear, leftMonth, leftDay := left.Date()
	rightYear, rightMonth, rightDay := right.Date()
	return leftYear == rightYear && leftMonth == rightMonth && leftDay == rightDay
}
