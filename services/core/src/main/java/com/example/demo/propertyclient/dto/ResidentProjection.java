package com.example.demo.propertyclient.dto;

/**
 * Read model resident gửi sang Property ({@code resident_projection}).
 *
 * <p>{@code residentId} phải khớp path {@code {id}} của request, nếu không
 * Property trả 400. Identity vẫn là source of truth; Property không ghi bảng
 * {@code residents} gốc.</p>
 */
public record ResidentProjection(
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
