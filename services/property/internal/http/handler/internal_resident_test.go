package handler_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"testing"

	domain "github.com/qtuanph-devops/qlnt-platform/services/property/internal/domain/occupancy"
	"github.com/qtuanph-devops/qlnt-platform/services/property/internal/http/handler"
)

func TestInternalListResidentApartments(t *testing.T) {
	repository := newFakeOccupancyRepository()
	repository.addApartment(3, "A0003", "RENT")
	repository.addApartment(1, "A0001", "VACANT")
	repository.addApartment(2, "A0002", "OCCUPIED")
	repository.addResident(101, "Nguyễn Văn An")
	repository.setActive(3, 101)
	repository.setActive(1, 101)
	router := newInternalTestRouter(t, repository)

	recorder := performInternalRequest(t, router, http.MethodGet, "/internal/v1/residents/101/apartments", "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}

	var items []handler.InternalResidentApartment
	if err := json.Unmarshal(recorder.Body.Bytes(), &items); err != nil {
		t.Fatalf("decode apartments: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("len = %d, want 2", len(items))
	}
	if items[0].ApartmentID != 1 || items[1].ApartmentID != 3 {
		t.Fatalf("apartments not sorted by id: %+v", items)
	}
	if items[0].Status == nil || *items[0].Status != "VACANT" {
		t.Fatalf("status = %v, want VACANT", items[0].Status)
	}

	missing := performInternalRequest(t, router, http.MethodGet, "/internal/v1/residents/999/apartments", "")
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing status = %d, want 404; body=%s", missing.Code, missing.Body.String())
	}
	if message := decodeInternalError(t, missing); message != "not found" {
		t.Fatalf("error = %q, want not found", message)
	}
}

func TestInternalSyncResidentApartments(t *testing.T) {
	repository := newFakeOccupancyRepository()
	repository.addApartment(1, "A0001", "VACANT")
	repository.addApartment(2, "A0002", "RENT")
	repository.addApartment(3, "A0003", "RENT")
	repository.addResident(101, "Nguyễn Văn An")
	repository.addResident(102, "Trần Thị Bình")
	repository.setActive(2, 102)
	repository.setActive(3, 101)
	router := newInternalTestRouter(t, repository)

	body := `{"apartmentNumbers":["A0002","A0001"]}`
	recorder := performInternalRequest(t, router, http.MethodPut, "/internal/v1/residents/101/apartments", body)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}

	var response handler.SyncResidentApartmentsResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !reflect.DeepEqual(response.Added, []string{"A0001", "A0002"}) {
		t.Fatalf("added = %v", response.Added)
	}
	if !reflect.DeepEqual(response.Removed, []string{"A0003"}) {
		t.Fatalf("removed = %v", response.Removed)
	}
	if !reflect.DeepEqual(response.FirstOccupancyApartmentNumbers, []string{"A0001"}) {
		t.Fatalf("firstOccupancy = %v", response.FirstOccupancyApartmentNumbers)
	}

	if repository.apartments[1].Status == nil || *repository.apartments[1].Status != "RENT" {
		t.Fatalf("A0001 status = %v, want RENT", repository.apartments[1].Status)
	}
	if repository.apartments[3].Status == nil || *repository.apartments[3].Status != "VACANT" {
		t.Fatalf("A0003 status = %v, want VACANT", repository.apartments[3].Status)
	}
	if !repository.active[1][101] || !repository.active[2][101] || repository.active[3][101] {
		t.Fatalf("unexpected active sets after sync: %+v", repository.active)
	}

	repeat := performInternalRequest(t, router, http.MethodPut, "/internal/v1/residents/101/apartments", body)
	if repeat.Code != http.StatusOK {
		t.Fatalf("repeat status = %d, want 200", repeat.Code)
	}
	var repeatResponse handler.SyncResidentApartmentsResponse
	if err := json.Unmarshal(repeat.Body.Bytes(), &repeatResponse); err != nil {
		t.Fatalf("decode repeat response: %v", err)
	}
	if len(repeatResponse.Added) != 0 || len(repeatResponse.Removed) != 0 ||
		len(repeatResponse.FirstOccupancyApartmentNumbers) != 0 {
		t.Fatalf("repeat response is not empty: %+v", repeatResponse)
	}
}

