// Package backfill implements the one-shot migration job that copies property
// data from the legacy core database (bluemoon_db) into the property service
// database (qlnt_property) and reconciles the result.
//
// The job is idempotent and non-destructive: it only upserts rows keyed by the
// core identifiers and inserts ACTIVE occupancies. It never deletes or
// truncates property data.
package backfill

// ApartmentRow is the subset of an apartment row copied from core. The legacy
// bill_ids/resident_ids element collections are deliberately not copied:
// property owns occupancies and billing relationships.
type ApartmentRow struct {
	ID              int64
	ApartmentNumber string
	RoomNumber      string
	Floor           *int32
	Area            *float64
	Status          *string
	Type            *string
}

// ResidentRow is the subset of a core resident row projected into
// resident_projection.
type ResidentRow struct {
	ID       int64
	FullName string
	Email    *string
	Phone    *string
	Age      *int64
	Gender   *string
	Role     *string
	Status   *string
}

// SourceMembership is one row of core.apartment_residents.
type SourceMembership struct {
	ApartmentID int64
	ResidentID  int64
}

// NumberMembership is one row of core.resident_apartment_numbers. The
// apartment number is resolved to an apartment ID during the merge.
type NumberMembership struct {
	ResidentID      int64
	ApartmentNumber string
}

// Membership is a deduplicated resident<->apartment link.
type Membership struct {
	ApartmentID int64
	ResidentID  int64
}

// MembershipKey identifies an ACTIVE occupancy. It is also used as a set key
// when comparing with the target database.
type MembershipKey struct {
	ApartmentID int64
	ResidentID  int64
}

// MergeStats describes the raw volume of the two legacy membership sources.
type MergeStats struct {
	ApartmentResidentRows       int
	ApartmentResidentDuplicates int
	ResidentNumberRows          int
	ResidentNumberDuplicates    int
}

// MergeResult is the pure output of MergeMemberships.
type MergeResult struct {
	Memberships             []Membership
	Conflicts               []MergeConflict
	UnknownApartmentNumbers []UnknownApartmentNumber
	OrphanApartmentRefs     []SourceMembership
	Stats                   MergeStats
}

// MergeConflict reports that the two legacy membership sources disagree for
// one resident. Both sources are unioned into occupancies; the conflict is
// surfaced for the operator to resolve in core.
type MergeConflict struct {
	ResidentID           int64   `json:"residentId"`
	ApartmentResidentIDs []int64 `json:"apartmentResidentIds"`
	ResidentNumberIDs    []int64 `json:"residentNumberIds"`
}

// UnknownApartmentNumber is a resident_apartment_numbers row whose apartment
// number does not exist in core.apartments.
type UnknownApartmentNumber struct {
	ResidentID      int64  `json:"residentId"`
	ApartmentNumber string `json:"apartmentNumber"`
}

// ApartmentNumberConflict is an apartment row that cannot be written without
// overwriting a property-owned apartment number that belongs to another ID.
type ApartmentNumberConflict struct {
	CoreID                  int64  `json:"coreId"`
	CoreApartmentNumber     string `json:"coreApartmentNumber"`
	PropertyApartmentNumber string `json:"propertyApartmentNumber"`
	PropertyID              int64  `json:"propertyId"`
	Reason                  string `json:"reason"`
}

// OrphanMembership is a legacy membership row that references an apartment or
// resident which does not exist in core.
type OrphanMembership struct {
	Source          string `json:"source"`
	ApartmentID     *int64 `json:"apartmentId,omitempty"`
	ApartmentNumber string `json:"apartmentNumber,omitempty"`
	ResidentID      int64  `json:"residentId"`
	Reason          string `json:"reason"`
}

// SequenceUpdate records the outcome of aligning a BIGSERIAL sequence with the
// maximum copied ID.
type SequenceUpdate struct {
	Table     string `json:"table"`
	Column    string `json:"column"`
	Sequence  string `json:"sequence,omitempty"`
	MaxID     int64  `json:"maxId"`
	NextValue int64  `json:"nextValue"`
	Applied   bool   `json:"applied"`
	Skipped   bool   `json:"skipped"`
	Detail    string `json:"detail,omitempty"`
}

// CheckStatus is the severity of one reconciliation check.
type CheckStatus string

const (
	// CheckPass means the check found no issue.
	CheckPass CheckStatus = "PASS"
	// CheckInfo carries a non-actionable count.
	CheckInfo CheckStatus = "INFO"
	// CheckWarn means the issue is a known data-quality gap that does not
	// block cutover.
	CheckWarn CheckStatus = "WARN"
	// CheckFail means reconciliation failed and the CLI exits non-zero.
	CheckFail CheckStatus = "FAIL"
)

// Check is one reconciliation check.
type Check struct {
	Name   string      `json:"name"`
	Status CheckStatus `json:"status"`
	Count  int64       `json:"count"`
	Detail string      `json:"detail,omitempty"`
}

// ReconcileReport is the full reconciliation outcome.
type ReconcileReport struct {
	Checks []Check `json:"checks"`
	Failed bool    `json:"failed"`
}

// Add appends a check and keeps Failed in sync.
func (r *ReconcileReport) Add(check Check) {
	r.Checks = append(r.Checks, check)
	if check.Status == CheckFail {
		r.Failed = true
	}
}

// FailedChecks returns the names of all failing checks.
func (r *ReconcileReport) FailedChecks() []string {
	names := make([]string, 0)
	for _, check := range r.Checks {
		if check.Status == CheckFail {
			names = append(names, check.Name)
		}
	}
	return names
}

// IDGap is a bounded list of missing IDs. Count is always the full number,
// while IDs may be truncated to keep reports readable.
type IDGap struct {
	Count     int     `json:"count"`
	IDs       []int64 `json:"ids"`
	Truncated bool    `json:"truncated"`
}
