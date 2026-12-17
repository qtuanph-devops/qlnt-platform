package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	domain "github.com/qtuanph-devops/qlnt-platform/services/billing/internal/domain"
	"github.com/qtuanph-devops/qlnt-platform/services/billing/internal/platform"
)

// FirstOccupancy creates the initial bill set for an apartment. The requestId
// is idempotent: a repeat call returns the bills created by the first call.
func (r *Repository) FirstOccupancy(ctx context.Context, input domain.FirstOccupancyInput) (domain.FirstOccupancyResult, error) {
	var result domain.FirstOccupancyResult

	err := r.withTx(ctx, func(tx pgx.Tx) error {
		if err := lockRequestTx(ctx, tx, input.RequestID); err != nil {
			return err
		}

		existing, err := findFirstOccupancyBillsTx(ctx, tx, input.RequestID)
		if err != nil {
			return err
		}
		if existing != nil {
			result = domain.FirstOccupancyResult{
				RequestID: input.RequestID,
				Created:   false,
				Bills:     existing,
			}
			return nil
		}

		if input.Apartment.Area == nil {
			return fmt.Errorf("apartment %s has no area", input.Apartment.ApartmentNumber)
		}
		area := *input.Apartment.Area
		dueDate := platform.DateOnly(input.OccurredAt).AddDate(0, 0, 10)
		apartmentID := input.Apartment.ID
		number := input.Apartment.ApartmentNumber

		plans := make([]domain.CreateBillInput, 0, 3)
		if input.Apartment.Status != nil && *input.Apartment.Status == "RENT" {
			description := "phí thuê căn hộ " + number
			plans = append(plans, domain.CreateBillInput{
				ApartmentNumber: number,
				ApartmentID:     &apartmentID,
				BillType:        domain.TypeFixedCost,
				Amount:          area.Mul(decimal.NewFromInt(input.FeeUnit.ApartmentPricePerM2)),
				DueDate:         &dueDate,
				Description:     &description,
			})
		}

		serviceDescription := "phí dịch vụ căn hộ" + number
		plans = append(plans, domain.CreateBillInput{
			ApartmentNumber: number,
			ApartmentID:     &apartmentID,
			BillType:        domain.TypeFixedCost,
			Amount:          area.Mul(decimal.NewFromInt(input.FeeUnit.ServiceFeePerM2)),
			DueDate:         &dueDate,
			Description:     &serviceDescription,
		})

		managementDescription := "phí quản lý căn hộ" + number
		plans = append(plans, domain.CreateBillInput{
			ApartmentNumber: number,
			ApartmentID:     &apartmentID,
			BillType:        domain.TypeFixedCost,
			Amount:          area.Mul(decimal.NewFromInt(7000)),
			DueDate:         &dueDate,
			Description:     &managementDescription,
		})

		now := input.OccurredAt
		if now.IsZero() {
			now = time.Now().UTC()
		}
		bills := make([]domain.Bill, 0, len(plans))
		billIDs := make([]int64, 0, len(plans))
		for _, plan := range plans {
			created, err := r.createBillTx(ctx, tx, plan, now)
			if err != nil {
				return err
			}
			bills = append(bills, *created)
			billIDs = append(billIDs, created.ID)
		}

		if err := saveRequestTx(ctx, tx, input.RequestID, requestTypeFirstOccupancy, nil, map[string]any{
			"billIds": billIDs,
		}); err != nil {
			return err
		}

		result = domain.FirstOccupancyResult{
			RequestID: input.RequestID,
			Created:   true,
			Bills:     bills,
		}
		return nil
	})
	if err != nil {
		return domain.FirstOccupancyResult{}, fmt.Errorf("first occupancy: %w", err)
	}
	return result, nil
}

func findFirstOccupancyBillsTx(ctx context.Context, tx pgx.Tx, requestID string) ([]domain.Bill, error) {
	row, err := loadBillingRequestForTypeTx(ctx, tx, requestID, requestTypeFirstOccupancy)
	if err != nil || row == nil {
		return nil, err
	}

	var response struct {
		BillIDs []int64 `json:"billIds"`
	}
	if err := json.Unmarshal(row.Response, &response); err != nil {
		return nil, fmt.Errorf("%w: decode first-occupancy response for %q: %v",
			domain.ErrCorruptBillingRequest, requestID, err)
	}
	if len(response.BillIDs) == 0 {
		return nil, fmt.Errorf("%w: first-occupancy response for %q has no billIds",
			domain.ErrCorruptBillingRequest, requestID)
	}

	bills := make([]domain.Bill, 0, len(response.BillIDs))
	for _, id := range response.BillIDs {
		bill, err := getBillTx(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		bills = append(bills, *bill)
	}
	return bills, nil
}