func TestInternalSyncResidentApartmentsUnknownNumberIsAtomic(t *testing.T) {
	repository := newFakeOccupancyRepository()
	repository.addApartment(1, "A0001", "RENT")
	repository.addResident(101, "Nguyễn Văn An")
	repository.setActive(1, 101)
	router := newInternalTestRouter(t, repository)

	recorder := performInternalRequest(t, router, http.MethodPut,
		"/internal/v1/residents/101/apartments", `{"apartmentNumbers":["A9999"]}`)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", recorder.Code, recorder.Body.String())
	}
	if message := decodeInternalError(t, recorder); message != "apartment not found: A9999" {
		t.Fatalf("error = %q", message)
	}

	if !repository.active[1][101] {
		t.Fatalf("partial update removed A0001 occupancy")
	}
	if repository.apartments[1].Status == nil || *repository.apartments[1].Status != "RENT" {
		t.Fatalf("A0001 status changed to %v", repository.apartments[1].Status)
	}
}

func TestInternalSyncResidentApartmentsEmptySetRemovesAll(t *testing.T) {
	repository := newFakeOccupancyRepository()
	repository.addApartment(1, "A0001", "RENT")
	repository.addApartment(2, "A0002", "OCCUPIED")
	repository.addResident(101, "Nguyễn Văn An")
	repository.setActive(1, 101)
	repository.setActive(2, 101)
	router := newInternalTestRouter(t, repository)

	recorder := performInternalRequest(t, router, http.MethodPut,
		"/internal/v1/residents/101/apartments", `{"apartmentNumbers":[]}`)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}

	var response handler.SyncResidentApartmentsResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !reflect.DeepEqual(response.Removed, []string{"A0001", "A0002"}) {
		t.Fatalf("removed = %v", response.Removed)
	}
	if len(response.Added) != 0 {
		t.Fatalf("added = %v", response.Added)
	}
	if repository.apartments[1].Status == nil || *repository.apartments[1].Status != "VACANT" {
		t.Fatalf("A0001 status = %v, want VACANT", repository.apartments[1].Status)
	}
	if repository.apartments[2].Status == nil || *repository.apartments[2].Status != "OCCUPIED" {
		t.Fatalf("A0002 status = %v, want OCCUPIED", repository.apartments[2].Status)
	}
}

func TestInternalSyncResidentApartmentsMissingResident(t *testing.T) {
	repository := newFakeOccupancyRepository()
	router := newInternalTestRouter(t, repository)

	recorder := performInternalRequest(t, router, http.MethodPut,
		"/internal/v1/residents/999/apartments", `{"apartmentNumbers":[]}`)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestInternalUpsertResidentProjection(t *testing.T) {
	repository := newFakeOccupancyRepository()
	router := newInternalTestRouter(t, repository)

	body := `{
		"residentId": 5,
		"fullName": "Nguyễn Văn An",
		"email": "an.nguyen@example.com",
		"phone": "0901000001",
		"age": 35,
		"gender": "MALE",
		"status": "THUONGTRU",
		"role": "RESIDENT"
	}`
	recorder := performInternalRequest(t, router, http.MethodPut,
		"/internal/v1/residents/5/projection", body)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204; body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder.Body.Len() != 0 {
		t.Fatalf("body = %q, want empty", recorder.Body.String())
	}
	if repository.upsertProjectionCalls != 1 {
		t.Fatalf("upsert calls = %d, want 1", repository.upsertProjectionCalls)
	}

	projection := repository.lastProjection
	if projection == nil {
		t.Fatal("projection was not stored")
	}
	if projection.ResidentID != 5 || projection.FullName != "Nguyễn Văn An" {
		t.Fatalf("projection = %+v", projection)
	}
	if projection.Email == nil || *projection.Email != "an.nguyen@example.com" {
		t.Fatalf("email = %v", projection.Email)
	}
	if projection.Age == nil || *projection.Age != 35 {
		t.Fatalf("age = %v", projection.Age)
	}
	if projection.Role == nil || *projection.Role != "RESIDENT" {
		t.Fatalf("role = %v", projection.Role)
	}
}

func TestInternalUpsertResidentProjectionPathMismatch(t *testing.T) {
	repository := newFakeOccupancyRepository()
	router := newInternalTestRouter(t, repository)

	recorder := performInternalRequest(t, router, http.MethodPut,
		"/internal/v1/residents/5/projection", `{"residentId":7,"fullName":"Nguyễn Văn An","email":"an@example.com","role":"RESIDENT"}`)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", recorder.Code, recorder.Body.String())
	}
	if message := decodeInternalError(t, recorder); message != "residentId does not match path" {
		t.Fatalf("error = %q", message)
	}
	if repository.upsertProjectionCalls != 0 {
		t.Fatalf("upsert calls = %d, want 0", repository.upsertProjectionCalls)
	}
}

