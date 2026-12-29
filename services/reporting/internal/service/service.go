package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/shopspring/decimal"
)

// ErrInvalidInput marks malformed query parameters.
var ErrInvalidInput = errors.New("invalid input")

const (
	reportCacheTTL   = 45 * time.Second
	epochKeyIdentity = "identity:ver"
	epochKeyProperty = "property:ver"
	epochKeyBilling  = "billing:ver"
)

// Cache provides optional fail-open cross-service epoch-versioned caching.
type Cache interface {
	Epochs(ctx context.Context, keys ...string) string
	Get(ctx context.Context, key string, dst any) bool
	Set(ctx context.Context, key string, val any, ttl time.Duration)
}

// Service orchestrates read-only reporting and export queries across Identity,
// Property and Billing.
type Service struct {
	identity IdentityAPI
	property PropertyAPI
	billing  BillingAPI
	cache    Cache
	now      func() time.Time
}

// New creates a reporting Service.
func New(identity IdentityAPI, property PropertyAPI, billing BillingAPI) *Service {
	return &Service{
		identity: identity,
		property: property,
		billing:  billing,
		now:      func() time.Time { return time.Now().UTC() },
	}
}

// SetCache configures optional fail-open Redis caching.
func (s *Service) SetCache(cache Cache) {
	s.cache = cache
}

