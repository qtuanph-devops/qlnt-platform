package com.example.demo.propertyclient.dto;

/**
 * Snapshot của apartment trả bởi internal API Property
 * ({@code GET /internal/v1/apartments/{id}} và {@code .../by-number/{number}}).
 *
 * <p>{@code floor}, {@code area}, {@code type} có thể null theo contract.</p>
 */
public record ApartmentSnapshot(
        long id,
        String apartmentNumber,
        String roomNumber,
        Integer floor,
        Double area,
        String status,
        String type
) {
}
