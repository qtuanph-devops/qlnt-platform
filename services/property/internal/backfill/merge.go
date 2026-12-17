package backfill

import (
	"fmt"
	"sort"
)

// BuildApartmentIndex maps core apartment numbers to IDs. Core enforces a
// unique apartment_number; a duplicate means the source data or schema is not
// what the migration expects, so the job aborts before writing anything.
func BuildApartmentIndex(apartments []ApartmentRow) (map[string]int64, error) {
	index := make(map[string]int64, len(apartments))
	for _, apartment := range apartments {
		if existing, ok := index[apartment.ApartmentNumber]; ok {
			return nil, fmt.Errorf(
				"duplicate apartment_number %q in core apartments (ids %d and %d)",
				apartment.ApartmentNumber, existing, apartment.ID,
			)
		}
		index[apartment.ApartmentNumber] = apartment.ID
	}
	return index, nil
}

// MergeMemberships unions the two legacy membership representations, resolves
// apartment numbers, deduplicates repeated rows and reports disagreements.
//
// Duplicate rows are safe (the legacy JPA model uses Sets but the tables have
// no primary key). A conflict means the apartment sets of one resident differ
// between the two sources; both sets are still unioned into ACTIVE occupancies
// so no data is lost.
func MergeMemberships(
	apartments []ApartmentRow,
	apartmentResidents []SourceMembership,
	residentNumbers []NumberMembership,
) (MergeResult, error) {
	numberIndex, err := BuildApartmentIndex(apartments)
	if err != nil {
		return MergeResult{}, err
	}

	apartmentIDs := make(map[int64]struct{}, len(apartments))
	for _, apartment := range apartments {
		apartmentIDs[apartment.ID] = struct{}{}
	}

	result := MergeResult{
		Memberships:             make([]Membership, 0),
		Conflicts:               make([]MergeConflict, 0),
		UnknownApartmentNumbers: make([]UnknownApartmentNumber, 0),
		OrphanApartmentRefs:     make([]SourceMembership, 0),
	}

	// Deduplicate apartment_residents first. The row counts are kept so the
	// report can show how much duplicate noise core contains.
	result.Stats.ApartmentResidentRows = len(apartmentResidents)
	arUnique := make(map[MembershipKey]struct{}, len(apartmentResidents))
	for _, row := range apartmentResidents {
		arUnique[MembershipKey(row)] = struct{}{}
	}
	result.Stats.ApartmentResidentDuplicates = len(apartmentResidents) - len(arUnique)

	result.Stats.ResidentNumberRows = len(residentNumbers)
	type numberKey struct {
		residentID int64
		number     string
	}
	rnUnique := make(map[numberKey]struct{}, len(residentNumbers))
	for _, row := range residentNumbers {
		rnUnique[numberKey{residentID: row.ResidentID, number: row.ApartmentNumber}] = struct{}{}
	}
	result.Stats.ResidentNumberDuplicates = len(residentNumbers) - len(rnUnique)

	membershipSet := make(map[MembershipKey]struct{}, len(arUnique)+len(rnUnique))
	fromApartmentResidents := make(map[int64]map[int64]struct{})
	fromResidentNumbers := make(map[int64]map[int64]struct{})

	addApartment := func(residentID, apartmentID int64, source map[int64]map[int64]struct{}) {
		membershipSet[MembershipKey{ApartmentID: apartmentID, ResidentID: residentID}] = struct{}{}
		set, ok := source[residentID]
		if !ok {
			set = make(map[int64]struct{})
			source[residentID] = set
		}
		set[apartmentID] = struct{}{}
	}

	arKeys := sortedMembershipKeys(arUnique)
	orphanSeen := make(map[MembershipKey]struct{})
	for _, key := range arKeys {
		if _, ok := apartmentIDs[key.ApartmentID]; !ok {
			if _, seen := orphanSeen[key]; !seen {
				orphanSeen[key] = struct{}{}
				result.OrphanApartmentRefs = append(result.OrphanApartmentRefs, SourceMembership(key))
			}
			continue
		}
		addApartment(key.ResidentID, key.ApartmentID, fromApartmentResidents)
	}

	unknownSeen := make(map[numberKey]struct{})
	for _, row := range residentNumbers {
		key := numberKey{residentID: row.ResidentID, number: row.ApartmentNumber}
		if _, already := unknownSeen[key]; already {
			continue
		}
		apartmentID, ok := numberIndex[row.ApartmentNumber]
		if !ok {
			unknownSeen[key] = struct{}{}
			result.UnknownApartmentNumbers = append(result.UnknownApartmentNumbers, UnknownApartmentNumber(row))
			continue
		}
		addApartment(row.ResidentID, apartmentID, fromResidentNumbers)
	}

	memberships := make([]Membership, 0, len(membershipSet))
	for key := range membershipSet {
		memberships = append(memberships, Membership(key))
	}
	sort.Slice(memberships, func(i, j int) bool {
		if memberships[i].ApartmentID != memberships[j].ApartmentID {
			return memberships[i].ApartmentID < memberships[j].ApartmentID
		}
		return memberships[i].ResidentID < memberships[j].ResidentID
	})
	result.Memberships = memberships

	residentIDs := make(map[int64]struct{}, len(fromApartmentResidents)+len(fromResidentNumbers))
	for residentID := range fromApartmentResidents {
		residentIDs[residentID] = struct{}{}
	}
	for residentID := range fromResidentNumbers {
		residentIDs[residentID] = struct{}{}
	}
	sortedResidentIDs := make([]int64, 0, len(residentIDs))
	for residentID := range residentIDs {
		sortedResidentIDs = append(sortedResidentIDs, residentID)
	}
	sort.Slice(sortedResidentIDs, func(i, j int) bool { return sortedResidentIDs[i] < sortedResidentIDs[j] })

	for _, residentID := range sortedResidentIDs {
		onlyInApartmentResidents := difference(fromApartmentResidents[residentID], fromResidentNumbers[residentID])
		onlyInResidentNumbers := difference(fromResidentNumbers[residentID], fromApartmentResidents[residentID])
		if len(onlyInApartmentResidents) == 0 && len(onlyInResidentNumbers) == 0 {
			continue
		}
		result.Conflicts = append(result.Conflicts, MergeConflict{
			ResidentID:           residentID,
			ApartmentResidentIDs: onlyInApartmentResidents,
			ResidentNumberIDs:    onlyInResidentNumbers,
		})
	}

	sort.Slice(result.OrphanApartmentRefs, func(i, j int) bool {
		if result.OrphanApartmentRefs[i].ApartmentID != result.OrphanApartmentRefs[j].ApartmentID {
			return result.OrphanApartmentRefs[i].ApartmentID < result.OrphanApartmentRefs[j].ApartmentID
		}
		return result.OrphanApartmentRefs[i].ResidentID < result.OrphanApartmentRefs[j].ResidentID
	})
	sort.Slice(result.UnknownApartmentNumbers, func(i, j int) bool {
		if result.UnknownApartmentNumbers[i].ResidentID != result.UnknownApartmentNumbers[j].ResidentID {
			return result.UnknownApartmentNumbers[i].ResidentID < result.UnknownApartmentNumbers[j].ResidentID
		}
		return result.UnknownApartmentNumbers[i].ApartmentNumber < result.UnknownApartmentNumbers[j].ApartmentNumber
	})

	return result, nil
}

func sortedMembershipKeys(set map[MembershipKey]struct{}) []MembershipKey {
	keys := make([]MembershipKey, 0, len(set))
	for key := range set {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].ApartmentID != keys[j].ApartmentID {
			return keys[i].ApartmentID < keys[j].ApartmentID
		}
		return keys[i].ResidentID < keys[j].ResidentID
	})
	return keys
}

func difference(left, right map[int64]struct{}) []int64 {
	out := make([]int64, 0)
	for value := range left {
		if _, ok := right[value]; ok {
			continue
		}
		out = append(out, value)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
