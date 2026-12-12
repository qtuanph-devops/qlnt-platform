package com.example.demo.billingclient;

import com.example.demo.billingclient.dto.BillSnapshot;
import com.example.demo.billingclient.dto.FeeUnitSnapshot;
import com.example.demo.billingclient.dto.FirstOccupancyResult;
import com.fasterxml.jackson.annotation.JsonInclude;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.core.ParameterizedTypeReference;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpMethod;
import org.springframework.http.MediaType;
import org.springframework.web.client.RestClient;
import org.springframework.web.client.RestClientException;
import org.springframework.web.client.RestClientResponseException;

import java.util.List;
import java.util.Objects;

/**
 * Implementation của {@link BillingClient} dùng Spring {@link RestClient}.
 *
 * <p>Base URL, token và timeout lấy từ {@link BillingClientProperties}. Class
 * này không tự cấu hình request factory để builder vẫn có thể được bind với
 * {@code MockRestServiceServer} trong unit test; timeout được set ở
 * {@code BillingClientConfig}.</p>
 */
public class HttpBillingClient implements BillingClient {

    private static final Logger log = LoggerFactory.getLogger(HttpBillingClient.class);

    static final String INTERNAL_TOKEN_HEADER = "X-Internal-Token";

    private static final String API_PREFIX = "/internal/v1";
    private static final String BILLS_PATH = API_PREFIX + "/bills";
    private static final int MAX_ERROR_BODY_LENGTH = 512;

    private static final ParameterizedTypeReference<List<BillSnapshot>> BILL_LIST =
            new ParameterizedTypeReference<>() {
            };

    private final RestClient restClient;

    public HttpBillingClient(RestClient.Builder builder, BillingClientProperties properties) {
        Objects.requireNonNull(builder, "builder");
        Objects.requireNonNull(properties, "properties");

        RestClient.Builder configured = builder
                .baseUrl(properties.baseUrl())
                .defaultHeader(HttpHeaders.ACCEPT, MediaType.APPLICATION_JSON_VALUE);
        if (!properties.internalToken().isEmpty()) {
            configured = configured.defaultHeader(INTERNAL_TOKEN_HEADER, properties.internalToken());
        }
        this.restClient = configured.build();
    }

    @Override
    public FirstOccupancyResult createFirstOccupancyBills(String apartmentNumber, String requestId) {
        Objects.requireNonNull(apartmentNumber, "apartmentNumber");
        Objects.requireNonNull(requestId, "requestId");
        return post(
                BILLS_PATH + "/first-occupancy",
                new FirstOccupancyRequest(apartmentNumber, requestId),
                FirstOccupancyResult.class);
    }

    @Override
    public List<BillSnapshot> listBillsByApartment(String apartmentNumber, List<String> statuses) {
        Objects.requireNonNull(apartmentNumber, "apartmentNumber");
        String statusFilter = joinStatuses(statuses);

        try {
            List<BillSnapshot> result = restClient.get()
                    .uri(uriBuilder -> {
                        uriBuilder.path(BILLS_PATH).queryParam("apartmentNumber", apartmentNumber);
                        if (statusFilter != null) {
                            uriBuilder.queryParam("status", statusFilter);
                        }
                        return uriBuilder.build();
                    })
                    .retrieve()
                    .body(BILL_LIST);
            return result == null ? List.of() : result;
        } catch (RestClientException ex) {
            throw translate(HttpMethod.GET, BILLS_PATH, ex);
        }
    }

    @Override
    public BillSnapshot getBill(long id) {
        return get(BILLS_PATH + "/{id}", BillSnapshot.class, id);
    }

    @Override
    public List<BillSnapshot> listBillsByReference(String referenceCode) {
        Objects.requireNonNull(referenceCode, "referenceCode");
        return getList(BILLS_PATH + "/by-reference/{code}", BILL_LIST, referenceCode);
    }

