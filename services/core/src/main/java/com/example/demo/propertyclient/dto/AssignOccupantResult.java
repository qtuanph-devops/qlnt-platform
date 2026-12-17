package com.example.demo.propertyclient.dto;

/**
 * Kết quả gán occupant vào apartment.
 *
 * @param firstOccupancy  {@code true} nếu đây là occupancy {@code ACTIVE} đầu
 *                        tiên của apartment; orchestrator dùng cờ này để gọi
 *                        billing (Property không tạo bill).
 * @param apartmentStatus status của apartment sau khi gán.
 */
public record AssignOccupantResult(
        boolean firstOccupancy,
        String apartmentStatus
) {
}
