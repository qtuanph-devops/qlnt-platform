package notification

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

type manualCall struct {
	message     string
	residentIDs []int64
}

type completeCall struct {
	adminUsername string
	createdAt     time.Time
	message       string
	residentIDs   []int64
	now           time.Time
}

type fakeStore struct {
	notifications []Notification
	manual        []ManualNotification
	batches       map[string]NotificationBatch

	manualCalls   []manualCall
	completeCalls []completeCall
	upsertedIDs   []int64
	upsertedAt    time.Time
	upsertedAdmin string

	listErr       error
	createErr     error
	manualErr     error
	completeErr   error
	deadLetterErr error
	batchErr      error
	markReadErr   error
	deleteErr     error
	lastCreate    CreateNotificationInput
	idempotentNew bool
	deadLetters   []DeadLetter
}

func (f *fakeStore) CreateNotificationIdempotent(
	_ context.Context,
	input CreateNotificationInput,
) (Notification, bool, error) {
	f.lastCreate = input
	if f.createErr != nil {
		return Notification{}, false, f.createErr
	}
	return Notification{ID: 1, ResidentID: input.ResidentID, Message: input.Message}, f.idempotentNew, nil
}

func (f *fakeStore) CreateManual(
	_ context.Context,
	message string,
	residentIDs []int64,
) (ManualNotification, error) {
	f.manualCalls = append(f.manualCalls, manualCall{message: message, residentIDs: residentIDs})
	if f.manualErr != nil {
		return ManualNotification{}, f.manualErr
	}
	return ManualNotification{ID: 1, Message: message, ResidentIDs: residentIDs}, nil
}

func (f *fakeStore) CompleteBatch(
	_ context.Context,
	batch NotificationBatch,
	message string,
	residentIDs []int64,
	now time.Time,
) error {
	f.completeCalls = append(f.completeCalls, completeCall{
		adminUsername: batch.AdminUsername,
		createdAt:     batch.CreatedAt,
		message:       message,
		residentIDs:   residentIDs,
		now:           now,
	})
	return f.completeErr
}

func (f *fakeStore) RecordDeadLetter(_ context.Context, deadLetter DeadLetter) error {
	f.deadLetters = append(f.deadLetters, deadLetter)
	return f.deadLetterErr
}

func (f *fakeStore) ListManual(context.Context) ([]ManualNotification, error) {
	return f.manual, f.listErr
}

func (f *fakeStore) ListByResident(_ context.Context, residentID int64) ([]Notification, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	items := make([]Notification, 0, len(f.notifications))
	for _, item := range f.notifications {
		if item.ResidentID == residentID {
			items = append(items, item)
		}
	}
	return items, nil
}

func (f *fakeStore) MarkAllRead(context.Context, int64) error {
	return nil
}

func (f *fakeStore) MarkRead(context.Context, int64, int64) error {
	return f.markReadErr
}

func (f *fakeStore) Delete(context.Context, int64, int64) error {
	return f.deleteErr
}

func (f *fakeStore) UpsertBatch(
	_ context.Context,
	adminUsername string,
	userIDs []int64,
	expiresAt time.Time,
) error {
	f.upsertedAdmin = adminUsername
	f.upsertedIDs = append([]int64(nil), userIDs...)
	f.upsertedAt = expiresAt
	return nil
}

func (f *fakeStore) GetActiveBatch(
	_ context.Context,
	adminUsername string,
	_ time.Time,
) (*NotificationBatch, error) {
	if f.batchErr != nil {
		return nil, f.batchErr
	}
	batch, ok := f.batches[adminUsername]
	if !ok {
		return nil, ErrBatchNotFound
	}
	return &batch, nil
}

type fakeIdentity struct {
	byUsername   map[string]*User
	byID         map[int64]*User
	errByID      error
	residentIDs  map[int64]bool
	errResidents error
}

func (f *fakeIdentity) FindUserByUsername(_ context.Context, username string) (*User, error) {
	user, ok := f.byUsername[username]
	if !ok {
		return nil, ErrUserNotFound
	}
	return user, nil
}

