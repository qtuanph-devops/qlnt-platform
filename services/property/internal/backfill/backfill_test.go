package backfill

import (
	"reflect"
	"testing"
)

func stringPtr(value string) *string    { return &value }
func int32Ptr(value int32) *int32       { return &value }
func int64Ptr(value int64) *int64       { return &value }
func float64Ptr(value float64) *float64 { return &value }

func testApartments() []ApartmentRow {
	return []ApartmentRow{
		{ID: 1, ApartmentNumber: "A0001", RoomNumber: "101", Floor: int32Ptr(1), Area: float64Ptr(20), Status: stringPtr("VACANT"), Type: stringPtr("KIOT")},
		{ID: 2, ApartmentNumber: "A0002", RoomNumber: "102", Floor: int32Ptr(1), Area: float64Ptr(25.5), Status: stringPtr("RENT"), Type: stringPtr("KIOT")},
		{ID: 3, ApartmentNumber: "A0003", RoomNumber: "201", Floor: int32Ptr(2), Area: float64Ptr(45), Status: stringPtr("OCCUPIED"), Type: stringPtr("STANDARD")},
	}
}

func TestMergeMembershipsUnionsAndDeduplicates(t *testing.T) {
	result, err := MergeMemberships(
		testApartments(),
		[]SourceMembership{
			{ApartmentID: 1, ResidentID: 101},
			{ApartmentID: 1, ResidentID: 101},
			{ApartmentID: 2, ResidentID: 102},
			{ApartmentID: 3, ResidentID: 102},
		},
		[]NumberMembership{
			{ResidentID: 101, ApartmentNumber: "A0001"},
			{ResidentID: 102, ApartmentNumber: "A0002"},
			{ResidentID: 102, ApartmentNumber: "A0003"},
		},
	)
	if err != nil {
		t.Fatalf("MergeMemberships() error = %v", err)
	}

	wantMemberships := []Membership{
		{ApartmentID: 1, ResidentID: 101},
		{ApartmentID: 2, ResidentID: 102},
		{ApartmentID: 3, ResidentID: 102},
	}
	if !reflect.DeepEqual(result.Memberships, wantMemberships) {
		t.Errorf("Memberships = %#v, want %#v", result.Memberships, wantMemberships)
	}
	if result.Stats.ApartmentResidentRows != 4 {
		t.Errorf("ApartmentResidentRows = %d, want 4", result.Stats.ApartmentResidentRows)
	}
	if result.Stats.ApartmentResidentDuplicates != 1 {
		t.Errorf("ApartmentResidentDuplicates = %d, want 1", result.Stats.ApartmentResidentDuplicates)
	}
	if result.Stats.ResidentNumberRows != 3 {
		t.Errorf("ResidentNumberRows = %d, want 3", result.Stats.ResidentNumberRows)
	}
	if len(result.Conflicts) != 0 {
		t.Errorf("Conflicts = %#v, want none", result.Conflicts)
	}
}

func TestMergeMembershipsReportsSymmetricDifference(t *testing.T) {
	apartments := []ApartmentRow{
		{ID: 1, ApartmentNumber: "A0001"},
		{ID: 2, ApartmentNumber: "A0002"},
		{ID: 3, ApartmentNumber: "A0003"},
	}
	result, err := MergeMemberships(
		apartments,
		[]SourceMembership{
			{ApartmentID: 1, ResidentID: 5},
			{ApartmentID: 2, ResidentID: 5},
		},
		[]NumberMembership{
			{ResidentID: 5, ApartmentNumber: "A0002"},
			{ResidentID: 5, ApartmentNumber: "A0003"},
		},
	)
	if err != nil {
		t.Fatalf("MergeMemberships() error = %v", err)
	}

	if len(result.Conflicts) != 1 {
		t.Fatalf("Conflicts = %#v, want 1", result.Conflicts)
	}
	conflict := result.Conflicts[0]
	if conflict.ResidentID != 5 {
		t.Errorf("ResidentID = %d, want 5", conflict.ResidentID)
	}
	if !reflect.DeepEqual(conflict.ApartmentResidentIDs, []int64{1}) {
		t.Errorf("ApartmentResidentIDs = %#v, want [1]", conflict.ApartmentResidentIDs)
	}
	if !reflect.DeepEqual(conflict.ResidentNumberIDs, []int64{3}) {
		t.Errorf("ResidentNumberIDs = %#v, want [3]", conflict.ResidentNumberIDs)
	}
	if len(result.Memberships) != 3 {
		t.Errorf("Memberships = %#v, want the union of 3", result.Memberships)
	}
}

