package com.example.demo.propertyclient.dto;

/**
 * Một apartment mà resident đang có occupancy {@code ACTIVE}.
 *
 * @param status status của apartment, không phải status occupancy.
 */
public record ResidentApartment(
        long apartmentId,
        String apartmentNumber,
        String status
) {
}
