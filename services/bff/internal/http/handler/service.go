// Package handler contains the BFF HTTP handlers. Handlers only parse
// requests, delegate to the orchestration service and translate errors to the
// HTTP contract.
package handler

import (
	"context"

	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/service"
)

// Service is the orchestration surface required by the HTTP layer.
type Service interface {
	ApartmentDetail(ctx context.Context, username, apartmentNumber string) (*service.ApartmentDetail, error)
	FilterResidents(ctx context.Context, query service.ResidentFilterQuery) ([]service.ResidentView, error)
	AdminFilterResidents(ctx context.Context, query service.ResidentFilterQuery) ([]service.AdminResidentView, error)
	AddUser(ctx context.Context, actor string, input service.ManualUserInput) error
	EditUser(ctx context.Context, actor string, userID int64, input service.ResidentUpdateInput) error
	ActivateUser(ctx context.Context, actor string, userID int64) error
	DeactivateUser(ctx context.Context, actor string, userID int64) error
	DeleteUser(ctx context.Context, actor string, userID int64) error
	BatchActivate(ctx context.Context, actor string, ids []int64) (*service.BatchActivateResult, error)
	BatchDelete(ctx context.Context, actor string, ids []int64) (*service.BatchDeleteResult, error)
	ExportUsers(ctx context.Context) ([]service.ExportRow, error)
}