// RevenueReport aggregates bills and revenue, optionally filtered by date range
// (YYYY-MM-DD) and grouped by month (default), quarter, or year.
func (s *Service) RevenueReport(ctx context.Context, fromRaw, toRaw, groupByRaw string) (*RevenueReport, error) {
	fromStr := strings.TrimSpace(fromRaw)
	toStr := strings.TrimSpace(toRaw)
	groupBy := strings.ToLower(strings.TrimSpace(groupByRaw))
	if groupBy == "" {
		groupBy = "month"
	}
	if groupBy != "month" && groupBy != "quarter" && groupBy != "year" {
		return nil, fmt.Errorf("%w: groupBy must be month, quarter, or year", ErrInvalidInput)
	}

	var (
		hasFrom, hasTo bool
		fromDate       time.Time
		toDate         time.Time
		err            error
	)
	if fromStr != "" {
		fromDate, err = time.Parse("2006-01-02", fromStr)
		if err != nil {
			return nil, fmt.Errorf("%w: from must be YYYY-MM-DD", ErrInvalidInput)
		}
		hasFrom = true
	}
	if toStr != "" {
		toDate, err = time.Parse("2006-01-02", toStr)
		if err != nil {
			return nil, fmt.Errorf("%w: to must be YYYY-MM-DD", ErrInvalidInput)
		}
		hasTo = true
	}
	if hasFrom && hasTo && fromDate.After(toDate) {
		return nil, fmt.Errorf("%w: from must not be after to", ErrInvalidInput)
	}

	var cacheKey string
	if s.cache != nil {
		cacheKey = "v" + s.cache.Epochs(ctx, epochKeyBilling) + ":revenue:" + fromStr + ":" + toStr + ":" + groupBy
		var cached RevenueReport
		if s.cache.Get(ctx, cacheKey, &cached) {
			return &cached, nil
		}
	}

	bills, err := s.billing.ListBills(ctx)
	if err != nil {
		return nil, err
	}

	today := dateOnly(s.now())

	type bucket struct {
		totalBills  int
		paidBills   int
		unpaidBills int
		total       decimal.Decimal
		paid        decimal.Decimal
		unpaid      decimal.Decimal
	}

	byType := make(map[string]*bucket)
	byPeriod := make(map[string]*bucket)

	var (
		totalBills, paidBills, unpaidBills, overdueBills int
		totalAmt, paidAmt, unpaidAmt, overdueAmt         decimal.Decimal
	)

	for _, bill := range bills {
		refDate, ok := billReferenceDate(bill)
		if hasFrom && (!ok || refDate.Before(fromDate)) {
			continue
		}
		if hasTo && (!ok || refDate.After(toDate)) {
			continue
		}

		amt, err := decimal.NewFromString(strings.TrimSpace(bill.Amount.String()))
		if err != nil {
			amt = decimal.Zero
		}
		isPaid := strings.EqualFold(bill.Status, "PAID") || bill.Paid

		totalBills++
		totalAmt = totalAmt.Add(amt)

		if isPaid {
			paidBills++
			paidAmt = paidAmt.Add(amt)
		} else {
			unpaidBills++
			unpaidAmt = unpaidAmt.Add(amt)
			if due, okDue := parseOptionalDate(bill.DueDate); okDue && due.Before(today) {
				overdueBills++
				overdueAmt = overdueAmt.Add(amt)
			}
		}

		billType := strings.TrimSpace(bill.BillType)
		if billType == "" {
			billType = "OTHER"
		}
		tb, exists := byType[billType]
		if !exists {
			tb = &bucket{}
			byType[billType] = tb
		}
		tb.totalBills++
		tb.total = tb.total.Add(amt)
		if isPaid {
			tb.paidBills++
			tb.paid = tb.paid.Add(amt)
		} else {
			tb.unpaidBills++
			tb.unpaid = tb.unpaid.Add(amt)
		}

		periodKey := "unknown"
		if ok {
			periodKey = formatPeriod(refDate, groupBy)
		}
		pb, exists := byPeriod[periodKey]
		if !exists {
			pb = &bucket{}
			byPeriod[periodKey] = pb
		}
		pb.totalBills++
		pb.total = pb.total.Add(amt)
		if isPaid {
			pb.paidBills++
			pb.paid = pb.paid.Add(amt)
		} else {
			pb.unpaidBills++
			pb.unpaid = pb.unpaid.Add(amt)
		}
	}

	typeKeys := make([]string, 0, len(byType))
	for k := range byType {
		typeKeys = append(typeKeys, k)
	}
	sort.Strings(typeKeys)
	typeSummaries := make([]RevenueTypeSummary, 0, len(typeKeys))
	for _, k := range typeKeys {
		b := byType[k]
		typeSummaries = append(typeSummaries, RevenueTypeSummary{
			BillType:     k,
			TotalBills:   b.totalBills,
			PaidBills:    b.paidBills,
			UnpaidBills:  b.unpaidBills,
			TotalAmount:  b.total.StringFixed(2),
			PaidAmount:   b.paid.StringFixed(2),
			UnpaidAmount: b.unpaid.StringFixed(2),
		})
	}

	periodKeys := make([]string, 0, len(byPeriod))
	for k := range byPeriod {
		periodKeys = append(periodKeys, k)
	}
	sort.Strings(periodKeys)
	periodSummaries := make([]RevenuePeriodSummary, 0, len(periodKeys))
	for _, k := range periodKeys {
		b := byPeriod[k]
		periodSummaries = append(periodSummaries, RevenuePeriodSummary{
			Period:       k,
			TotalBills:   b.totalBills,
			PaidBills:    b.paidBills,
			UnpaidBills:  b.unpaidBills,
			TotalAmount:  b.total.StringFixed(2),
			PaidAmount:   b.paid.StringFixed(2),
			UnpaidAmount: b.unpaid.StringFixed(2),
		})
	}

	report := &RevenueReport{
		From:          fromStr,
		To:            toStr,
		GroupBy:       groupBy,
		TotalBills:    totalBills,
		PaidBills:     paidBills,
		UnpaidBills:   unpaidBills,
		OverdueBills:  overdueBills,
		TotalAmount:   totalAmt.StringFixed(2),
		PaidAmount:    paidAmt.StringFixed(2),
		UnpaidAmount:  unpaidAmt.StringFixed(2),
		OverdueAmount: overdueAmt.StringFixed(2),
		ByType:        typeSummaries,
		ByPeriod:      periodSummaries,
	}
	if s.cache != nil {
		s.cache.Set(ctx, cacheKey, report, reportCacheTTL)
	}
	return report, nil
}