func (f *fakeIdentity) FindUserByID(_ context.Context, userID int64) (*User, error) {
	if f.errByID != nil {
		return nil, f.errByID
	}
	user, ok := f.byID[userID]
	if !ok {
		return nil, ErrUserNotFound
	}
	return user, nil
}

func (f *fakeIdentity) ResidentsByIDs(_ context.Context, residentIDs []int64) ([]int64, error) {
	if f.errResidents != nil {
		return nil, f.errResidents
	}
	if f.residentIDs == nil {
		return append([]int64(nil), residentIDs...), nil
	}
	found := make([]int64, 0, len(residentIDs))
	for _, residentID := range residentIDs {
		if f.residentIDs[residentID] {
			found = append(found, residentID)
		}
	}
	return found, nil
}

func int64Ptr(value int64) *int64 { return &value }

func TestCheckSplitsInboxAndCountsUnread(t *testing.T) {
	store := &fakeStore{notifications: []Notification{
		{ID: 3, ResidentID: 7, Message: "new", CreatedAt: time.Now().UTC()},
		{ID: 2, ResidentID: 7, Message: "old", IsRead: true, CreatedAt: time.Now().UTC()},
		{ID: 9, ResidentID: 8, Message: "someone else"},
	}}
	identity := &fakeIdentity{byUsername: map[string]*User{
		"alice": {ID: 1, Name: "alice", ResidentID: int64Ptr(7)},
	}}
	service := NewService(store, identity)

	result, err := service.Check(context.Background(), "alice")
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if result.Count != 1 {
		t.Fatalf("count = %d, want 1", result.Count)
	}
	if len(result.Unread) != 1 || result.Unread[0].ID != 3 {
		t.Fatalf("unread = %+v", result.Unread)
	}
	if len(result.Read) != 1 || result.Read[0].ID != 2 {
		t.Fatalf("read = %+v", result.Read)
	}
}

func TestCheckWithoutResidentReturnsEmptyLists(t *testing.T) {
	store := &fakeStore{}
	identity := &fakeIdentity{byUsername: map[string]*User{
		"admin": {ID: 1, Name: "admin"},
	}}
	service := NewService(store, identity)

	result, err := service.Check(context.Background(), "admin")
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if result.Count != 0 || result.Unread == nil || result.Read == nil {
		t.Fatalf("result = %+v, want non-nil empty lists", result)
	}
	if len(result.Unread) != 0 || len(result.Read) != 0 {
		t.Fatalf("lists are not empty: %+v", result)
	}
}

func TestCheckTreatsUnknownUserAsEmptyInbox(t *testing.T) {
	service := NewService(&fakeStore{}, &fakeIdentity{})

	result, err := service.Check(context.Background(), "ghost")
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if result.Count != 0 || len(result.Unread) != 0 || len(result.Read) != 0 {
		t.Fatalf("result = %+v, want empty", result)
	}
}

func TestSendManualCreatesAudience(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store, &fakeIdentity{})

	result, err := service.SendManual(context.Background(), SendManualInput{
		ResidentIDs: []int64{4, 5},
		Message:     "  Hello  ",
	})
	if err != nil {
		t.Fatalf("send manual: %v", err)
	}
	if result.ResidentCount != 2 {
		t.Fatalf("count = %d, want 2", result.ResidentCount)
	}
	if len(result.FailedUsers) != 0 || len(result.FailedResidents) != 0 {
		t.Fatalf("failed = %+v", result)
	}
	if len(store.manualCalls) != 1 {
		t.Fatalf("manual calls = %d, want 1", len(store.manualCalls))
	}
	if store.manualCalls[0].message != "Hello" {
		t.Fatalf("message = %q", store.manualCalls[0].message)
	}
	if !reflect.DeepEqual(store.manualCalls[0].residentIDs, []int64{4, 5}) {
		t.Fatalf("resident ids = %v", store.manualCalls[0].residentIDs)
	}
}

