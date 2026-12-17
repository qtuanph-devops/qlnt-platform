package backfill

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func stringPtr(value string) *string { return &value }
func timePtr(value time.Time) *time.Time {
	return &value
}

func mustDecimal(t *testing.T, value string) decimal.Decimal {
	t.Helper()
	parsed, err := decimal.NewFromString(value)
	if err != nil {
		t.Fatalf("decimal.NewFromString(%q): %v", value, err)
	}
	return parsed
}

func testBill(id int64, reference string) BillRow {
	return BillRow{
		ID:                   id,
		ApartmentNumber:      "A0001",
		BillType:             "FIXED_COST",
		Amount:               decimal.NewFromInt(1000),
		DueDate:              timePtr(time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)),
		Description:          stringPtr("test bill"),
		Status:               "UNPAID",
		CreatedAt:            time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC),
		QRCodeURL:            stringPtr("https://qr.example/"),
		PaymentReferenceCode: stringPtr(reference),
	}
}

func TestPlanBillsInsertUpdateUnchanged(t *testing.T) {
	unchanged := testBill(1, "RF1")
	changed := testBill(2, "RF2")
	changed.Description = stringPtr("old target description")

	target := map[int64]BillRow{
		1: unchanged,
		2: changed,
		5: testBill(5, "RF5"),
	}
	core := []BillRow{
		testBill(1, "RF1"),
		testBill(2, "RF2"),
		testBill(3, "RF3"),
	}

	plan, err := PlanBills(core, target)
	if err != nil {
		t.Fatalf("PlanBills() error = %v", err)
	}
	if plan.WouldInsert != 1 {
		t.Errorf("WouldInsert = %d, want 1", plan.WouldInsert)
	}
	if plan.WouldUpdate != 1 {
		t.Errorf("WouldUpdate = %d, want 1", plan.WouldUpdate)
	}
	if plan.Unchanged != 1 {
		t.Errorf("Unchanged = %d, want 1", plan.Unchanged)
	}
	if plan.Skipped != 0 || len(plan.Conflicts) != 0 {
		t.Errorf("Skipped = %d conflicts = %#v, want none", plan.Skipped, plan.Conflicts)
	}
	if len(plan.ToWrite) != 2 {
		t.Errorf("ToWrite = %#v, want 2 rows", plan.ToWrite)
	}
}

func TestPlanBillsIsIdempotent(t *testing.T) {
	firstRow := testBill(1, "RF1")
	firstRow.Amount = mustDecimal(t, "123456.505")
	secondRow := testBill(2, "RF2")
	secondRow.DueDate = nil
	core := []BillRow{firstRow, secondRow}

	target := map[int64]BillRow{}
	first, err := PlanBills(core, target)
	if err != nil {
		t.Fatalf("first PlanBills() error = %v", err)
	}
	if first.WouldInsert != 2 {
		t.Fatalf("first WouldInsert = %d, want 2", first.WouldInsert)
	}
	for _, row := range first.ToWrite {
		target[row.ID] = row
	}

	second, err := PlanBills(core, target)
	if err != nil {
		t.Fatalf("second PlanBills() error = %v", err)
	}
	if second.WouldInsert != 0 || second.WouldUpdate != 0 || second.Unchanged != 2 {
		t.Errorf("second plan = insert %d update %d unchanged %d, want 0/0/2",
			second.WouldInsert, second.WouldUpdate, second.Unchanged)
	}
	if target[1].Amount.String() != "123456.51" {
		t.Errorf("rounded amount = %s, want 123456.51", target[1].Amount.String())
	}
}