    @Override
    public BillSnapshot confirmManualPayment(long id, String requestId, String confirmedBy) {
        Objects.requireNonNull(requestId, "requestId");
        return post(
                BILLS_PATH + "/{id}/payments/manual",
                new ManualPaymentRequest(requestId, confirmedBy),
                BillSnapshot.class,
                id);
    }

    @Override
    public FeeUnitSnapshot getFeeUnit() {
        return get(API_PREFIX + "/fee-units", FeeUnitSnapshot.class);
    }

    private <T> T get(String path, Class<T> responseType, Object... uriVariables) {
        try {
            return restClient.get()
                    .uri(path, uriVariables)
                    .retrieve()
                    .body(responseType);
        } catch (RestClientException ex) {
            throw translate(HttpMethod.GET, path, ex);
        }
    }

    private <T> List<T> getList(String path,
                                ParameterizedTypeReference<List<T>> responseType,
                                Object... uriVariables) {
        try {
            List<T> result = restClient.get()
                    .uri(path, uriVariables)
                    .retrieve()
                    .body(responseType);
            return result == null ? List.of() : result;
        } catch (RestClientException ex) {
            throw translate(HttpMethod.GET, path, ex);
        }
    }

    private <T> T post(String path, Object requestBody, Class<T> responseType, Object... uriVariables) {
        try {
            return restClient.post()
                    .uri(path, uriVariables)
                    .contentType(MediaType.APPLICATION_JSON)
                    .body(requestBody)
                    .retrieve()
                    .body(responseType);
        } catch (RestClientException ex) {
            throw translate(HttpMethod.POST, path, ex);
        }
    }

    private RuntimeException translate(HttpMethod method, String path, RestClientException ex) {
        String endpoint = method.name() + " " + path;

        if (ex instanceof RestClientResponseException responseException) {
            int status = responseException.getStatusCode().value();
            String body = truncate(responseException.getResponseBodyAsString());
            log.debug("Billing service {} failed with HTTP {}: {}", endpoint, status, body);

            if (status == 404) {
                return new BillingNotFoundException(
                        "Billing service " + endpoint + " returned HTTP 404" + bodySuffix(body),
                        status,
                        body,
                        ex);
            }
            if (status == 409) {
                return new BillingConflictException(
                        "Billing service " + endpoint + " returned HTTP 409" + bodySuffix(body),
                        status,
                        body,
                        ex);
            }
            return new BillingClientException(
                    "Billing service " + endpoint + " failed with HTTP " + status + bodySuffix(body),
                    status,
                    body,
                    ex);
        }

        log.debug("Billing service {} failed: {}", endpoint, ex.toString());
        return new BillingClientException(
                "Billing service " + endpoint + " is unavailable: " + ex.getMessage(),
                null,
                null,
                ex);
    }

    private static String joinStatuses(List<String> statuses) {
        if (statuses == null || statuses.isEmpty()) {
            return null;
        }
        List<String> normalized = statuses.stream()
                .filter(Objects::nonNull)
                .map(String::trim)
                .filter(status -> !status.isEmpty())
                .toList();
        return normalized.isEmpty() ? null : String.join("|", normalized);
    }

    private static String bodySuffix(String body) {
        return body.isEmpty() ? "" : " (" + body + ")";
    }

    private static String truncate(String body) {
        if (body == null) {
            return "";
        }
        String trimmed = body.strip();
        if (trimmed.length() <= MAX_ERROR_BODY_LENGTH) {
            return trimmed;
        }
        return trimmed.substring(0, MAX_ERROR_BODY_LENGTH) + "...";
    }

    @JsonInclude(JsonInclude.Include.NON_NULL)
    record FirstOccupancyRequest(String apartmentNumber, String requestId) {
    }

    @JsonInclude(JsonInclude.Include.NON_NULL)
    record ManualPaymentRequest(String requestId, String confirmedBy) {
    }
}