func TestInternalUpsertResidentProjectionRejectsBlankFullName(t *testing.T) {
	repository := newFakeOccupancyRepository()
	router := newInternalTestRouter(t, repository)

	recorder := performInternalRequest(t, router, http.MethodPut,
		"/internal/v1/residents/5/projection", `{"residentId":5,"fullName":"   ","email":"an@example.com","role":"RESIDENT"}`)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", recorder.Code, recorder.Body.String())
	}
	if repository.upsertProjectionCalls != 0 {
		t.Fatalf("upsert calls = %d, want 0", repository.upsertProjectionCalls)
	}
}

func TestInternalUpsertResidentProjectionRepositoryError(t *testing.T) {
	repository := newFakeOccupancyRepository()
	repository.upsertProjectionErr = errors.New("boom")
	router := newInternalTestRouter(t, repository)

	recorder := performInternalRequest(t, router, http.MethodPut,
		"/internal/v1/residents/5/projection", `{"residentId":5,"fullName":"Nguyễn Văn An","email":"an@example.com","role":"RESIDENT"}`)
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500; body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestInternalDeleteResidentProjectionIsIdempotent(t *testing.T) {
	repository := newFakeOccupancyRepository()
	router := newInternalTestRouter(t, repository)

	first := performInternalRequest(t, router, http.MethodDelete, "/internal/v1/residents/5/projection", "")
	if first.Code != http.StatusNoContent {
		t.Fatalf("first status = %d, want 204; body=%s", first.Code, first.Body.String())
	}
	if first.Body.Len() != 0 {
		t.Fatalf("first body = %q, want empty", first.Body.String())
	}

	second := performInternalRequest(t, router, http.MethodDelete, "/internal/v1/residents/5/projection", "")
	if second.Code != http.StatusNoContent {
		t.Fatalf("second status = %d, want 204", second.Code)
	}
	if repository.deleteProjectionCalls != 2 {
		t.Fatalf("delete calls = %d, want 2", repository.deleteProjectionCalls)
	}
	if repository.lastDeletedResident != 5 {
		t.Fatalf("deleted resident = %d, want 5", repository.lastDeletedResident)
	}
}

func TestInternalDeleteResidentProjectionDoesNotTouchOccupancy(t *testing.T) {
	repository := newFakeOccupancyRepository()
	repository.addApartment(1, "A0001", "RENT")
	repository.addResident(5, "Nguyễn Văn An")
	repository.setActive(1, 5)
	router := newInternalTestRouter(t, repository)

	recorder := performInternalRequest(t, router, http.MethodDelete, "/internal/v1/residents/5/projection", "")
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", recorder.Code)
	}
	if !repository.active[1][5] {
		t.Fatalf("delete projection removed occupancy")
	}
	if _, ok := repository.residents[5]; ok {
		t.Fatalf("projection still present")
	}
}

func TestInternalSyncFirstOccupancyReturnsPendingOccupancy(t *testing.T) {
	repository := newFakeOccupancyRepository()
	repository.addApartment(1, "A0001", "VACANT")
	repository.addResident(101, "Nguyễn Văn An")
	router := newInternalTestRouter(t, repository)

	recorder := performInternalRequest(t, router, http.MethodPut,
		"/internal/v1/residents/101/apartments", `{"apartmentNumbers":["A0001"]}`)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", recorder.Code, recorder.Body.String())
	}

	var response handler.SyncResidentApartmentsResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !reflect.DeepEqual(response.FirstOccupancyApartmentNumbers, []string{"A0001"}) {
		t.Fatalf("firstOccupancyApartmentNumbers = %v, want [A0001]", response.FirstOccupancyApartmentNumbers)
	}
	if len(response.FirstOccupancy) != 1 {
		t.Fatalf("firstOccupancy = %+v, want one entry", response.FirstOccupancy)
	}
	entry := response.FirstOccupancy[0]
	if entry.ApartmentNumber != "A0001" {
		t.Fatalf("apartmentNumber = %q, want A0001", entry.ApartmentNumber)
	}
	if entry.OccupancyID <= 0 || entry.OccupancyID != repository.occupancyIDOf(1, 101) {
		t.Fatalf("occupancyId = %d, want %d", entry.OccupancyID, repository.occupancyIDOf(1, 101))
	}
	if got := repository.billingStatusOf(1, 101); got != domain.BillingStatusPending {
		t.Fatalf("billing status = %q, want PENDING", got)
	}
}