func TestPlanBillsReferenceConflictSkipsRow(t *testing.T) {
	target := map[int64]BillRow{
		10: testBill(10, "RF-SHARED"),
	}
	core := []BillRow{
		testBill(1, "RF-SHARED"),
		testBill(2, "RF-UNIQUE"),
	}

	plan, err := PlanBills(core, target)
	if err != nil {
		t.Fatalf("PlanBills() error = %v", err)
	}
	if plan.Skipped != 1 {
		t.Errorf("Skipped = %d, want 1", plan.Skipped)
	}
	if len(plan.Conflicts) != 1 {
		t.Fatalf("Conflicts = %#v, want 1", plan.Conflicts)
	}
	conflict := plan.Conflicts[0]
	if conflict.CoreID != 1 || conflict.PaymentReferenceCode != "RF-SHARED" {
		t.Errorf("conflict = %#v, want core 1 RF-SHARED", conflict)
	}
	if !reflect.DeepEqual(conflict.TargetIDs, []int64{10}) {
		t.Errorf("TargetIDs = %#v, want [10]", conflict.TargetIDs)
	}
	if plan.WouldInsert != 1 || len(plan.ToWrite) != 1 || plan.ToWrite[0].ID != 2 {
		t.Errorf("plan = %#v, want only bill 2 to be inserted", plan)
	}
	if _, ok := target[10]; !ok {
		t.Error("target row 10 was removed; conflicts must never delete rows")
	}
}

func TestPlanBillsSameIDWithSameReferenceIsNotConflict(t *testing.T) {
	target := map[int64]BillRow{
		1: testBill(1, "RF1"),
	}
	core := []BillRow{testBill(1, "RF1")}

	plan, err := PlanBills(core, target)
	if err != nil {
		t.Fatalf("PlanBills() error = %v", err)
	}
	if plan.Skipped != 0 || len(plan.Conflicts) != 0 {
		t.Errorf("Skipped = %d conflicts = %#v, want none", plan.Skipped, plan.Conflicts)
	}
	if plan.Unchanged != 1 {
		t.Errorf("Unchanged = %d, want 1", plan.Unchanged)
	}
}

func TestPlanBillsCopiesDuplicateCoreReferences(t *testing.T) {
	core := []BillRow{
		testBill(1, "RF-DUP"),
		testBill(2, "RF-DUP"),
	}
	plan, err := PlanBills(core, map[int64]BillRow{})
	if err != nil {
		t.Fatalf("PlanBills() error = %v", err)
	}
	if plan.WouldInsert != 2 {
		t.Errorf("WouldInsert = %d, want 2 (source duplicates are copied and reported)", plan.WouldInsert)
	}

	duplicates := FindDuplicateCoreReferences(core)
	if len(duplicates) != 1 {
		t.Fatalf("FindDuplicateCoreReferences() = %#v, want 1", duplicates)
	}
	if !reflect.DeepEqual(duplicates[0].BillIDs, []int64{1, 2}) {
		t.Errorf("BillIDs = %#v, want [1 2]", duplicates[0].BillIDs)
	}
}

func TestPlanBillsRejectsAmountOutsideNumericPrecision(t *testing.T) {
	row := testBill(1, "RF1")
	row.Amount = mustDecimal(t, "1000000000000")
	if _, err := PlanBills([]BillRow{row}, map[int64]BillRow{}); err == nil {
		t.Fatal("PlanBills() error = nil, want NUMERIC(14,2) overflow error")
	}
}

func TestPlanFeeUnit(t *testing.T) {
	core := FeeUnitRow{ID: 1, ApartmentPricePerM2: 300000, ServiceFeePerM2: 15000}
	same := core
	changed := core
	changed.ServiceFeePerM2 = 20000

	if plan := PlanFeeUnit(nil, nil); plan.ToWrite || plan.WouldInsert != 0 || plan.WouldUpdate != 0 {
		t.Errorf("nil core plan = %#v, want no write", plan)
	}
	if plan := PlanFeeUnit(&core, nil); !plan.ToWrite || plan.WouldInsert != 1 {
		t.Errorf("missing target plan = %#v, want insert", plan)
	}
	if plan := PlanFeeUnit(&core, &same); plan.ToWrite || plan.Unchanged != 1 {
		t.Errorf("equal plan = %#v, want unchanged", plan)
	}
	if plan := PlanFeeUnit(&core, &changed); !plan.ToWrite || plan.WouldUpdate != 1 {
		t.Errorf("changed plan = %#v, want update", plan)
	}
}