func TestSendManualSkipsMissingDirectResidents(t *testing.T) {
	store := &fakeStore{}
	identity := &fakeIdentity{residentIDs: map[int64]bool{4: true, 5: false, 6: true}}
	service := NewService(store, identity)

	result, err := service.SendManual(context.Background(), SendManualInput{
		ResidentIDs: []int64{4, 5, 6},
		Message:     "Hello",
	})
	if err != nil {
		t.Fatalf("send manual: %v", err)
	}
	if result.ResidentCount != 2 {
		t.Fatalf("count = %d, want 2", result.ResidentCount)
	}
	if got := result.FailedResidents["5"]; got != "resident not found" {
		t.Fatalf("failedResidents[5] = %q", got)
	}
	if len(result.FailedResidents) != 1 {
		t.Fatalf("failed residents = %v", result.FailedResidents)
	}
	if !reflect.DeepEqual(store.manualCalls[0].residentIDs, []int64{4, 6}) {
		t.Fatalf("resident ids = %v", store.manualCalls[0].residentIDs)
	}
}

func TestSendManualAllInvalidResidentsCreatesNothing(t *testing.T) {
	store := &fakeStore{}
	identity := &fakeIdentity{residentIDs: map[int64]bool{}}
	service := NewService(store, identity)

	result, err := service.SendManual(context.Background(), SendManualInput{
		ResidentIDs: []int64{4, 5},
		Message:     "Hello",
	})
	if err != nil {
		t.Fatalf("send manual: %v", err)
	}
	if result.ResidentCount != 0 {
		t.Fatalf("count = %d, want 0", result.ResidentCount)
	}
	if len(result.FailedResidents) != 2 {
		t.Fatalf("failed residents = %v", result.FailedResidents)
	}
	if len(store.manualCalls) != 0 {
		t.Fatalf("manual calls = %d, want 0", len(store.manualCalls))
	}
}

func TestSendManualFailsWhenResidentValidationIsUnavailable(t *testing.T) {
	store := &fakeStore{}
	identity := &fakeIdentity{errResidents: ErrIdentityUnavailable}
	service := NewService(store, identity)

	_, err := service.SendManual(context.Background(), SendManualInput{
		ResidentIDs: []int64{4},
		Message:     "Hello",
	})
	if !errors.Is(err, ErrIdentityUnavailable) {
		t.Fatalf("err = %v, want ErrIdentityUnavailable", err)
	}
	if len(store.manualCalls) != 0 {
		t.Fatal("no notification may be created when resident validation fails")
	}
}

func TestSendManualResolvesUserIDs(t *testing.T) {
	store := &fakeStore{}
	identity := &fakeIdentity{byID: map[int64]*User{
		1: {ID: 1, Name: "alice", ResidentID: int64Ptr(10)},
		2: {ID: 2, Name: "bob", ResidentID: int64Ptr(20)},
	}}
	service := NewService(store, identity)

	result, err := service.SendManual(context.Background(), SendManualInput{
		UserIDs: []int64{1, 2},
		Message: "Hello",
	})
	if err != nil {
		t.Fatalf("send manual: %v", err)
	}
	if result.ResidentCount != 2 {
		t.Fatalf("count = %d, want 2", result.ResidentCount)
	}
	if len(result.FailedUsers) != 0 {
		t.Fatalf("failed users = %v", result.FailedUsers)
	}
	if len(store.manualCalls) != 1 {
		t.Fatalf("manual calls = %d, want 1", len(store.manualCalls))
	}
	if !reflect.DeepEqual(store.manualCalls[0].residentIDs, []int64{10, 20}) {
		t.Fatalf("resident ids = %v", store.manualCalls[0].residentIDs)
	}
}

