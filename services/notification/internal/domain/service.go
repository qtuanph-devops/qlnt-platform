package notification

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// BatchSelectionTTL is how long an admin batch selection stays valid.
const BatchSelectionTTL = 30 * time.Minute

const (
	inboxCacheTTL      = 30 * time.Second
	manualListCacheTTL = 30 * time.Second
	userResCacheTTL    = 60 * time.Second
	manualListCacheKey = "manual-list"
)

// Cache provides optional fail-open Redis caching.
type Cache interface {
	Get(ctx context.Context, key string, dst any) bool
	Set(ctx context.Context, key string, val any, ttl time.Duration)
	Del(ctx context.Context, keys ...string)
	GetEpoch(ctx context.Context, fullKey string) string
}

// Service applies notification rules on top of a Store and the Identity
// client.
type Service struct {
	store    Store
	identity IdentityClient
	cache    Cache
	now      func() time.Time
}

// NewService creates a notification service.
func NewService(store Store, identity IdentityClient) *Service {
	return &Service{
		store:    store,
		identity: identity,
		now:      func() time.Time { return time.Now().UTC() },
	}
}

// SetCache configures optional fail-open Redis caching.
func (s *Service) SetCache(cache Cache) {
	s.cache = cache
}

func inboxKey(residentID int64) string {
	return "inbox:" + strconv.FormatInt(residentID, 10)
}

func (s *Service) invalidateInboxes(ctx context.Context, residentIDs []int64, includeManual bool) {
	if s.cache == nil {
		return
	}
	keys := make([]string, 0, len(residentIDs)+1)
	if includeManual {
		keys = append(keys, manualListCacheKey)
	}
	for _, id := range residentIDs {
		if id > 0 {
			keys = append(keys, inboxKey(id))
		}
	}
	if len(keys) > 0 {
		s.cache.Del(ctx, keys...)
	}
}

func (s *Service) storeOrError() (Store, error) {
	if s.store == nil {
		return nil, ErrRepositoryNotConfigured
	}
	return s.store, nil
}

// Check returns the current resident inbox split into unread and read items.
// A user without a resident profile receives empty lists and a zero count.
func (s *Service) Check(ctx context.Context, username string) (CheckResult, error) {
	store, err := s.storeOrError()
	if err != nil {
		return CheckResult{}, err
	}

	residentID, err := s.resolveResidentID(ctx, username)
	if err != nil {
		return CheckResult{}, err
	}

	result := CheckResult{
		Unread: make([]Notification, 0),
		Read:   make([]Notification, 0),
	}
	if residentID == nil {
		return result, nil
	}

	if s.cache != nil {
		var cached CheckResult
		if s.cache.Get(ctx, inboxKey(*residentID), &cached) {
			return cached, nil
		}
	}

	notifications, err := store.ListByResident(ctx, *residentID)
	if err != nil {
		return CheckResult{}, fmt.Errorf("list resident notifications: %w", err)
	}
	for _, item := range notifications {
		if item.IsRead {
			result.Read = append(result.Read, item)
			continue
		}
		result.Unread = append(result.Unread, item)
	}
	result.Count = len(result.Unread)
	if s.cache != nil {
		s.cache.Set(ctx, inboxKey(*residentID), result, inboxCacheTTL)
	}
	return result, nil
}

// MarkAllRead marks every notification of the current resident as read.
func (s *Service) MarkAllRead(ctx context.Context, username string) error {
	store, err := s.storeOrError()
	if err != nil {
		return err
	}
	residentID, err := s.requireResidentID(ctx, username)
	if err != nil {
		return err
	}
	if err := store.MarkAllRead(ctx, residentID); err != nil {
		return err
	}
	s.invalidateInboxes(ctx, []int64{residentID}, false)
	return nil
}

