package backfill

import (
	"math"
	"sort"
)

// ApartmentPlan is the diff between core apartments and the property table.
type ApartmentPlan struct {
	ToWrite      []ApartmentRow
	WouldInsert  int
	WouldUpdate  int
	Unchanged    int
	Conflicts    []ApartmentNumberConflict
	AreaRounded  int
	RowsExamined int
}

// ResidentPlan is the diff between core residents and resident_projection.
type ResidentPlan struct {
	ToWrite      []ResidentRow
	WouldInsert  int
	WouldUpdate  int
	Unchanged    int
	RowsExamined int
}

// OccupancyPlan is the set of ACTIVE occupancies to insert.
type OccupancyPlan struct {
	ToInsert      []Membership
	WouldInsert   int
	AlreadyActive int
	Unresolved    []OrphanMembership
	RowsExamined  int
}

// PlanApartments computes the upsert set by primary key. An apartment number
// that already belongs to a different property ID is skipped instead of
// stealing or deleting the property-owned row.
func PlanApartments(core []ApartmentRow, target map[int64]ApartmentRow) ApartmentPlan {
	plan := ApartmentPlan{
		ToWrite:      make([]ApartmentRow, 0),
		Conflicts:    make([]ApartmentNumberConflict, 0),
		RowsExamined: len(core),
	}

	targetNumbers := make(map[string]int64, len(target))
	targetIDs := make([]int64, 0, len(target))
	for id := range target {
		targetIDs = append(targetIDs, id)
	}
	sort.Slice(targetIDs, func(i, j int) bool { return targetIDs[i] < targetIDs[j] })
	for _, id := range targetIDs {
		number := target[id].ApartmentNumber
		if _, exists := targetNumbers[number]; !exists {
			targetNumbers[number] = id
		}
	}

	rows := make([]ApartmentRow, len(core))
	copy(rows, core)
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })

	for _, row := range rows {
		normalized := normalizeApartment(row)
		if normalized.Area != nil && row.Area != nil && *normalized.Area != *row.Area {
			plan.AreaRounded++
		}

		existing, exists := target[row.ID]
		if exists {
			if otherID, taken := targetNumbers[normalized.ApartmentNumber]; taken && otherID != row.ID {
				plan.Conflicts = append(plan.Conflicts, ApartmentNumberConflict{
					CoreID:                  row.ID,
					CoreApartmentNumber:     normalized.ApartmentNumber,
					PropertyApartmentNumber: normalized.ApartmentNumber,
					PropertyID:              otherID,
					Reason:                  "apartment_number already belongs to a different property id",
				})
				continue
			}
			if apartmentEqual(normalized, existing) {
				plan.Unchanged++
				continue
			}
			plan.ToWrite = append(plan.ToWrite, normalized)
			plan.WouldUpdate++
			continue
		}

		if otherID, taken := targetNumbers[normalized.ApartmentNumber]; taken {
			plan.Conflicts = append(plan.Conflicts, ApartmentNumberConflict{
				CoreID:                  row.ID,
				CoreApartmentNumber:     normalized.ApartmentNumber,
				PropertyApartmentNumber: normalized.ApartmentNumber,
				PropertyID:              otherID,
				Reason:                  "apartment_number already belongs to a different property id",
			})
			continue
		}

		plan.ToWrite = append(plan.ToWrite, normalized)
		plan.WouldInsert++
	}

	return plan
}

// PlanResidents computes the resident_projection upsert set. The projection
// primary key is the core resident ID, so there are no ownership conflicts.
func PlanResidents(core []ResidentRow, target map[int64]ResidentRow) ResidentPlan {
	plan := ResidentPlan{
		ToWrite:      make([]ResidentRow, 0),
		RowsExamined: len(core),
	}

	rows := make([]ResidentRow, len(core))
	copy(rows, core)
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })

	for _, row := range rows {
		existing, exists := target[row.ID]
		if !exists {
			plan.ToWrite = append(plan.ToWrite, row)
			plan.WouldInsert++
			continue
		}
		if residentEqual(row, existing) {
			plan.Unchanged++
			continue
		}
		plan.ToWrite = append(plan.ToWrite, row)
		plan.WouldUpdate++
	}

	return plan
}

// PlanOccupancies drops memberships already ACTIVE and memberships whose
// apartment was not written (for example a skipped apartment-number
// conflict). Occupancies are inserted with ON CONFLICT DO NOTHING as a second
// idempotency guard.
func PlanOccupancies(
	memberships []Membership,
	writableApartmentIDs map[int64]struct{},
	active map[MembershipKey]struct{},
) OccupancyPlan {
	plan := OccupancyPlan{
		ToInsert:     make([]Membership, 0),
		Unresolved:   make([]OrphanMembership, 0),
		RowsExamined: len(memberships),
	}

	for _, membership := range memberships {
		if _, ok := writableApartmentIDs[membership.ApartmentID]; !ok {
			apartmentID := membership.ApartmentID
			plan.Unresolved = append(plan.Unresolved, OrphanMembership{
				Source:      "membership_union",
				ApartmentID: &apartmentID,
				ResidentID:  membership.ResidentID,
				Reason:      "apartment is missing in property (skipped apartment-number conflict)",
			})
			continue
		}
		if _, exists := active[MembershipKey(membership)]; exists {
			plan.AlreadyActive++
			continue
		}
		plan.ToInsert = append(plan.ToInsert, membership)
	}

	plan.WouldInsert = len(plan.ToInsert)
	return plan
}

func normalizeApartment(row ApartmentRow) ApartmentRow {
	row.Area = roundArea(row.Area)
	return row
}

// roundArea matches property's NUMERIC(10,2) so repeated runs do not treat a
// core double 25.555 and its stored value 25.56 as a change.
func roundArea(area *float64) *float64 {
	if area == nil {
		return nil
	}
	rounded := math.Round(*area*100) / 100
	return &rounded
}

func apartmentEqual(left, right ApartmentRow) bool {
	return left.ApartmentNumber == right.ApartmentNumber &&
		left.RoomNumber == right.RoomNumber &&
		int32PointerEqual(left.Floor, right.Floor) &&
		float64PointerEqual(left.Area, right.Area) &&
		stringPointerEqual(left.Status, right.Status) &&
		stringPointerEqual(left.Type, right.Type)
}

func residentEqual(left, right ResidentRow) bool {
	return left.FullName == right.FullName &&
		stringPointerEqual(left.Email, right.Email) &&
		stringPointerEqual(left.Phone, right.Phone) &&
		int64PointerEqual(left.Age, right.Age) &&
		stringPointerEqual(left.Gender, right.Gender) &&
		stringPointerEqual(left.Role, right.Role) &&
		stringPointerEqual(left.Status, right.Status)
}

func stringPointerEqual(left, right *string) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

func int32PointerEqual(left, right *int32) bool {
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

func float64PointerEqual(left, right *float64) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}
