package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	domain "github.com/qtuanph-devops/qlnt-platform/services/billing/internal/domain"
)

// GetFeeUnit returns the singleton fee unit, creating the core default row when
// it does not exist.
func (r *Repository) GetFeeUnit(ctx context.Context) (*domain.FeeUnit, error) {
	unit, err := scanFeeUnit(r.pool.QueryRow(ctx, `SELECT
	id,
	apartment_price_per_m2,
	service_fee_per_m2,
	motorbike_parking_fee_by_month,
	motorbike_parking_fee_by_hour,
	car_parking_fee_by_month,
	car_parking_fee_by_hour,
	water_fee_per_m3,
	electricity_fee_per_kwh
FROM apartment_fee_units
WHERE id = 1`))
	if err == nil {
		return unit, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("get fee unit: %w", err)
	}

	defaults := domain.DefaultFeeUnit()
	if _, err := r.pool.Exec(ctx, `INSERT INTO apartment_fee_units (
	id,
	apartment_price_per_m2,
	service_fee_per_m2,
	motorbike_parking_fee_by_month,
	motorbike_parking_fee_by_hour,
	car_parking_fee_by_month,
	car_parking_fee_by_hour,
	water_fee_per_m3,
	electricity_fee_per_kwh
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (id) DO NOTHING`,
		defaults.ID,
		defaults.ApartmentPricePerM2,
		defaults.ServiceFeePerM2,
		defaults.MotorbikeParkingFeeByMonth,
		defaults.MotorbikeParkingFeeByHour,
		defaults.CarParkingFeeByMonth,
		defaults.CarParkingFeeByHour,
		defaults.WaterFeePerM3,
		defaults.ElectricityFeePerKWh,
	); err != nil {
		return nil, fmt.Errorf("seed fee unit: %w", err)
	}

	unit, err = scanFeeUnit(r.pool.QueryRow(ctx, `SELECT
	id,
	apartment_price_per_m2,
	service_fee_per_m2,
	motorbike_parking_fee_by_month,
	motorbike_parking_fee_by_hour,
	car_parking_fee_by_month,
	car_parking_fee_by_hour,
	water_fee_per_m3,
	electricity_fee_per_kwh
FROM apartment_fee_units
WHERE id = 1`))
	if err != nil {
		return nil, fmt.Errorf("get seeded fee unit: %w", err)
	}
	return unit, nil
}

func scanFeeUnit(row pgx.Row) (*domain.FeeUnit, error) {
	var unit domain.FeeUnit
	if err := row.Scan(
		&unit.ID,
		&unit.ApartmentPricePerM2,
		&unit.ServiceFeePerM2,
		&unit.MotorbikeParkingFeeByMonth,
		&unit.MotorbikeParkingFeeByHour,
		&unit.CarParkingFeeByMonth,
		&unit.CarParkingFeeByHour,
		&unit.WaterFeePerM3,
		&unit.ElectricityFeePerKWh,
	); err != nil {
		return nil, err
	}
	return &unit, nil
}
