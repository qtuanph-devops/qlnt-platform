package com.example.demo.billingclient;

/**
 * Billing trả HTTP 404 cho bill/reference được yêu cầu.
 *
 * <p>Là subtype của {@link BillingClientException} để caller có thể bắt riêng
 * trường hợp not-found mà vẫn giữ được status/body chung.</p>
 */
public class BillingNotFoundException extends BillingClientException {

    public BillingNotFoundException(String message, Integer statusCode, String responseBody, Throwable cause) {
        super(message, statusCode, responseBody, cause);
    }
}
