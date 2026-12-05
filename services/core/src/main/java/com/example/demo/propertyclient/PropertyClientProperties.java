package com.example.demo.propertyclient;

import org.springframework.boot.context.properties.ConfigurationProperties;

import java.time.Duration;

/**
 * Cấu hình client Property, bind từ prefix {@code app.property}.
 *
 * <p>Giá trị mặc định trùng với block trong {@code application.properties} để
 * việc khởi tạo thủ công (unit test) vẫn an toàn khi thiếu field.</p>
 */
@ConfigurationProperties(prefix = "app.property")
public record PropertyClientProperties(
        String baseUrl,
        String internalToken,
        Duration connectTimeout,
        Duration readTimeout
) {

    private static final String DEFAULT_BASE_URL = "http://localhost:8080";
    private static final Duration DEFAULT_CONNECT_TIMEOUT = Duration.ofSeconds(2);
    private static final Duration DEFAULT_READ_TIMEOUT = Duration.ofSeconds(5);

    public PropertyClientProperties {
        baseUrl = normalizeBaseUrl(baseUrl);
        internalToken = internalToken == null ? "" : internalToken.trim();
        connectTimeout = connectTimeout == null ? DEFAULT_CONNECT_TIMEOUT : connectTimeout;
        readTimeout = readTimeout == null ? DEFAULT_READ_TIMEOUT : readTimeout;
    }

    private static String normalizeBaseUrl(String value) {
        if (value == null || value.isBlank()) {
            return DEFAULT_BASE_URL;
        }
        String normalized = value.trim();
        while (normalized.endsWith("/")) {
            normalized = normalized.substring(0, normalized.length() - 1);
        }
        return normalized.isEmpty() ? DEFAULT_BASE_URL : normalized;
    }
}
