package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/client/clienterr"
	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/model"
)

// ApartmentDetail aggregates apartment, bills and residents for a user. The
// username comes from the JWT subject; the requested apartment must belong to
// that user's resident profile (or have the resident as an ACTIVE occupant).
func (s *Service) ApartmentDetail(ctx context.Context, username, apartmentNumber string) (*ApartmentDetail, error) {
	number := strings.TrimSpace(apartmentNumber)
	if number == "" {
		return nil, fmt.Errorf("%w: apartmentNumber is required", ErrInvalidInput)
	}
	subject := strings.TrimSpace(username)
	if subject == "" {
		return nil, fmt.Errorf("%w: missing jwt subject", ErrForbidden)
	}

	var cacheKey string
	if s.cache != nil {
		cacheKey = s.cacheKey(ctx, "apt-detail:"+strings.ToLower(subject)+":"+number)
		var cached ApartmentDetail
		if s.cache.Get(ctx, cacheKey, &cached) {
			return &cached, nil
		}
	}

	resident, err := s.residentByUsername(ctx, subject)
	if err != nil {
		return nil, err
	}

	apartment, occupants, err := s.authorizedApartment(ctx, resident, number)
	if err != nil {
		return nil, err
	}
	if apartment == nil {
		apartment, err = s.property.GetApartmentByNumber(ctx, number)
		if err != nil {
			if clienterr.IsNotFound(err) {
				return nil, fmt.Errorf("%w: apartment %s", ErrNotFound, number)
			}
			return nil, err
		}
	}
	childCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		wg             sync.WaitGroup
		occErr         error
		bills          []model.Bill
		billsErr       error
		needOccupants  = occupants == nil
		loadedOccupant []model.Occupant
	)
	if needOccupants {
		wg.Add(1)
		go func() {
			defer wg.Done()
			loadedOccupant, occErr = s.property.ListOccupants(childCtx, apartment.ID)
			if occErr != nil {
				cancel()
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		bills, billsErr = s.billing.ListBillsByApartment(childCtx, apartment.ApartmentNumber)
		if billsErr != nil {
			cancel()
		}
	}()
	wg.Wait()
	if occErr != nil {
		return nil, occErr
	}
	if billsErr != nil {
		return nil, billsErr
	}
	if needOccupants {
		occupants = loadedOccupant
	}

	residentIDs := occupantIDs(occupants)
	residents, err := s.identity.BatchGetResidents(ctx, residentIDs)
	if err != nil {
		return nil, err
	}

	billIDs := make([]int64, 0, len(bills))
	authorizedBills := make([]model.Bill, 0, len(bills))
	for _, bill := range bills {
		// Defense in depth: never return a bill outside the authorized apartment.
		if bill.ApartmentNumber != apartment.ApartmentNumber {
			continue
		}
		authorizedBills = append(authorizedBills, bill)
		billIDs = append(billIDs, bill.ID)
	}
	residentViews := make([]ResidentView, 0, len(residents))
	authorizedResidents := make(map[int64]struct{}, len(residentIDs))
	for _, residentID := range residentIDs {
		authorizedResidents[residentID] = struct{}{}
	}
	for _, resident := range residents {
		if _, ok := authorizedResidents[resident.ID]; !ok {
			continue
		}
		residentViews = append(residentViews, toResidentView(resident))
	}

	if authorizedBills == nil {
		authorizedBills = []model.Bill{}
	}
	detail := &ApartmentDetail{
		Apartment: ApartmentDetailApartment{
			Apartment:   *apartment,
			BillIDs:     billIDs,
			ResidentIDs: residentIDs,
		},
		Bills:     authorizedBills,
		Residents: residentViews,
	}
	if s.cache != nil {
		s.cache.Set(ctx, cacheKey, detail, aptDetailCacheTTL)
	}
	return detail, nil
}

// residentByUsername resolves the JWT subject to the caller's resident. A
// missing user or resident is reported as forbidden so the endpoint never
// reveals whether a subject or apartment exists.
func (s *Service) residentByUsername(ctx context.Context, username string) (*model.Resident, error) {
	user, err := s.identity.GetUserByUsername(ctx, username)
	if err != nil {
		if clienterr.IsNotFound(err) {
			return nil, ErrForbidden
		}
		return nil, err
	}
	if !user.Activation {
		return nil, ErrForbidden
	}
	resident, err := s.resolveResident(ctx, user)
	if err != nil {
		if clienterr.IsNotFound(err) {
			return nil, ErrForbidden
		}
		return nil, err
	}
	return resident, nil
}

// authorizedApartment returns the caller's apartment and occupants when the
// caller is allowed to read it. It returns nil values when the resident's
// apartmentNumbers already authorize the request and the data still has to be
// loaded. Any "not found" during the ownership probe becomes forbidden.
func (s *Service) authorizedApartment(
	ctx context.Context,
	resident *model.Resident,
	apartmentNumber string,
) (*model.Apartment, []model.Occupant, error) {
	if resident == nil {
		return nil, nil, ErrForbidden
	}
	if containsString(resident.ApartmentNumbers, apartmentNumber) {
		return nil, nil, nil
	}

	apartment, err := s.property.GetApartmentByNumber(ctx, apartmentNumber)
	if err != nil {
		if clienterr.IsNotFound(err) {
			return nil, nil, ErrForbidden
		}
		return nil, nil, err
	}
	occupants, err := s.property.ListOccupants(ctx, apartment.ID)
	if err != nil {
		if clienterr.IsNotFound(err) {
			return nil, nil, ErrForbidden
		}
		return nil, nil, err
	}
	if !hasOccupant(occupants, resident.ID) {
		return nil, nil, ErrForbidden
	}
	return apartment, occupants, nil
}

// FilterResidents returns public resident rows.
func (s *Service) FilterResidents(ctx context.Context, query ResidentFilterQuery) ([]ResidentView, error) {
	var cacheKey string
	if s.cache != nil {
		cacheKey = s.cacheKey(ctx, "filter-res:"+hashQuery(query))
		var cached []ResidentView
		if s.cache.Get(ctx, cacheKey, &cached) {
			return cached, nil
		}
	}
	residents, err := s.filterResidents(ctx, query)
	if err != nil {
		return nil, err
	}
	views := make([]ResidentView, 0, len(residents))
	for _, resident := range residents {
		views = append(views, toResidentView(resident))
	}
	if s.cache != nil {
		s.cache.Set(ctx, cacheKey, views, residentFilterTTL)
	}
	return views, nil
}

// AdminFilterResidents returns admin rows enriched with the owning user.
func (s *Service) AdminFilterResidents(ctx context.Context, query ResidentFilterQuery) ([]AdminResidentView, error) {
	var cacheKey string
	if s.cache != nil {
		cacheKey = s.cacheKey(ctx, "admin-filter-res:"+hashQuery(query))
		var cached []AdminResidentView
		if s.cache.Get(ctx, cacheKey, &cached) {
			return cached, nil
		}
	}
	childCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		wg        sync.WaitGroup
		residents []model.Resident
		resErr    error
		users     []model.User
		usersErr  error
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		residents, resErr = s.filterResidents(childCtx, query)
		if resErr != nil {
			cancel()
		}
	}()
	go func() {
		defer wg.Done()
		users, usersErr = s.identity.ListUsers(childCtx)
		if usersErr != nil {
			cancel()
		}
	}()
	wg.Wait()
	if resErr != nil {
		return nil, resErr
	}
	if usersErr != nil {
		return nil, usersErr
	}
	usersByResident := usersByResidentID(users)

	views := make([]AdminResidentView, 0, len(residents))
	for _, resident := range residents {
		user, ok := usersByResident[resident.ID]
		if !ok || user.ID <= 0 {
			// The admin user table needs a user ID for every action; a
			// residency without an owning user is not actionable here.
			continue
		}
		userID := user.ID
		name := user.Name
		role := user.Role
		activation := user.Activation
		views = append(views, AdminResidentView{
			ID:               userID,
			ResidentID:       resident.ID,
			FullName:         resident.FullName,
			Email:            resident.Email,
			Phone:            resident.Phone,
			Age:              resident.Age,
			Status:           resident.Status,
			ApartmentNumbers: strings.Join(resident.ApartmentNumbers, ", "),
			UserID:           &userID,
			Name:             &name,
			Role:             &role,
			Activation:       &activation,
		})
	}
	if s.cache != nil {
		s.cache.Set(ctx, cacheKey, views, residentFilterTTL)
	}
	return views, nil
}

