package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/model"
)

const (
	aptDetailCacheTTL = 45 * time.Second
	residentFilterTTL = 30 * time.Second
	epochKeyIdentity  = "identity:ver"
	epochKeyProperty  = "property:ver"
	epochKeyBilling   = "billing:ver"
	epochKeyBFF       = "bff:ver"
)

// Cache provides optional fail-open cross-service epoch-versioned caching.
type Cache interface {
	Epochs(ctx context.Context, keys ...string) string
	BumpEpoch(ctx context.Context, fullKey string)
	Get(ctx context.Context, key string, dst any) bool
	Set(ctx context.Context, key string, val any, ttl time.Duration)
}

// Service is the BFF orchestration layer.
type Service struct {
	identity IdentityAPI
	property PropertyAPI
	billing  BillingAPI
	cache    Cache
}

// New creates the orchestration service.
func New(identity IdentityAPI, property PropertyAPI, billing BillingAPI) *Service {
	return &Service{
		identity: identity,
		property: property,
		billing:  billing,
	}
}

// SetCache configures optional fail-open Redis caching.
func (s *Service) SetCache(cache Cache) {
	s.cache = cache
}

func (s *Service) cacheKey(ctx context.Context, suffix string) string {
	epochs := s.cache.Epochs(ctx, epochKeyIdentity, epochKeyProperty, epochKeyBilling, epochKeyBFF)
	return "v" + epochs + ":" + suffix
}

func (s *Service) bumpCache(ctx context.Context) {
	if s.cache != nil {
		s.cache.BumpEpoch(ctx, epochKeyBFF)
	}
}

func hashQuery(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return "raw"
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:8])
}

// ApartmentDetail is the aggregated view of one apartment.
type ApartmentDetail struct {
	Apartment ApartmentDetailApartment `json:"apartment"`
	Bills     []model.Bill             `json:"bills"`
	Residents []ResidentView           `json:"residents"`
}

// ApartmentDetailApartment keeps the Property apartment shape and adds the
// core-compatible billIds/residentIds collections derived from Billing and
// Property occupants.
type ApartmentDetailApartment struct {
	model.Apartment
	BillIDs     []int64 `json:"billIds"`
	ResidentIDs []int64 `json:"residentIds"`
}

// ResidentView is the public resident shape returned by the user filter and
// the apartment detail endpoint.
type ResidentView struct {
	ID               int64    `json:"id"`
	FullName         string   `json:"fullName"`
	Email            string   `json:"email"`
	Phone            *string  `json:"phone"`
	Age              *int64   `json:"age"`
	Gender           *string  `json:"gender"`
	ApartmentNumbers []string `json:"apartmentNumbers"`
	Role             string   `json:"role"`
	Status           *string  `json:"status"`
}

// AdminResidentView is the admin filter row. ID is the owning user ID because
// the admin user table uses it for edit/delete/activate actions; ResidentID is
// exposed separately. Rows without an owning user are omitted by the service.
type AdminResidentView struct {
	ID               int64   `json:"id"`
	ResidentID       int64   `json:"residentId"`
	FullName         string  `json:"fullName"`
	Email            string  `json:"email"`
	Phone            *string `json:"phone"`
	Age              *int64  `json:"age"`
	Status           *string `json:"status"`
	ApartmentNumbers string  `json:"apartmentNumbers"`
	UserID           *int64  `json:"userId,omitempty"`
	Name             *string `json:"name,omitempty"`
	Role             *string `json:"role,omitempty"`
	Activation       *bool   `json:"activation,omitempty"`
}

// ResidentFilterQuery is the parsed filter shared by the user and admin filter
// endpoints. Activation filters the owning user, ResidentStatuses filter the
// resident row.
type ResidentFilterQuery struct {
	FullName         string
	Username         string
	Role             string
	ApartmentNumbers []string
	Floor            *int32
	Floors           []int32
	Activation       *bool
	ResidentStatuses []string
	FilterLogic      string
}

// ManualUserInput is the admin add-user body (ManualUserDTO).
type ManualUserInput struct {
	Name             string
	Password         string
	Role             string
	FullName         string
	Age              *int64
	Phone            *string
	Email            string
	ApartmentNumbers []string
	Status           *string
}

// ResidentUpdateInput is the admin edit body (ResidentDTO). Role is optional:
// an empty value keeps the current user role.
type ResidentUpdateInput struct {
	FullName         string
	Age              *int64
	Phone            *string
	Role             string
	ApartmentNumbers []string
	Status           *string
}

// BatchActivateResult is the core-compatible batch activation response.
// FailedReasons is internal-only logging context and is never serialized.
type BatchActivateResult struct {
	Success        bool             `json:"success"`
	ActivatedCount int              `json:"activatedCount"`
	FailedIDs      []int64          `json:"failedIds"`
	FailedReasons  map[int64]string `json:"-"`
}

// BatchDeleteResult is the core-compatible batch deletion response.
// FailedReasons is internal-only logging context and is never serialized.
type BatchDeleteResult struct {
	Success       bool             `json:"success"`
	DeletedCount  int              `json:"deletedCount"`
	FailedIDs     []int64          `json:"failedIds"`
	FailedReasons map[int64]string `json:"-"`
}

// ExportRow is one row of the users XLSX export.
type ExportRow struct {
	ID               int64
	Name             string
	FullName         string
	Email            string
	Phone            string
	Age              *int64
	Role             string
	Activation       bool
	ApartmentNumbers []string
	Status           *string
}