func TestSendManualSkipsUsersWithoutResident(t *testing.T) {
	store := &fakeStore{}
	identity := &fakeIdentity{byID: map[int64]*User{
		1: {ID: 1, Name: "alice", ResidentID: int64Ptr(10)},
		2: {ID: 2, Name: "bob"},
	}}
	service := NewService(store, identity)

	result, err := service.SendManual(context.Background(), SendManualInput{
		UserIDs: []int64{1, 2, 3},
		Message: "Hello",
	})
	if err != nil {
		t.Fatalf("send manual: %v", err)
	}
	if result.ResidentCount != 1 {
		t.Fatalf("count = %d, want 1", result.ResidentCount)
	}
	if got := result.FailedUsers["2"]; got != "bob" {
		t.Fatalf("failedUsers[2] = %q, want bob", got)
	}
	if got := result.FailedUsers["3"]; got != "User ID: 3" {
		t.Fatalf("failedUsers[3] = %q", got)
	}
	if len(result.FailedUsers) != 2 {
		t.Fatalf("failed users = %v", result.FailedUsers)
	}
	if !reflect.DeepEqual(store.manualCalls[0].residentIDs, []int64{10}) {
		t.Fatalf("resident ids = %v", store.manualCalls[0].residentIDs)
	}
}

func TestSendManualMergesAndDeduplicatesAudiences(t *testing.T) {
	store := &fakeStore{}
	identity := &fakeIdentity{byID: map[int64]*User{
		1: {ID: 1, Name: "alice", ResidentID: int64Ptr(11)},
		2: {ID: 2, Name: "bob", ResidentID: int64Ptr(12)},
	}}
	service := NewService(store, identity)

	result, err := service.SendManual(context.Background(), SendManualInput{
		ResidentIDs: []int64{10, 11, 10},
		UserIDs:     []int64{1, 2, 1},
		Message:     "Hello",
	})
	if err != nil {
		t.Fatalf("send manual: %v", err)
	}
	if result.ResidentCount != 3 {
		t.Fatalf("count = %d, want 3", result.ResidentCount)
	}
	if !reflect.DeepEqual(store.manualCalls[0].residentIDs, []int64{10, 11, 12}) {
		t.Fatalf("resident ids = %v", store.manualCalls[0].residentIDs)
	}
}

func TestSendManualWithOnlySkippedUsersDoesNotCreateManualRow(t *testing.T) {
	store := &fakeStore{}
	identity := &fakeIdentity{byID: map[int64]*User{
		1: {ID: 1, Name: "bob"},
	}}
	service := NewService(store, identity)

	result, err := service.SendManual(context.Background(), SendManualInput{
		UserIDs: []int64{1},
		Message: "Hello",
	})
	if err != nil {
		t.Fatalf("send manual: %v", err)
	}
	if result.ResidentCount != 0 {
		t.Fatalf("count = %d, want 0", result.ResidentCount)
	}
	if len(store.manualCalls) != 0 {
		t.Fatalf("manual calls = %d, want 0", len(store.manualCalls))
	}
}

func TestSendManualFailsBeforeCreatingWhenUserResolutionFails(t *testing.T) {
	store := &fakeStore{}
	identity := &fakeIdentity{errByID: ErrIdentityUnavailable}
	service := NewService(store, identity)

	_, err := service.SendManual(context.Background(), SendManualInput{
		ResidentIDs: []int64{10},
		UserIDs:     []int64{1},
		Message:     "Hello",
	})
	if !errors.Is(err, ErrIdentityUnavailable) {
		t.Fatalf("err = %v, want ErrIdentityUnavailable", err)
	}
	if len(store.manualCalls) != 0 {
		t.Fatal("no notification may be created when user resolution fails")
	}
}

func TestSendManualValidatesInput(t *testing.T) {
	service := NewService(&fakeStore{}, nil)

	if _, err := service.SendManual(context.Background(), SendManualInput{Message: "hello"}); err == nil {
		t.Fatal("expected empty audience validation error")
	}
	if _, err := service.SendManual(context.Background(), SendManualInput{
		ResidentIDs: []int64{1},
		Message:     "  ",
	}); err == nil {
		t.Fatal("expected empty message validation error")
	}
	if _, err := service.SendManual(context.Background(), SendManualInput{
		ResidentIDs: []int64{1, 0},
		Message:     "hello",
	}); err == nil {
		t.Fatal("expected invalid resident id validation error")
	}
	if _, err := service.SendManual(context.Background(), SendManualInput{
		UserIDs: []int64{0},
		Message: "hello",
	}); err == nil {
		t.Fatal("expected invalid user id validation error")
	}
}

