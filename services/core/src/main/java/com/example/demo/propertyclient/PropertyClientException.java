package com.example.demo.propertyclient;

/**
 * Lỗi khi gọi internal API Property (4xx/5xx hoặc lỗi transport).
 *
 * <p>Với response lỗi, {@link #getStatusCode()} và {@link #getResponseBody()}
 * chứa status/body đã được trim và giới hạn độ dài. Với lỗi transport (không
 * kết nối được, timeout, ...), {@code statusCode} là {@code null}. Exception
 * không bao giờ chứa {@code X-Internal-Token} hay header request.</p>
 */
public class PropertyClientException extends RuntimeException {

    private final Integer statusCode;
    private final String responseBody;

    public PropertyClientException(String message, Integer statusCode, String responseBody, Throwable cause) {
        super(message, cause);
        this.statusCode = statusCode;
        this.responseBody = responseBody;
    }

    /**
     * HTTP status của response lỗi, hoặc {@code null} nếu lỗi transport.
     */
    public Integer getStatusCode() {
        return statusCode;
    }

    /**
     * Body của response lỗi (trim, tối đa vài trăm ký tự), hoặc {@code null}
     * nếu lỗi transport.
     */
    public String getResponseBody() {
        return responseBody;
    }

    /**
     * {@code true} nếu lỗi xảy ra trước khi nhận được HTTP response.
     */
    public boolean isTransportFailure() {
        return statusCode == null;
    }
}
