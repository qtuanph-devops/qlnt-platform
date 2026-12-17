package com.example.demo.propertyclient;

import com.example.demo.propertyclient.dto.ApartmentSnapshot;
import com.fasterxml.jackson.annotation.JsonInclude;
import com.example.demo.propertyclient.dto.AssignOccupantResult;
import com.example.demo.propertyclient.dto.Occupant;
import com.example.demo.propertyclient.dto.RemoveOccupantResult;
import com.example.demo.propertyclient.dto.ResidentApartment;
import com.example.demo.propertyclient.dto.ResidentProjection;
import com.example.demo.propertyclient.dto.SyncApartmentsResult;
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
import java.util.Set;

/**
 * Implementation của {@link PropertyClient} dùng Spring {@link RestClient}.
 *
 * <p>Base URL, token và timeout lấy từ {@link PropertyClientProperties}. Class
 * này không tự cấu hình request factory để builder vẫn có thể được bind với
 * {@code MockRestServiceServer} trong unit test; timeout được set ở
 * {@code PropertyClientConfig}.</p>
 */
public class HttpPropertyClient implements PropertyClient {

    private static final Logger log = LoggerFactory.getLogger(HttpPropertyClient.class);

    static final String INTERNAL_TOKEN_HEADER = "X-Internal-Token";

    private static final String API_PREFIX = "/internal/v1";
    private static final int MAX_ERROR_BODY_LENGTH = 512;

    private final RestClient restClient;

    public HttpPropertyClient(RestClient.Builder builder, PropertyClientProperties properties) {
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
    public ApartmentSnapshot getApartment(long id) {
        return get(API_PREFIX + "/apartments/{id}", ApartmentSnapshot.class, id);
    }

    @Override
    public ApartmentSnapshot getApartmentByNumber(String number) {
        return get(API_PREFIX + "/apartments/by-number/{number}", ApartmentSnapshot.class, number);
    }

    @Override
    public List<Occupant> listOccupants(long apartmentId) {
        return getList(
                API_PREFIX + "/apartments/{id}/occupants",
                new ParameterizedTypeReference<>() {
                },
                apartmentId);
    }

    @Override
    public AssignOccupantResult assignOccupant(long apartmentId, long residentId, String requestId) {
        return post(
                API_PREFIX + "/apartments/{id}/occupants",
                new AssignOccupantRequest(residentId, requestId),
                AssignOccupantResult.class,
                apartmentId);
    }

    @Override
    public RemoveOccupantResult removeOccupant(long apartmentId, long residentId) {
        return delete(
                API_PREFIX + "/apartments/{id}/occupants/{residentId}",
                RemoveOccupantResult.class,
                apartmentId,
                residentId);
    }

    @Override
    public List<ResidentApartment> listResidentApartments(long residentId) {
        return getList(
                API_PREFIX + "/residents/{id}/apartments",
                new ParameterizedTypeReference<>() {
                },
                residentId);
    }

    @Override
    public SyncApartmentsResult syncResidentApartments(long residentId, Set<String> apartmentNumbers) {
        Objects.requireNonNull(apartmentNumbers, "apartmentNumbers");
        return put(
                API_PREFIX + "/residents/{id}/apartments",
                new SyncApartmentsRequest(List.copyOf(apartmentNumbers)),
                SyncApartmentsResult.class,
                residentId);
    }

    @Override
    public void upsertResidentProjection(ResidentProjection projection) {
        Objects.requireNonNull(projection, "projection");
        putNoContent(
                API_PREFIX + "/residents/{id}/projection",
                projection,
                projection.residentId());
    }

    @Override
    public void deleteResidentProjection(long residentId) {
        deleteNoContent(API_PREFIX + "/residents/{id}/projection", residentId);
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

    private <T> T put(String path, Object requestBody, Class<T> responseType, Object... uriVariables) {
        try {
            return restClient.put()
                    .uri(path, uriVariables)
                    .contentType(MediaType.APPLICATION_JSON)
                    .body(requestBody)
                    .retrieve()
                    .body(responseType);
        } catch (RestClientException ex) {
            throw translate(HttpMethod.PUT, path, ex);
        }
    }

    private void putNoContent(String path, Object requestBody, Object... uriVariables) {
        try {
            restClient.put()
                    .uri(path, uriVariables)
                    .contentType(MediaType.APPLICATION_JSON)
                    .body(requestBody)
                    .retrieve()
                    .toBodilessEntity();
        } catch (RestClientException ex) {
            throw translate(HttpMethod.PUT, path, ex);
        }
    }

    private <T> T delete(String path, Class<T> responseType, Object... uriVariables) {
        try {
            return restClient.delete()
                    .uri(path, uriVariables)
                    .retrieve()
                    .body(responseType);
        } catch (RestClientException ex) {
            throw translate(HttpMethod.DELETE, path, ex);
        }
    }

    private void deleteNoContent(String path, Object... uriVariables) {
        try {
            restClient.delete()
                    .uri(path, uriVariables)
                    .retrieve()
                    .toBodilessEntity();
        } catch (RestClientException ex) {
            throw translate(HttpMethod.DELETE, path, ex);
        }
    }

    private RuntimeException translate(HttpMethod method, String path, RestClientException ex) {
        String endpoint = method.name() + " " + path;

        if (ex instanceof RestClientResponseException responseException) {
            int status = responseException.getStatusCode().value();
            String body = truncate(responseException.getResponseBodyAsString());
            log.debug("Property service {} failed with HTTP {}: {}", endpoint, status, body);

            if (status == 404) {
                return new PropertyNotFoundException(
                        "Property service " + endpoint + " returned HTTP 404" + bodySuffix(body),
                        status,
                        body,
                        ex);
            }
            return new PropertyClientException(
                    "Property service " + endpoint + " failed with HTTP " + status + bodySuffix(body),
                    status,
                    body,
                    ex);
        }

        log.debug("Property service {} failed: {}", endpoint, ex.toString());
        return new PropertyClientException(
                "Property service " + endpoint + " is unavailable: " + ex.getMessage(),
                null,
                null,
                ex);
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
    record AssignOccupantRequest(long residentId, String requestId) {
    }

    record SyncApartmentsRequest(List<String> apartmentNumbers) {
    }
}