func (s *Service) filterResidents(ctx context.Context, query ResidentFilterQuery) ([]model.Resident, error) {
	normalized := normalizeFilter(query)
	hasIdentityFilter := normalized.FullName != "" ||
		normalized.Username != "" ||
		normalized.Role != "" ||
		len(normalized.ResidentStatuses) > 0
	hasLocalFilter := len(normalized.ApartmentNumbers) > 0 ||
		normalized.Floor != nil ||
		len(normalized.Floors) > 0 ||
		normalized.Activation != nil

	floorSet, err := s.floorApartmentNumbers(ctx, normalized)
	if err != nil {
		return nil, err
	}

	if normalized.FilterLogic == "OR" {
		return s.filterResidentsOR(ctx, normalized, hasIdentityFilter, hasLocalFilter, floorSet)
	}

	identityFilter := model.UserFilter{
		FullName:    normalized.FullName,
		Username:    normalized.Username,
		Role:        normalized.Role,
		FilterLogic: "AND",
	}
	residents, err := s.listIdentityResidents(ctx, identityFilter, normalized.ResidentStatuses)
	if err != nil {
		return nil, err
	}

	result := make([]model.Resident, 0, len(residents))
	for _, resident := range residents {
		if matchesAllLocalFilters(resident, normalized, floorSet) {
			result = append(result, resident)
		}
	}
	sortResidents(result)
	return result, nil
}

