package billing

import "strconv"

// ValidateRates rejects values that cannot produce a valid bill. Parking fees
// may be waived (zero), but rent, service, water and electricity rates are used
// as multipliers and must be positive so a positive reading always yields an
// amount of at least 1.
func (u FeeUnit) ValidateRates() error {
	rates := []struct {
		field   string
		value   int64
		minimum int64
	}{
		{field: "apartmentPricePerM2", value: u.ApartmentPricePerM2, minimum: 1},
		{field: "serviceFeePerM2", value: u.ServiceFeePerM2, minimum: 1},
		{field: "motorbikeParkingFeeByMonth", value: u.MotorbikeParkingFeeByMonth, minimum: 0},
		{field: "motorbikeParkingFeeByHour", value: u.MotorbikeParkingFeeByHour, minimum: 0},
		{field: "carParkingFeeByMonth", value: u.CarParkingFeeByMonth, minimum: 0},
		{field: "carParkingFeeByHour", value: u.CarParkingFeeByHour, minimum: 0},
		{field: "waterFeePerM3", value: u.WaterFeePerM3, minimum: 1},
		{field: "electricityFeePerKWh", value: u.ElectricityFeePerKWh, minimum: 1},
	}
	for _, rate := range rates {
		if rate.value < rate.minimum {
			return &ValidationError{
				Field:   rate.field,
				Message: "must be greater than or equal to " + strconv.FormatInt(rate.minimum, 10),
			}
		}
	}
	return nil
}