func TestPrepareBatchDeduplicatesAndExpiresAfterThirtyMinutes(t *testing.T) {
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	store := &fakeStore{}
	service := NewService(store, nil)
	service.now = func() time.Time { return now }

	if err := service.PrepareBatch(context.Background(), "admin", []int64{3, 0, 3, 2}); err != nil {
		t.Fatalf("prepare batch: %v", err)
	}
	if store.upsertedAdmin != "admin" {
		t.Fatalf("admin = %q", store.upsertedAdmin)
	}
	if !reflect.DeepEqual(store.upsertedIDs, []int64{3, 2}) {
		t.Fatalf("user ids = %v", store.upsertedIDs)
	}
	if want := now.Add(30 * time.Minute); !store.upsertedAt.Equal(want) {
		t.Fatalf("expires at = %s, want %s", store.upsertedAt, want)
	}
}

func TestPrepareBatchRejectsEmptySelection(t *testing.T) {
	service := NewService(&fakeStore{}, nil)
	if err := service.PrepareBatch(context.Background(), "admin", []int64{0}); err == nil {
		t.Fatal("expected validation error")
	}
}

func TestSendBatchSkipsUsersWithoutResident(t *testing.T) {
	store := &fakeStore{batches: map[string]NotificationBatch{
		"admin": {AdminUsername: "admin", UserIDs: []int64{1, 2, 3}},
	}}
	identity := &fakeIdentity{byID: map[int64]*User{
		1: {ID: 1, Name: "alice", ResidentID: int64Ptr(11)},
		2: {ID: 2, Name: "bob"},
	}}
	service := NewService(store, identity)

	result, err := service.SendBatch(context.Background(), "admin", "  Notice  ")
	if err != nil {
		t.Fatalf("send batch: %v", err)
	}
	if result.SuccessCount != 1 {
		t.Fatalf("success count = %d, want 1", result.SuccessCount)
	}
	if got := result.FailedUsers["2"]; got != "bob" {
		t.Fatalf("failedUsers[2] = %q, want bob", got)
	}
	if got := result.FailedUsers["3"]; got != "User ID: 3" {
		t.Fatalf("failedUsers[3] = %q", got)
	}
	if len(store.completeCalls) != 1 {
		t.Fatalf("complete calls = %d, want 1", len(store.completeCalls))
	}
	if !reflect.DeepEqual(store.completeCalls[0].residentIDs, []int64{11}) {
		t.Fatalf("resident ids = %v", store.completeCalls[0].residentIDs)
	}
	if store.completeCalls[0].message != "Notice" {
		t.Fatalf("message = %q", store.completeCalls[0].message)
	}
}

func TestSendBatchKeepsBatchWhenIdentityIsUnavailable(t *testing.T) {
	store := &fakeStore{batches: map[string]NotificationBatch{
		"admin": {AdminUsername: "admin", UserIDs: []int64{1}},
	}}
	identity := &fakeIdentity{errByID: ErrIdentityUnavailable}
	service := NewService(store, identity)

	_, err := service.SendBatch(context.Background(), "admin", "Notice")
	if !errors.Is(err, ErrIdentityUnavailable) {
		t.Fatalf("err = %v, want ErrIdentityUnavailable", err)
	}
	if len(store.completeCalls) != 0 {
		t.Fatal("batch must not be consumed when Identity is unavailable")
	}
}

func TestSendBatchRejectsMissingSelection(t *testing.T) {
	store := &fakeStore{batches: map[string]NotificationBatch{}}
	service := NewService(store, &fakeIdentity{})

	_, err := service.SendBatch(context.Background(), "admin", "Notice")
	if !errors.Is(err, ErrBatchNotFound) {
		t.Fatalf("err = %v, want ErrBatchNotFound", err)
	}
}

