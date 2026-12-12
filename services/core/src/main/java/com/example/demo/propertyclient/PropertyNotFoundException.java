package com.example.demo.propertyclient;

/**
 * Property trả HTTP 404 cho apartment/resident được yêu cầu.
 *
 * <p>Là subtype của {@link PropertyClientException} để caller có thể bắt riêng
 * trường hợp not-found (ví dụ skip projection chưa sync) mà vẫn giữ được
 * status/body chung.</p>
 */
public class PropertyNotFoundException extends PropertyClientException {

    public PropertyNotFoundException(String message, Integer statusCode, String responseBody, Throwable cause) {
        super(message, statusCode, responseBody, cause);
    }
}
