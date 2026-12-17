package com.example.demo.billingclient.dto;

import com.fasterxml.jackson.annotation.JsonAlias;
import com.fasterxml.jackson.annotation.JsonIgnoreProperties;

/**
 * Snapshot của singleton fee unit trả bởi
 * {@code GET /internal/v1/fee-units}.
 *
 * <p>Billing service (Go) hiện marshal struct bằng tên field export, nên JSON
 * thực tế dùng PascalCase ({@code ApartmentPricePerM2}, ...). Các alias bên
 * dưới giữ client tương thích cả khi Billing thêm JSON tag camelCase sau
 * này.</p>
 *
 * <p>Các mức phí là số nguyên VND (hoặc VND/m2, VND/m3, VND/kWh tùy field).</p>
 */
@JsonIgnoreProperties(ignoreUnknown = true)
public record FeeUnitSnapshot(
        @JsonAlias("ID")
        long id,
        @JsonAlias("ApartmentPricePerM2")
        long apartmentPricePerM2,
        @JsonAlias("ServiceFeePerM2")
        long serviceFeePerM2,
        @JsonAlias("MotorbikeParkingFeeByMonth")
        long motorbikeParkingFeeByMonth,
        @JsonAlias("MotorbikeParkingFeeByHour")
        long motorbikeParkingFeeByHour,
        @JsonAlias("CarParkingFeeByMonth")
        long carParkingFeeByMonth,
        @JsonAlias("CarParkingFeeByHour")
        long carParkingFeeByHour,
        @JsonAlias("WaterFeePerM3")
        long waterFeePerM3,
        @JsonAlias("ElectricityFeePerKWh")
        long electricityFeePerKWh
) {
}