func TestInternalSyncSecondOccupantIsDoneAndNotPending(t *testing.T) {
	repository := newFakeOccupancyRepository()
	repository.addApartment(1, "A0001", "VACANT")
	repository.addResident(101, "Nguyễn Văn An")
	repository.addResident(102, "Trần Thị Bình")
	router := newInternalTestRouter(t, repository)

	firstOccupant := performInternalRequest(t, router, http.MethodPut,
		"/internal/v1/residents/101/apartments", `{"apartmentNumbers":["A0001"]}`)
	if firstOccupant.Code != http.StatusOK {
		t.Fatalf("first occupant status = %d, want 200", firstOccupant.Code)
	}

	secondOccupant := performInternalRequest(t, router, http.MethodPut,
		"/internal/v1/residents/102/apartments", `{"apartmentNumbers":["A0001"]}`)
	if secondOccupant.Code != http.StatusOK {
		t.Fatalf("second occupant status = %d, want 200", secondOccupant.Code)
	}

	var response handler.SyncResidentApartmentsResponse
	if err := json.Unmarshal(secondOccupant.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode second occupant response: %v", err)
	}
	if len(response.FirstOccupancyApartmentNumbers) != 0 {
		t.Fatalf("firstOccupancyApartmentNumbers = %v, want empty", response.FirstOccupancyApartmentNumbers)
	}
	if len(response.FirstOccupancy) != 0 {
		t.Fatalf("firstOccupancy = %+v, want empty", response.FirstOccupancy)
	}
	if got := repository.billingStatusOf(1, 102); got != domain.BillingStatusDone {
		t.Fatalf("second occupant billing status = %q, want DONE", got)
	}
}

func TestInternalSyncRetryReturnsSamePendingOccupancy(t *testing.T) {
	repository := newFakeOccupancyRepository()
	repository.addApartment(1, "A0001", "VACANT")
	repository.addResident(101, "Nguyễn Văn An")
	router := newInternalTestRouter(t, repository)

	body := `{"apartmentNumbers":["A0001"]}`
	first := performInternalRequest(t, router, http.MethodPut, "/internal/v1/residents/101/apartments", body)
	if first.Code != http.StatusOK {
		t.Fatalf("first status = %d, want 200", first.Code)
	}
	var firstResponse handler.SyncResidentApartmentsResponse
	if err := json.Unmarshal(first.Body.Bytes(), &firstResponse); err != nil {
		t.Fatalf("decode first response: %v", err)
	}
	if len(firstResponse.FirstOccupancy) != 1 {
		t.Fatalf("first firstOccupancy = %+v, want one entry", firstResponse.FirstOccupancy)
	}

	retry := performInternalRequest(t, router, http.MethodPut, "/internal/v1/residents/101/apartments", body)
	if retry.Code != http.StatusOK {
		t.Fatalf("retry status = %d, want 200", retry.Code)
	}
	var retryResponse handler.SyncResidentApartmentsResponse
	if err := json.Unmarshal(retry.Body.Bytes(), &retryResponse); err != nil {
		t.Fatalf("decode retry response: %v", err)
	}
	if len(retryResponse.Added) != 0 || len(retryResponse.Removed) != 0 {
		t.Fatalf("retry diff is not empty: %+v", retryResponse)
	}
	if len(retryResponse.FirstOccupancyApartmentNumbers) != 0 {
		t.Fatalf("retry firstOccupancyApartmentNumbers = %v, want empty",
			retryResponse.FirstOccupancyApartmentNumbers)
	}
	if !reflect.DeepEqual(retryResponse.FirstOccupancy, firstResponse.FirstOccupancy) {
		t.Fatalf("retry firstOccupancy = %+v, want %+v",
			retryResponse.FirstOccupancy, firstResponse.FirstOccupancy)
	}
}