// MarkRead marks one owned notification as read.
func (s *Service) MarkRead(ctx context.Context, username string, notificationID int64) error {
	if notificationID <= 0 {
		return ErrNotFound
	}
	store, err := s.storeOrError()
	if err != nil {
		return err
	}
	residentID, err := s.requireResidentID(ctx, username)
	if err != nil {
		return err
	}
	if err := store.MarkRead(ctx, notificationID, residentID); err != nil {
		return err
	}
	s.invalidateInboxes(ctx, []int64{residentID}, false)
	return nil
}

// Delete removes one owned notification.
func (s *Service) Delete(ctx context.Context, username string, notificationID int64) error {
	if notificationID <= 0 {
		return ErrNotFound
	}
	store, err := s.storeOrError()
	if err != nil {
		return err
	}
	residentID, err := s.requireResidentID(ctx, username)
	if err != nil {
		return err
	}
	if err := store.Delete(ctx, notificationID, residentID); err != nil {
		return err
	}
	s.invalidateInboxes(ctx, []int64{residentID}, false)
	return nil
}

// SendManual creates one notification per selected resident and records the
// manual broadcast. User IDs from the admin UI are resolved through Identity;
// users without a resident profile are skipped and reported.
func (s *Service) SendManual(ctx context.Context, input SendManualInput) (SendManualResult, error) {
	if len(input.ResidentIDs) == 0 && len(input.UserIDs) == 0 {
		return SendManualResult{}, NewValidationError("Vui lòng chọn ít nhất một cư dân")
	}
	message := strings.TrimSpace(input.Message)
	if message == "" {
		return SendManualResult{}, NewValidationError("Vui lòng nhập nội dung thông báo")
	}

	residentIDs, err := uniqueValidIDs(input.ResidentIDs, "Danh sách cư dân không hợp lệ")
	if err != nil {
		return SendManualResult{}, err
	}
	userIDs, err := uniqueValidIDs(input.UserIDs, "Danh sách người dùng không hợp lệ")
	if err != nil {
		return SendManualResult{}, err
	}

	store, err := s.storeOrError()
	if err != nil {
		return SendManualResult{}, err
	}

	result := SendManualResult{
		FailedUsers:     make(map[string]string),
		FailedResidents: make(map[string]string),
	}
	if len(userIDs) > 0 {
		resolvedResidentIDs, failedUsers, err := s.resolveUserResidentIDs(ctx, userIDs)
		if err != nil {
			return SendManualResult{}, err
		}
		residentIDs = append(residentIDs, resolvedResidentIDs...)
		result.FailedUsers = failedUsers
	}
	residentIDs = dedupeIDs(residentIDs)
	if len(residentIDs) > 0 {
		residentIDs, err = s.existingResidentIDs(ctx, residentIDs, result.FailedResidents)
		if err != nil {
			return SendManualResult{}, err
		}
	}
	result.ResidentCount = len(residentIDs)

	if len(residentIDs) == 0 {
		return result, nil
	}
	if _, err := store.CreateManual(ctx, message, residentIDs); err != nil {
		return SendManualResult{}, fmt.Errorf("create manual notification: %w", err)
	}
	s.invalidateInboxes(ctx, residentIDs, true)
	return result, nil
}

// existingResidentIDs verifies the merged audience through Identity and
// removes IDs that no longer exist. Missing IDs are reported to the caller.
func (s *Service) existingResidentIDs(
	ctx context.Context,
	residentIDs []int64,
	failedResidents map[string]string,
) ([]int64, error) {
	if len(residentIDs) == 0 {
		return residentIDs, nil
	}
	if s.identity == nil {
		return nil, ErrIdentityUnavailable
	}

	foundIDs, err := s.identity.ResidentsByIDs(ctx, residentIDs)
	if err != nil {
		return nil, fmt.Errorf("validate residents: %w", err)
	}
	found := make(map[int64]struct{}, len(foundIDs))
	for _, residentID := range foundIDs {
		found[residentID] = struct{}{}
	}

	existing := make([]int64, 0, len(residentIDs))
	for _, residentID := range residentIDs {
		if _, ok := found[residentID]; !ok {
			failedResidents[strconv.FormatInt(residentID, 10)] = "resident not found"
			continue
		}
		existing = append(existing, residentID)
	}
	return existing, nil
}