// ApartmentReport aggregates apartment occupancy, types, areas and floor totals.
func (s *Service) ApartmentReport(ctx context.Context) (*ApartmentReport, error) {
	var cacheKey string
	if s.cache != nil {
		cacheKey = "v" + s.cache.Epochs(ctx, epochKeyProperty) + ":apartments"
		var cached ApartmentReport
		if s.cache.Get(ctx, cacheKey, &cached) {
			return &cached, nil
		}
	}
	apartments, err := s.property.ListApartments(ctx)
	if err != nil {
		return nil, err
	}

	report := &ApartmentReport{
		ByStatus: make(map[string]int),
		ByType:   make(map[string]int),
		ByFloor:  []FloorSummary{},
	}

	floors := make(map[int32]*FloorSummary)
	var areaCount int
	var areaSum float64

	for _, apt := range apartments {
		report.TotalApartments++

		status := "UNKNOWN"
		if apt.Status != nil && strings.TrimSpace(*apt.Status) != "" {
			status = strings.ToUpper(strings.TrimSpace(*apt.Status))
		}
		report.ByStatus[status]++

		aptType := "UNKNOWN"
		if apt.Type != nil && strings.TrimSpace(*apt.Type) != "" {
			aptType = strings.ToUpper(strings.TrimSpace(*apt.Type))
		}
		report.ByType[aptType]++

		isVacant := status == "VACANT"
		isOccupied := status == "RENT" || status == "OCCUPIED"
		if isOccupied {
			report.OccupiedApartments++
		} else if isVacant {
			report.VacantApartments++
		}

		if apt.Area != nil {
			areaSum += *apt.Area
			areaCount++
		}

		if apt.Floor != nil {
			f := *apt.Floor
			summary, ok := floors[f]
			if !ok {
				summary = &FloorSummary{Floor: f}
				floors[f] = summary
			}
			summary.Total++
			if isOccupied {
				summary.Occupied++
			} else if isVacant {
				summary.Vacant++
			}
		}
	}

	if report.TotalApartments > 0 {
		report.OccupancyRate = round2(float64(report.OccupiedApartments) * 100 / float64(report.TotalApartments))
	}
	report.TotalArea = round2(areaSum)
	if areaCount > 0 {
		report.AverageArea = round2(areaSum / float64(areaCount))
	}

	floorNums := make([]int, 0, len(floors))
	for f := range floors {
		floorNums = append(floorNums, int(f))
	}
	sort.Ints(floorNums)
	for _, f := range floorNums {
		report.ByFloor = append(report.ByFloor, *floors[int32(f)])
	}

	if s.cache != nil {
		s.cache.Set(ctx, cacheKey, report, reportCacheTTL)
	}
	return report, nil
}

// OverviewReport returns an admin dashboard snapshot across Identity, Property and Billing.
func (s *Service) OverviewReport(ctx context.Context) (*OverviewReport, error) {
	var cacheKey string
	if s.cache != nil {
		cacheKey = "v" + s.cache.Epochs(ctx, epochKeyIdentity, epochKeyProperty, epochKeyBilling) + ":overview"
		var cached OverviewReport
		if s.cache.Get(ctx, cacheKey, &cached) {
			return &cached, nil
		}
	}
	childCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		wg        sync.WaitGroup
		users     []UserRecord
		usersErr  error
		residents []ResidentRecord
		resErr    error
		aptReport *ApartmentReport
		aptErr    error
		revReport *RevenueReport
		revErr    error
	)
	wg.Add(4)
	go func() {
		defer wg.Done()
		users, usersErr = s.identity.ListUsers(childCtx)
		if usersErr != nil {
			cancel()
		}
	}()
	go func() {
		defer wg.Done()
		residents, resErr = s.identity.ListResidents(childCtx)
		if resErr != nil {
			cancel()
		}
	}()
	go func() {
		defer wg.Done()
		aptReport, aptErr = s.ApartmentReport(childCtx)
		if aptErr != nil {
			cancel()
		}
	}()
	go func() {
		defer wg.Done()
		revReport, revErr = s.RevenueReport(childCtx, "", "", "month")
		if revErr != nil {
			cancel()
		}
	}()
	wg.Wait()
	for _, err := range []error{usersErr, resErr, aptErr, revErr} {
		if err != nil {
			return nil, err
		}
	}

	out := &OverviewReport{}
	out.Users.Total = len(users)
	out.Users.Residents = len(residents)
	for _, u := range users {
		if u.Activation {
			out.Users.Active++
		} else {
			out.Users.Inactive++
		}
		if strings.EqualFold(strings.TrimSpace(u.Role), "ADMIN") || strings.EqualFold(strings.TrimSpace(u.Role), "ROLE_ADMIN") {
			out.Users.Admins++
		}
	}

	out.Apartments.Total = aptReport.TotalApartments
	out.Apartments.Occupied = aptReport.OccupiedApartments
	out.Apartments.Vacant = aptReport.VacantApartments
	out.Apartments.OccupancyRate = aptReport.OccupancyRate

	out.Billing.TotalBills = revReport.TotalBills
	out.Billing.PaidBills = revReport.PaidBills
	out.Billing.UnpaidBills = revReport.UnpaidBills
	out.Billing.OverdueBills = revReport.OverdueBills
	out.Billing.TotalAmount = revReport.TotalAmount
	out.Billing.PaidAmount = revReport.PaidAmount
	out.Billing.UnpaidAmount = revReport.UnpaidAmount
	out.Billing.OverdueAmount = revReport.OverdueAmount

	if s.cache != nil {
		s.cache.Set(ctx, cacheKey, out, reportCacheTTL)
	}
	return out, nil
}