func TestBillEqualHandlesTimezoneAndDateOnly(t *testing.T) {
	utc := testBill(1, "RF1")
	offset := testBill(1, "RF1")
	offset.CreatedAt = utc.CreatedAt.In(time.FixedZone("ICT", 7*60*60))
	offset.DueDate = timePtr(time.Date(2026, 12, 10, 0, 0, 0, 0, time.FixedZone("ICT", 7*60*60)))

	if !billEqual(utc, offset) {
		t.Error("billEqual() = false for the same instant/wall date in different timezones")
	}

	changed := utc
	changed.Amount = utc.Amount.Add(decimal.NewFromInt(1))
	if billEqual(utc, changed) {
		t.Error("billEqual() = true for different amounts")
	}
}

func TestSequenceCheck(t *testing.T) {
	ahead := sequenceCheck(IDSequenceState{Sequence: "bills_id_seq", MaxID: 6, LastValue: 6, IsCalled: true, NextValue: 7})
	if ahead.Status != CheckPass {
		t.Errorf("ahead status = %s, want PASS", ahead.Status)
	}
	behind := sequenceCheck(IDSequenceState{Sequence: "bills_id_seq", MaxID: 6, LastValue: 6, IsCalled: false, NextValue: 6, Behind: true})
	if behind.Status != CheckFail {
		t.Errorf("behind status = %s, want FAIL", behind.Status)
	}
	missing := sequenceCheck(IDSequenceState{Missing: true})
	if missing.Status != CheckFail {
		t.Errorf("missing status = %s, want FAIL", missing.Status)
	}
}

func TestRenderJSONIsParseable(t *testing.T) {
	report := newReport(true)
	report.Counts.Bills = EntityCounts{Core: 6, TargetBefore: 0, TargetAfter: 0}
	report.Bills.WouldInsert = 6
	report.PaymentReferenceConflicts = append(report.PaymentReferenceConflicts, ReferenceConflict{
		CoreID:               1,
		PaymentReferenceCode: "RF1",
		TargetIDs:            []int64{10},
	})
	finishReport(report)

	var buffer bytes.Buffer
	if err := RenderJSON(&buffer, report); err != nil {
		t.Fatalf("RenderJSON() error = %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(buffer.Bytes(), &decoded); err != nil {
		t.Fatalf("report is not valid JSON: %v\n%s", err, buffer.String())
	}
	if decoded["dryRun"] != true {
		t.Errorf("dryRun = %#v, want true", decoded["dryRun"])
	}
	bills, ok := decoded["bills"].(map[string]any)
	if !ok {
		t.Fatalf("bills = %#v, want object", decoded["bills"])
	}
	if bills["wouldInsert"] != float64(6) {
		t.Errorf("bills.wouldInsert = %#v, want 6", bills["wouldInsert"])
	}
}

func TestRenderTextIncludesWouldAndReconciliation(t *testing.T) {
	report := newReport(true)
	report.Bills.WouldInsert = 6
	report.FeeUnit.WouldInsert = 1
	finishReport(report)
	report.Reconciliation.Add(Check{Name: "bills_total", Status: CheckInfo, Count: 0})

	var buffer bytes.Buffer
	if err := RenderText(&buffer, report); err != nil {
		t.Fatalf("RenderText() error = %v", err)
	}
	text := buffer.String()
	for _, want := range []string{"would_insert=6", "mode: DRY RUN", "reconciliation: PASS", "bills_total"} {
		if !strings.Contains(text, want) {
			t.Errorf("text report missing %q\n%s", want, text)
		}
	}
}