func TestInternalCompleteBillingClearsPendingSignal(t *testing.T) {
	repository := newFakeOccupancyRepository()
	repository.addApartment(1, "A0001", "VACANT")
	repository.addResident(101, "Nguyễn Văn An")
	router := newInternalTestRouter(t, repository)

	body := `{"apartmentNumbers":["A0001"]}`
	if recorder := performInternalRequest(t, router, http.MethodPut,
		"/internal/v1/residents/101/apartments", body); recorder.Code != http.StatusOK {
		t.Fatalf("sync status = %d, want 200", recorder.Code)
	}

	complete := performInternalRequest(t, router, http.MethodPost,
		"/internal/v1/residents/101/apartments/A0001/billing-complete", "")
	if complete.Code != http.StatusNoContent {
		t.Fatalf("billing-complete status = %d, want 204; body=%s", complete.Code, complete.Body.String())
	}
	if complete.Body.Len() != 0 {
		t.Fatalf("billing-complete body = %q, want empty", complete.Body.String())
	}
	if got := repository.billingStatusOf(1, 101); got != domain.BillingStatusDone {
		t.Fatalf("billing status after complete = %q, want DONE", got)
	}
	if repository.lastMarkBillingResidentID != 101 || repository.lastMarkBillingApartmentNumber != "A0001" {
		t.Fatalf("billing-complete called with resident %d apartment %q",
			repository.lastMarkBillingResidentID, repository.lastMarkBillingApartmentNumber)
	}

	synced := performInternalRequest(t, router, http.MethodPut,
		"/internal/v1/residents/101/apartments", body)
	if synced.Code != http.StatusOK {
		t.Fatalf("post-complete sync status = %d, want 200", synced.Code)
	}
	var response handler.SyncResidentApartmentsResponse
	if err := json.Unmarshal(synced.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode post-complete response: %v", err)
	}
	if len(response.FirstOccupancy) != 0 {
		t.Fatalf("firstOccupancy after complete = %+v, want empty", response.FirstOccupancy)
	}

	again := performInternalRequest(t, router, http.MethodPost,
		"/internal/v1/residents/101/apartments/A0001/billing-complete", "")
	if again.Code != http.StatusNoContent {
		t.Fatalf("idempotent billing-complete status = %d, want 204", again.Code)
	}
	if repository.markBillingCompleteCalls != 2 {
		t.Fatalf("billing-complete calls = %d, want 2", repository.markBillingCompleteCalls)
	}
}

func TestInternalSyncDoesNotResetBillingComplete(t *testing.T) {
	repository := newFakeOccupancyRepository()
	repository.addApartment(1, "A0001", "VACANT")
	repository.addApartment(2, "A0002", "VACANT")
	repository.addResident(101, "Nguyễn Văn An")
	router := newInternalTestRouter(t, repository)

	if recorder := performInternalRequest(t, router, http.MethodPut,
		"/internal/v1/residents/101/apartments", `{"apartmentNumbers":["A0001"]}`); recorder.Code != http.StatusOK {
		t.Fatalf("first sync status = %d, want 200", recorder.Code)
	}
	if recorder := performInternalRequest(t, router, http.MethodPost,
		"/internal/v1/residents/101/apartments/A0001/billing-complete", ""); recorder.Code != http.StatusNoContent {
		t.Fatalf("billing-complete status = %d, want 204", recorder.Code)
	}

	recorder := performInternalRequest(t, router, http.MethodPut,
		"/internal/v1/residents/101/apartments", `{"apartmentNumbers":["A0001","A0002"]}`)
	if recorder.Code != http.StatusOK {
		t.Fatalf("second sync status = %d, want 200", recorder.Code)
	}
	var response handler.SyncResidentApartmentsResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode second sync response: %v", err)
	}
	if !reflect.DeepEqual(response.FirstOccupancyApartmentNumbers, []string{"A0002"}) {
		t.Fatalf("firstOccupancyApartmentNumbers = %v, want [A0002]", response.FirstOccupancyApartmentNumbers)
	}
	if len(response.FirstOccupancy) != 1 || response.FirstOccupancy[0].ApartmentNumber != "A0002" {
		t.Fatalf("firstOccupancy = %+v, want only A0002", response.FirstOccupancy)
	}
	if got := repository.billingStatusOf(1, 101); got != domain.BillingStatusDone {
		t.Fatalf("A0001 billing status = %q, want DONE", got)
	}
	if got := repository.billingStatusOf(2, 101); got != domain.BillingStatusPending {
		t.Fatalf("A0002 billing status = %q, want PENDING", got)
	}
}

func TestInternalCompleteBillingWithoutActiveOccupancy(t *testing.T) {
	repository := newFakeOccupancyRepository()
	repository.addApartment(1, "A0001", "RENT")
	repository.addResident(101, "Nguyễn Văn An")
	router := newInternalTestRouter(t, repository)

	recorder := performInternalRequest(t, router, http.MethodPost,
		"/internal/v1/residents/101/apartments/A0001/billing-complete", "")
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body=%s", recorder.Code, recorder.Body.String())
	}
	if message := decodeInternalError(t, recorder); message != "not found" {
		t.Fatalf("error = %q, want not found", message)
	}
}

func TestInternalCompleteBillingInvalidResidentID(t *testing.T) {
	repository := newFakeOccupancyRepository()
	router := newInternalTestRouter(t, repository)

	recorder := performInternalRequest(t, router, http.MethodPost,
		"/internal/v1/residents/0/apartments/A0001/billing-complete", "")
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", recorder.Code, recorder.Body.String())
	}
	if repository.markBillingCompleteCalls != 0 {
		t.Fatalf("billing-complete calls = %d, want 0", repository.markBillingCompleteCalls)
	}
}