// ListBillsForExport returns all bills sorted by ID ascending.
func (s *Service) ListBillsForExport(ctx context.Context) ([]BillRecord, error) {
	bills, err := s.billing.ListBills(ctx)
	if err != nil {
		return nil, err
	}
	sort.Slice(bills, func(i, j int) bool { return bills[i].ID < bills[j].ID })
	return bills, nil
}

// ListApartmentsForExport returns all apartments sorted by ID ascending.
func (s *Service) ListApartmentsForExport(ctx context.Context) ([]ApartmentRecord, error) {
	apartments, err := s.property.ListApartments(ctx)
	if err != nil {
		return nil, err
	}
	sort.Slice(apartments, func(i, j int) bool { return apartments[i].ID < apartments[j].ID })
	return apartments, nil
}

// ListUsersForExport joins users with resident details sorted by user ID ascending.
func (s *Service) ListUsersForExport(ctx context.Context) ([]UserExportRow, error) {
	childCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		wg        sync.WaitGroup
		users     []UserRecord
		usersErr  error
		residents []ResidentRecord
		resErr    error
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		users, usersErr = s.identity.ListUsers(childCtx)
		if usersErr != nil {
			cancel()
		}
	}()
	go func() {
		defer wg.Done()
		residents, resErr = s.identity.ListResidents(childCtx)
		if resErr != nil {
			cancel()
		}
	}()
	wg.Wait()
	if usersErr != nil {
		return nil, usersErr
	}
	if resErr != nil {
		return nil, resErr
	}
	residentByID := make(map[int64]ResidentRecord, len(residents))
	for _, r := range residents {
		residentByID[r.ID] = r
	}

	sort.Slice(users, func(i, j int) bool { return users[i].ID < users[j].ID })
	rows := make([]UserExportRow, 0, len(users))
	for _, u := range users {
		row := UserExportRow{
			ID:         u.ID,
			Name:       u.Name,
			Role:       u.Role,
			Activation: u.Activation,
		}
		var resident *ResidentRecord
		if u.Resident != nil {
			resident = u.Resident
		} else if u.ResidentID != nil {
			if found, ok := residentByID[*u.ResidentID]; ok {
				resident = &found
			}
		}
		if resident != nil {
			row.FullName = resident.FullName
			row.Email = resident.Email
			if resident.Phone != nil {
				row.Phone = *resident.Phone
			}
			row.Age = resident.Age
			row.ApartmentNumbers = append([]string(nil), resident.ApartmentNumbers...)
			row.Status = resident.Status
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func billReferenceDate(bill BillRecord) (time.Time, bool) {
	if created := strings.TrimSpace(bill.CreatedAt); created != "" {
		for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05.999999999", "2006-01-02T15:04:05", "2006-01-02"} {
			if parsed, err := time.Parse(layout, created); err == nil {
				return dateOnly(parsed), true
			}
		}
	}
	return parseOptionalDate(bill.DueDate)
}

func parseOptionalDate(raw *string) (time.Time, bool) {
	if raw == nil {
		return time.Time{}, false
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return time.Time{}, false
	}
	if len(trimmed) >= 10 {
		trimmed = trimmed[:10]
	}
	parsed, err := time.Parse("2006-01-02", trimmed)
	if err != nil {
		return time.Time{}, false
	}
	return dateOnly(parsed), true
}

func dateOnly(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
}

func formatPeriod(t time.Time, groupBy string) string {
	switch groupBy {
	case "year":
		return fmt.Sprintf("%04d", t.Year())
	case "quarter":
		q := (int(t.Month())-1)/3 + 1
		return fmt.Sprintf("%04d-Q%d", t.Year(), q)
	default:
		return fmt.Sprintf("%04d-%02d", t.Year(), int(t.Month()))
	}
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
