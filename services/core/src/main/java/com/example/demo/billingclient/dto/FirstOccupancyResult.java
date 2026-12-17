package com.example.demo.billingclient.dto;

import com.fasterxml.jackson.annotation.JsonIgnoreProperties;

import java.util.List;

/**
 * Kết quả {@code POST /internal/v1/bills/first-occupancy}.
 *
 * <p>Billing tạo bill theo {@code requestId} một cách idempotent: gọi lại cùng
 * request trả {@code created=false} kèm bộ bill đã tạo trước đó.</p>
 *
 * @param requestId request key do caller gửi lên.
 * @param created   {@code true} nếu lần gọi này thực sự tạo bill mới.
 * @param bills     danh sách bill sau thao tác; chuẩn hóa null thành list rỗng.
 */
@JsonIgnoreProperties(ignoreUnknown = true)
public record FirstOccupancyResult(
        String requestId,
        boolean created,
        List<BillSnapshot> bills
) {
    public FirstOccupancyResult {
        bills = bills == null ? List.of() : List.copyOf(bills);
    }
}