// listIdentityResidents calls the Identity resident list. The internal
// endpoint accepts a single resident status, so a multi-status filter becomes
// one call per status and the results are unioned. For AND the union is
// equivalent to "same criteria AND status IN (...)"; for OR it is equivalent
// to "criteria OR status IN (...)".
func (s *Service) listIdentityResidents(
	ctx context.Context,
	filter model.UserFilter,
	statuses []string,
) ([]model.Resident, error) {
	if len(statuses) <= 1 {
		filter.Status = ""
		if len(statuses) == 1 {
			filter.Status = statuses[0]
		}
		return s.identity.ListResidents(ctx, filter)
	}

	byID := make(map[int64]model.Resident)
	for _, status := range statuses {
		filter.Status = status
		residents, err := s.identity.ListResidents(ctx, filter)
		if err != nil {
			return nil, err
		}
		for _, resident := range residents {
			if _, exists := byID[resident.ID]; !exists {
				byID[resident.ID] = resident
			}
		}
	}

	result := make([]model.Resident, 0, len(byID))
	for _, resident := range byID {
		result = append(result, resident)
	}
	return result, nil
}

func (s *Service) filterResidentsOR(
	ctx context.Context,
	query ResidentFilterQuery,
	hasIdentityFilter, hasLocalFilter bool,
	floorSet floorSets,
) ([]model.Resident, error) {
	if !hasIdentityFilter && !hasLocalFilter {
		// Core semantics: OR with no conditions is an empty result, unlike AND.
		return []model.Resident{}, nil
	}
	byID := make(map[int64]model.Resident)

	if hasIdentityFilter {
		matches, err := s.listIdentityResidents(ctx, model.UserFilter{
			FullName:    query.FullName,
			Username:    query.Username,
			Role:        query.Role,
			FilterLogic: "OR",
		}, query.ResidentStatuses)
		if err != nil {
			return nil, err
		}
		for _, resident := range matches {
			byID[resident.ID] = resident
		}
	}

	if hasLocalFilter || !hasIdentityFilter {
		// Identity treats an empty OR filter as an empty result by design.
		// Use the no-criteria AND path to explicitly request all residents.
		all, err := s.identity.ListResidents(ctx, model.UserFilter{FilterLogic: "AND"})
		if err != nil {
			return nil, err
		}
		for _, resident := range all {
			if !hasLocalFilter || matchesAnyLocalFilter(resident, query, floorSet) {
				byID[resident.ID] = resident
			}
		}
	}

	result := make([]model.Resident, 0, len(byID))
	for _, resident := range byID {
		result = append(result, resident)
	}
	sortResidents(result)
	return result, nil
}

type floorSets struct {
	floor  map[string]struct{}
	floors map[string]struct{}
}

func (s *Service) floorApartmentNumbers(ctx context.Context, query ResidentFilterQuery) (floorSets, error) {
	if query.Floor == nil && len(query.Floors) == 0 {
		return floorSets{}, nil
	}

	apartments, err := s.property.ListApartments(ctx)
	if err != nil {
		return floorSets{}, err
	}

	floors := make(map[int32]struct{}, len(query.Floors))
	for _, floor := range query.Floors {
		floors[floor] = struct{}{}
	}

	sets := floorSets{}
	if query.Floor != nil {
		sets.floor = make(map[string]struct{})
	}
	if len(query.Floors) > 0 {
		sets.floors = make(map[string]struct{})
	}
	for _, apartment := range apartments {
		if apartment.Floor == nil {
			continue
		}
		if query.Floor != nil && *apartment.Floor == *query.Floor {
			sets.floor[apartment.ApartmentNumber] = struct{}{}
		}
		if _, ok := floors[*apartment.Floor]; ok {
			sets.floors[apartment.ApartmentNumber] = struct{}{}
		}
	}
	return sets, nil
}

func matchesAllLocalFilters(resident model.Resident, query ResidentFilterQuery, sets floorSets) bool {
	if len(query.ApartmentNumbers) > 0 && !intersects(resident.ApartmentNumbers, query.ApartmentNumbers) {
		return false
	}
	if query.Floor != nil && !intersectsSet(resident.ApartmentNumbers, sets.floor) {
		return false
	}
	if len(query.Floors) > 0 && !intersectsSet(resident.ApartmentNumbers, sets.floors) {
		return false
	}
	if len(query.ResidentStatuses) > 0 && !hasStatus(resident, query.ResidentStatuses) {
		return false
	}
	if query.Activation != nil {
		if resident.Activation == nil || *resident.Activation != *query.Activation {
			return false
		}
	}
	return true
}