func TestMergeMembershipsUnknownNumberAndDuplicate(t *testing.T) {
	result, err := MergeMemberships(
		testApartments(),
		nil,
		[]NumberMembership{
			{ResidentID: 7, ApartmentNumber: "Z999"},
			{ResidentID: 7, ApartmentNumber: "Z999"},
		},
	)
	if err != nil {
		t.Fatalf("MergeMemberships() error = %v", err)
	}

	wantUnknown := []UnknownApartmentNumber{{ResidentID: 7, ApartmentNumber: "Z999"}}
	if !reflect.DeepEqual(result.UnknownApartmentNumbers, wantUnknown) {
		t.Errorf("UnknownApartmentNumbers = %#v, want %#v", result.UnknownApartmentNumbers, wantUnknown)
	}
	if len(result.Memberships) != 0 {
		t.Errorf("Memberships = %#v, want none", result.Memberships)
	}
	if result.Stats.ResidentNumberDuplicates != 1 {
		t.Errorf("ResidentNumberDuplicates = %d, want 1", result.Stats.ResidentNumberDuplicates)
	}
}

func TestMergeMembershipsOrphanApartmentReference(t *testing.T) {
	result, err := MergeMemberships(
		testApartments(),
		[]SourceMembership{
			{ApartmentID: 99, ResidentID: 7},
			{ApartmentID: 99, ResidentID: 7},
		},
		nil,
	)
	if err != nil {
		t.Fatalf("MergeMemberships() error = %v", err)
	}

	want := []SourceMembership{{ApartmentID: 99, ResidentID: 7}}
	if !reflect.DeepEqual(result.OrphanApartmentRefs, want) {
		t.Errorf("OrphanApartmentRefs = %#v, want %#v", result.OrphanApartmentRefs, want)
	}
	if len(result.Memberships) != 0 {
		t.Errorf("Memberships = %#v, want none", result.Memberships)
	}
}

func TestMergeMembershipsRejectsDuplicateApartmentNumbers(t *testing.T) {
	apartments := []ApartmentRow{
		{ID: 1, ApartmentNumber: "A0001"},
		{ID: 2, ApartmentNumber: "A0001"},
	}
	if _, err := MergeMemberships(apartments, nil, nil); err == nil {
		t.Fatal("MergeMemberships() error = nil, want duplicate apartment_number error")
	}
}

func TestPlanApartmentsInsertUpdateUnchangedAndConflict(t *testing.T) {
	target := map[int64]ApartmentRow{
		1: {ID: 1, ApartmentNumber: "A0001", RoomNumber: "101", Floor: int32Ptr(1), Area: float64Ptr(20), Status: stringPtr("VACANT"), Type: stringPtr("KIOT")},
		2: {ID: 2, ApartmentNumber: "A0002", RoomNumber: "102", Floor: int32Ptr(1), Area: float64Ptr(25.5), Status: stringPtr("RENT"), Type: stringPtr("KIOT")},
		5: {ID: 5, ApartmentNumber: "A0005", RoomNumber: "1501", Floor: int32Ptr(15), Area: float64Ptr(120), Status: stringPtr("VACANT"), Type: stringPtr("PENHOUSE")},
	}
	core := []ApartmentRow{
		{ID: 1, ApartmentNumber: "A0001", RoomNumber: "101", Floor: int32Ptr(1), Area: float64Ptr(20), Status: stringPtr("VACANT"), Type: stringPtr("KIOT")},
		{ID: 2, ApartmentNumber: "A0002", RoomNumber: "103", Floor: int32Ptr(1), Area: float64Ptr(25.5), Status: stringPtr("RENT"), Type: stringPtr("KIOT")},
		{ID: 3, ApartmentNumber: "A0003", RoomNumber: "201", Floor: int32Ptr(2), Area: float64Ptr(45), Status: stringPtr("OCCUPIED"), Type: stringPtr("STANDARD")},
		{ID: 4, ApartmentNumber: "A0005", RoomNumber: "1601", Floor: int32Ptr(16), Area: float64Ptr(130), Status: stringPtr("VACANT"), Type: stringPtr("PENHOUSE")},
	}

	plan := PlanApartments(core, target)

	if plan.WouldInsert != 1 {
		t.Errorf("WouldInsert = %d, want 1", plan.WouldInsert)
	}
	if plan.WouldUpdate != 1 {
		t.Errorf("WouldUpdate = %d, want 1", plan.WouldUpdate)
	}
	if plan.Unchanged != 1 {
		t.Errorf("Unchanged = %d, want 1", plan.Unchanged)
	}
	if len(plan.Conflicts) != 1 {
		t.Fatalf("Conflicts = %#v, want 1", plan.Conflicts)
	}
	if plan.Conflicts[0].CoreID != 4 || plan.Conflicts[0].PropertyID != 5 {
		t.Errorf("Conflict = %#v, want core id 4 vs property id 5", plan.Conflicts[0])
	}
	if len(plan.ToWrite) != 2 {
		t.Errorf("ToWrite = %#v, want 2 rows", plan.ToWrite)
	}
}

