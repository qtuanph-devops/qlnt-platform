package com.example.demo.propertyclient.dto;

/**
 * Kết quả kết thúc occupancy của resident.
 *
 * @param becameVacant    {@code true} chỉ khi apartment chuyển sang
 *                        {@code VACANT} (hết occupancy {@code ACTIVE} và
 *                        status trước đó là {@code RENT}).
 * @param apartmentStatus status của apartment sau khi remove.
 */
public record RemoveOccupantResult(
        boolean becameVacant,
        String apartmentStatus
) {
}