func matchesAnyLocalFilter(resident model.Resident, query ResidentFilterQuery, sets floorSets) bool {
	if len(query.ApartmentNumbers) > 0 && intersects(resident.ApartmentNumbers, query.ApartmentNumbers) {
		return true
	}
	if query.Floor != nil && intersectsSet(resident.ApartmentNumbers, sets.floor) {
		return true
	}
	if len(query.Floors) > 0 && intersectsSet(resident.ApartmentNumbers, sets.floors) {
		return true
	}
	if len(query.ResidentStatuses) > 0 && hasStatus(resident, query.ResidentStatuses) {
		return true
	}
	if query.Activation != nil && resident.Activation != nil && *resident.Activation == *query.Activation {
		return true
	}
	return false
}

func hasStatus(resident model.Resident, statuses []string) bool {
	if resident.Status == nil {
		return false
	}
	for _, status := range statuses {
		if *resident.Status == status {
			return true
		}
	}
	return false
}

func normalizeFilter(query ResidentFilterQuery) ResidentFilterQuery {
	query.FullName = strings.TrimSpace(query.FullName)
	query.Username = strings.TrimSpace(query.Username)
	query.Role = strings.TrimSpace(query.Role)
	if strings.EqualFold(strings.TrimSpace(query.FilterLogic), "OR") {
		query.FilterLogic = "OR"
	} else {
		query.FilterLogic = "AND"
	}
	query.ApartmentNumbers = uniqueNonEmpty(query.ApartmentNumbers)
	query.ResidentStatuses = filterResidentStatuses(uniqueNonEmpty(query.ResidentStatuses))
	query.Floors = uniqueInt32(query.Floors)
	return query
}

func filterResidentStatuses(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		if _, ok := validResidentStatus[value]; ok {
			result = append(result, value)
		}
	}
	return result
}

func uniqueNonEmpty(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; ok {
			continue
		}
		seen[trimmed] = struct{}{}
		result = append(result, trimmed)
	}
	return result
}

func uniqueInt32(values []int32) []int32 {
	seen := make(map[int32]struct{}, len(values))
	result := make([]int32, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func toResidentView(resident model.Resident) ResidentView {
	apartmentNumbers := resident.ApartmentNumbers
	if apartmentNumbers == nil {
		apartmentNumbers = []string{}
	}
	return ResidentView{
		ID:               resident.ID,
		FullName:         resident.FullName,
		Email:            resident.Email,
		Phone:            resident.Phone,
		Age:              resident.Age,
		Gender:           resident.Gender,
		ApartmentNumbers: apartmentNumbers,
		Role:             resident.Role,
		Status:           resident.Status,
	}
}

func occupantIDs(occupants []model.Occupant) []int64 {
	seen := make(map[int64]struct{}, len(occupants))
	ids := make([]int64, 0, len(occupants))
	for _, occupant := range occupants {
		if occupant.ResidentID <= 0 {
			continue
		}
		if _, ok := seen[occupant.ResidentID]; ok {
			continue
		}
		seen[occupant.ResidentID] = struct{}{}
		ids = append(ids, occupant.ResidentID)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

func containsString(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

func hasOccupant(occupants []model.Occupant, residentID int64) bool {
	for _, occupant := range occupants {
		if occupant.ResidentID == residentID {
			return true
		}
	}
	return false
}

func usersByResidentID(users []model.User) map[int64]model.User {
	result := make(map[int64]model.User, len(users))
	for _, user := range users {
		if user.ResidentID == nil || *user.ResidentID <= 0 {
			continue
		}
		if _, exists := result[*user.ResidentID]; !exists {
			result[*user.ResidentID] = user
		}
	}
	return result
}

func intersects(values, wanted []string) bool {
	if len(values) == 0 || len(wanted) == 0 {
		return false
	}
	set := make(map[string]struct{}, len(wanted))
	for _, value := range wanted {
		set[value] = struct{}{}
	}
	for _, value := range values {
		if _, ok := set[value]; ok {
			return true
		}
	}
	return false
}

func intersectsSet(values []string, set map[string]struct{}) bool {
	if set == nil {
		return false
	}
	for _, value := range values {
		if _, ok := set[value]; ok {
			return true
		}
	}
	return false
}

func sortResidents(residents []model.Resident) {
	sort.Slice(residents, func(i, j int) bool { return residents[i].ID < residents[j].ID })
}