func TestPlanApartmentsIsIdempotent(t *testing.T) {
	target := map[int64]ApartmentRow{}
	core := []ApartmentRow{
		{ID: 1, ApartmentNumber: "A0001", RoomNumber: "101", Area: float64Ptr(20.005), Status: stringPtr("VACANT")},
		{ID: 2, ApartmentNumber: "A0002", RoomNumber: "102", Area: nil, Status: nil},
	}

	first := PlanApartments(core, target)
	if first.WouldInsert != 2 {
		t.Fatalf("first WouldInsert = %d, want 2", first.WouldInsert)
	}
	for _, row := range first.ToWrite {
		target[row.ID] = row
	}

	second := PlanApartments(core, target)
	if second.WouldInsert != 0 || second.WouldUpdate != 0 || second.Unchanged != 2 {
		t.Errorf("second plan = insert %d update %d unchanged %d, want 0/0/2",
			second.WouldInsert, second.WouldUpdate, second.Unchanged)
	}
}

func TestPlanApartmentsRoundsAreaToPropertyScale(t *testing.T) {
	target := map[int64]ApartmentRow{
		1: {ID: 1, ApartmentNumber: "A0001", RoomNumber: "101", Area: float64Ptr(25.56)},
	}
	core := []ApartmentRow{
		{ID: 1, ApartmentNumber: "A0001", RoomNumber: "101", Area: float64Ptr(25.555)},
	}

	plan := PlanApartments(core, target)
	if plan.WouldUpdate != 0 || plan.Unchanged != 1 {
		t.Errorf("plan = update %d unchanged %d, want 0/1", plan.WouldUpdate, plan.Unchanged)
	}
	if plan.AreaRounded != 1 {
		t.Errorf("AreaRounded = %d, want 1", plan.AreaRounded)
	}
}

func TestPlanResidentsInsertUpdateUnchanged(t *testing.T) {
	target := map[int64]ResidentRow{
		1: {ID: 1, FullName: "Nguyễn Văn An", Email: stringPtr("an@example.com"), Phone: stringPtr("0901"), Age: int64Ptr(35), Role: stringPtr("RESIDENT"), Status: stringPtr("THUONGTRU")},
		2: {ID: 2, FullName: "Trần Thị Bình", Email: stringPtr("binh@example.com"), Phone: stringPtr("0902"), Age: int64Ptr(29), Role: stringPtr("RESIDENT"), Status: stringPtr("THUONGTRU")},
	}
	core := []ResidentRow{
		{ID: 1, FullName: "Nguyễn Văn An", Email: stringPtr("an@example.com"), Phone: stringPtr("0901"), Age: int64Ptr(35), Role: stringPtr("RESIDENT"), Status: stringPtr("THUONGTRU")},
		{ID: 2, FullName: "Trần Thị Bình", Email: stringPtr("binh@example.com"), Phone: stringPtr("0999"), Age: int64Ptr(29), Role: stringPtr("RESIDENT"), Status: stringPtr("THUONGTRU")},
		{ID: 3, FullName: "Lê Văn Cường", Email: stringPtr("cuong@example.com"), Age: int64Ptr(41), Role: stringPtr("RESIDENT"), Status: stringPtr("TAMTRU")},
	}

	plan := PlanResidents(core, target)
	if plan.WouldInsert != 1 || plan.WouldUpdate != 1 || plan.Unchanged != 1 {
		t.Errorf("plan = insert %d update %d unchanged %d, want 1/1/1",
			plan.WouldInsert, plan.WouldUpdate, plan.Unchanged)
	}

	for _, row := range plan.ToWrite {
		target[row.ID] = row
	}
	second := PlanResidents(core, target)
	if second.WouldInsert != 0 || second.WouldUpdate != 0 || second.Unchanged != 3 {
		t.Errorf("second plan = insert %d update %d unchanged %d, want 0/0/3",
			second.WouldInsert, second.WouldUpdate, second.Unchanged)
	}
}

