package com.example.demo.propertyclient.dto;

/**
 * Resident đang có occupancy {@code ACTIVE} trong một apartment.
 *
 * <p>Các field profile được enrich từ {@code resident_projection}; trừ
 * {@code residentId} và {@code fullName}, còn lại có thể null.</p>
 */
public record Occupant(
        long residentId,
        String fullName,
        String email,
        String phone,
        Long age,
        String gender,
        String status,
        String role
) {
}