func TestSendBatchRejectsExpiredSelectionAtRead(t *testing.T) {
	store := &fakeStore{batches: map[string]NotificationBatch{}, batchErr: ErrBatchExpired}
	service := NewService(store, &fakeIdentity{})

	_, err := service.SendBatch(context.Background(), "admin", "Notice")
	if !errors.Is(err, ErrBatchExpired) {
		t.Fatalf("err = %v, want ErrBatchExpired", err)
	}
}

func TestSendBatchReportsExpiryDuringCompletion(t *testing.T) {
	createdAt := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	store := &fakeStore{
		batches: map[string]NotificationBatch{
			"admin": {AdminUsername: "admin", UserIDs: []int64{1}, CreatedAt: createdAt},
		},
		completeErr: ErrBatchExpired,
	}
	identity := &fakeIdentity{byID: map[int64]*User{
		1: {ID: 1, Name: "alice", ResidentID: int64Ptr(11)},
	}}
	service := NewService(store, identity)

	_, err := service.SendBatch(context.Background(), "admin", "Notice")
	if !errors.Is(err, ErrBatchExpired) {
		t.Fatalf("err = %v, want ErrBatchExpired", err)
	}
	if !store.completeCalls[0].createdAt.Equal(createdAt) {
		t.Fatalf("snapshot createdAt = %s, want %s", store.completeCalls[0].createdAt, createdAt)
	}
}

func TestSendBatchReportsReplacedBatchDuringCompletion(t *testing.T) {
	store := &fakeStore{
		batches: map[string]NotificationBatch{
			"admin": {AdminUsername: "admin", UserIDs: []int64{1}},
		},
		completeErr: ErrBatchChanged,
	}
	identity := &fakeIdentity{byID: map[int64]*User{
		1: {ID: 1, Name: "alice", ResidentID: int64Ptr(11)},
	}}
	service := NewService(store, identity)

	_, err := service.SendBatch(context.Background(), "admin", "Notice")
	if !errors.Is(err, ErrBatchChanged) {
		t.Fatalf("err = %v, want ErrBatchChanged", err)
	}
}

func TestCreateInternalValidatesAndNormalizes(t *testing.T) {
	store := &fakeStore{idempotentNew: true}
	service := NewService(store, nil)
	emptyLink := "   "
	source := "42:7"

	item, created, err := service.CreateInternal(context.Background(), CreateNotificationInput{
		ResidentID:    7,
		Message:       "  Hello  ",
		LinkHeader:    nil,
		LinkAPI:       &emptyLink,
		SourceEventID: &source,
	})
	if err != nil {
		t.Fatalf("create internal: %v", err)
	}
	if !created || item.ID != 1 {
		t.Fatalf("created = %v, item = %+v", created, item)
	}
	if store.lastCreate.Message != "Hello" || store.lastCreate.LinkAPI != nil {
		t.Fatalf("input = %+v", store.lastCreate)
	}

	missingSource := ""
	if _, _, err := service.CreateInternal(context.Background(), CreateNotificationInput{
		ResidentID:    7,
		Message:       "Hello",
		SourceEventID: &missingSource,
	}); err == nil {
		t.Fatal("expected sourceEventId validation error")
	}
}

func TestMarkReadPropagatesOwnershipError(t *testing.T) {
	store := &fakeStore{markReadErr: ErrNotFound}
	identity := &fakeIdentity{byUsername: map[string]*User{
		"alice": {ID: 1, Name: "alice", ResidentID: int64Ptr(7)},
	}}
	service := NewService(store, identity)

	if err := service.MarkRead(context.Background(), "alice", 99); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestMutationsRequireResident(t *testing.T) {
	identity := &fakeIdentity{byUsername: map[string]*User{
		"admin": {ID: 1, Name: "admin"},
	}}
	service := NewService(&fakeStore{}, identity)

	if err := service.MarkAllRead(context.Background(), "admin"); !errors.Is(err, ErrResidentNotFound) {
		t.Fatalf("mark all err = %v", err)
	}
	if err := service.Delete(context.Background(), "admin", 1); !errors.Is(err, ErrResidentNotFound) {
		t.Fatalf("delete err = %v", err)
	}
}