// ListManual returns every manual broadcast.
func (s *Service) ListManual(ctx context.Context) ([]ManualNotification, error) {
	store, err := s.storeOrError()
	if err != nil {
		return nil, err
	}
	if s.cache != nil {
		var cached []ManualNotification
		if s.cache.Get(ctx, manualListCacheKey, &cached) {
			return cached, nil
		}
	}
	items, err := store.ListManual(ctx)
	if err != nil {
		return nil, fmt.Errorf("list manual notifications: %w", err)
	}
	if items == nil {
		items = make([]ManualNotification, 0)
	}
	if s.cache != nil {
		s.cache.Set(ctx, manualListCacheKey, items, manualListCacheTTL)
	}
	return items, nil
}

// PrepareBatch stores the admin's user selection for BatchSelectionTTL.
func (s *Service) PrepareBatch(ctx context.Context, adminUsername string, userIDs []int64) error {
	adminUsername = strings.TrimSpace(adminUsername)
	if adminUsername == "" {
		return NewValidationError("Không xác định được quản trị viên")
	}
	userIDs = uniquePositiveIDs(userIDs)
	if len(userIDs) == 0 {
		return NewValidationError("Vui lòng chọn ít nhất một người dùng")
	}
	store, err := s.storeOrError()
	if err != nil {
		return err
	}
	expiresAt := s.now().UTC().Add(BatchSelectionTTL)
	if err := store.UpsertBatch(ctx, adminUsername, userIDs, expiresAt); err != nil {
		return fmt.Errorf("store notification batch: %w", err)
	}
	return nil
}

// SendBatch resolves the stored user selection to residents and creates the
// notifications. Users without a resident profile are reported in FailedUsers.
func (s *Service) SendBatch(ctx context.Context, adminUsername, message string) (BatchResult, error) {
	message = strings.TrimSpace(message)
	if message == "" {
		return BatchResult{}, NewValidationError("Vui lòng nhập nội dung thông báo")
	}
	adminUsername = strings.TrimSpace(adminUsername)
	if adminUsername == "" {
		return BatchResult{}, NewValidationError("Không xác định được quản trị viên")
	}
	store, err := s.storeOrError()
	if err != nil {
		return BatchResult{}, err
	}
	if s.identity == nil {
		return BatchResult{}, ErrIdentityUnavailable
	}

	batch, err := store.GetActiveBatch(ctx, adminUsername, s.now().UTC())
	if err != nil {
		return BatchResult{}, err
	}

	residentIDs, failedUsers, err := s.resolveUserResidentIDs(ctx, dedupeIDs(batch.UserIDs))
	if err != nil {
		return BatchResult{}, err
	}
	residentIDs = dedupeIDs(residentIDs)

	if err := store.CompleteBatch(ctx, *batch, message, residentIDs, s.now().UTC()); err != nil {
		return BatchResult{}, fmt.Errorf("complete notification batch: %w", err)
	}
	s.invalidateInboxes(ctx, residentIDs, true)
	return BatchResult{
		SuccessCount: len(residentIDs),
		FailedUsers:  failedUsers,
	}, nil
}

// CreateInternal creates one notification idempotently by SourceEventID.
func (s *Service) CreateInternal(ctx context.Context, input CreateNotificationInput) (Notification, bool, error) {
	if input.ResidentID <= 0 {
		return Notification{}, false, NewValidationError("residentId không hợp lệ")
	}
	input.Message = strings.TrimSpace(input.Message)
	if input.Message == "" {
		return Notification{}, false, NewValidationError("message không được để trống")
	}
	if input.SourceEventID == nil || strings.TrimSpace(*input.SourceEventID) == "" {
		return Notification{}, false, NewValidationError("sourceEventId không được để trống")
	}
	sourceEventID := strings.TrimSpace(*input.SourceEventID)
	input.SourceEventID = &sourceEventID
	input.LinkHeader = normalizeOptional(input.LinkHeader)
	input.LinkAPI = normalizeOptional(input.LinkAPI)

	store, err := s.storeOrError()
	if err != nil {
		return Notification{}, false, err
	}
	item, created, err := store.CreateNotificationIdempotent(ctx, input)
	if err != nil {
		return Notification{}, false, fmt.Errorf("create notification: %w", err)
	}
	if created {
		s.invalidateInboxes(ctx, []int64{input.ResidentID}, false)
	}
	return item, created, nil
}

