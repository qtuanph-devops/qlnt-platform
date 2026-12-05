package com.example.demo.billingclient;

/**
 * Billing trả HTTP 409, ví dụ khi xác nhận thanh toán cho bill đã {@code PAID}.
 *
 * <p>Là subtype của {@link BillingClientException} để caller có thể phân biệt
 * conflict nghiệp vụ (idempotent ở phía gọi) với lỗi client/server khác.</p>
 */
public class BillingConflictException extends BillingClientException {

    public BillingConflictException(String message, Integer statusCode, String responseBody, Throwable cause) {
        super(message, statusCode, responseBody, cause);
    }
}