func TestPlanOccupanciesSkipsActiveAndUnresolved(t *testing.T) {
	memberships := []Membership{
		{ApartmentID: 1, ResidentID: 101},
		{ApartmentID: 2, ResidentID: 102},
		{ApartmentID: 3, ResidentID: 103},
	}
	writable := map[int64]struct{}{1: {}, 2: {}}
	active := map[MembershipKey]struct{}{
		{ApartmentID: 1, ResidentID: 101}: {},
	}

	plan := PlanOccupancies(memberships, writable, active)

	wantInsert := []Membership{{ApartmentID: 2, ResidentID: 102}}
	if !reflect.DeepEqual(plan.ToInsert, wantInsert) {
		t.Errorf("ToInsert = %#v, want %#v", plan.ToInsert, wantInsert)
	}
	if plan.AlreadyActive != 1 {
		t.Errorf("AlreadyActive = %d, want 1", plan.AlreadyActive)
	}
	if len(plan.Unresolved) != 1 || plan.Unresolved[0].ResidentID != 103 {
		t.Errorf("Unresolved = %#v, want resident 103", plan.Unresolved)
	}
}

func TestFilterKnownResidentConflicts(t *testing.T) {
	conflicts := []MergeConflict{
		{ResidentID: 101, ResidentNumberIDs: []int64{2}},
		{ResidentID: 999, ApartmentResidentIDs: []int64{1}},
	}
	known := map[int64]struct{}{101: {}}

	filtered := filterKnownResidentConflicts(conflicts, known)
	if len(filtered) != 1 || filtered[0].ResidentID != 101 {
		t.Errorf("filtered = %#v, want only resident 101", filtered)
	}
}

func TestCollectOrphans(t *testing.T) {
	apartmentResidents := []SourceMembership{
		{ApartmentID: 1, ResidentID: 101},
		{ApartmentID: 1, ResidentID: 999},
	}
	residentNumbers := []NumberMembership{
		{ResidentID: 999, ApartmentNumber: "A0001"},
		{ResidentID: 101, ApartmentNumber: "A0001"},
	}
	orphanApartmentRefs := []SourceMembership{
		{ApartmentID: 99, ResidentID: 102},
	}
	coreResidents := map[int64]struct{}{101: {}, 102: {}}

	orphans, unknownIDs := collectOrphans(apartmentResidents, residentNumbers, orphanApartmentRefs, coreResidents)

	if len(orphans) != 3 {
		t.Fatalf("orphans = %#v, want 3", orphans)
	}
	wantUnknown := []int64{999}
	if !reflect.DeepEqual(unknownIDs, wantUnknown) {
		t.Errorf("unknownIDs = %#v, want %#v", unknownIDs, wantUnknown)
	}
}

func TestBuildIDGapTruncates(t *testing.T) {
	ids := make([]int64, maxDetailedItems+5)
	for index := range ids {
		ids[index] = int64(index + 1)
	}

	gap := buildIDGap(ids)
	if gap.Count != len(ids) {
		t.Errorf("Count = %d, want %d", gap.Count, len(ids))
	}
	if len(gap.IDs) != maxDetailedItems {
		t.Errorf("len(IDs) = %d, want %d", len(gap.IDs), maxDetailedItems)
	}
	if !gap.Truncated {
		t.Error("Truncated = false, want true")
	}
}