func (s *Service) requireResidentID(ctx context.Context, username string) (int64, error) {
	residentID, err := s.resolveResidentID(ctx, username)
	if err != nil {
		return 0, err
	}
	if residentID == nil {
		return 0, ErrResidentNotFound
	}
	return *residentID, nil
}

// resolveResidentID returns nil when the user or resident does not exist. The
// caller decides whether that means an empty inbox or a not-found response.
func (s *Service) resolveResidentID(ctx context.Context, username string) (*int64, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return nil, ErrResidentNotFound
	}
	if s.identity == nil {
		return nil, ErrIdentityUnavailable
	}

	var cacheKey string
	if s.cache != nil {
		cacheKey = "user-res:v" + s.cache.GetEpoch(ctx, "identity:ver") + ":" + strings.ToLower(username)
		var cachedID int64
		if s.cache.Get(ctx, cacheKey, &cachedID) {
			if cachedID <= 0 {
				return nil, nil
			}
			return &cachedID, nil
		}
	}

	user, err := s.identity.FindUserByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			if s.cache != nil {
				s.cache.Set(ctx, cacheKey, int64(0), userResCacheTTL)
			}
			return nil, nil
		}
		return nil, fmt.Errorf("resolve user %q: %w", username, err)
	}
	if user == nil || user.ResidentID == nil || *user.ResidentID <= 0 {
		if s.cache != nil {
			s.cache.Set(ctx, cacheKey, int64(0), userResCacheTTL)
		}
		return nil, nil
	}
	residentID := *user.ResidentID
	if s.cache != nil {
		s.cache.Set(ctx, cacheKey, residentID, userResCacheTTL)
	}
	return &residentID, nil
}

func uniquePositiveIDs(ids []int64) []int64 {
	unique := make([]int64, 0, len(ids))
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	return unique
}

func uniqueValidIDs(ids []int64, invalidMessage string) ([]int64, error) {
	for _, id := range ids {
		if id <= 0 {
			return nil, NewValidationError("%s", invalidMessage)
		}
	}
	return dedupeIDs(ids), nil
}

func dedupeIDs(ids []int64) []int64 {
	unique := make([]int64, 0, len(ids))
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	return unique
}

// resolveUserResidentIDs maps Identity user IDs to resident IDs. Missing users
// and users without a resident profile are returned in failedUsers.
func (s *Service) resolveUserResidentIDs(
	ctx context.Context,
	userIDs []int64,
) ([]int64, map[string]string, error) {
	if s.identity == nil {
		return nil, nil, ErrIdentityUnavailable
	}

	residentIDs := make([]int64, 0, len(userIDs))
	failedUsers := make(map[string]string)
	for _, userID := range userIDs {
		user, err := s.identity.FindUserByID(ctx, userID)
		if err != nil {
			if errors.Is(err, ErrUserNotFound) {
				failedUsers[strconv.FormatInt(userID, 10)] = displayUser(userID, nil)
				continue
			}
			return nil, nil, fmt.Errorf("resolve user %d: %w", userID, err)
		}
		if user == nil || user.ResidentID == nil || *user.ResidentID <= 0 {
			failedUsers[strconv.FormatInt(userID, 10)] = displayUser(userID, user)
			continue
		}
		residentIDs = append(residentIDs, *user.ResidentID)
	}
	return residentIDs, failedUsers, nil
}

func displayUser(userID int64, user *User) string {
	if user != nil {
		if name := strings.TrimSpace(user.Name); name != "" {
			return name
		}
	}
	return "User ID: " + strconv.FormatInt(userID, 10)
}

func normalizeOptional(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}
