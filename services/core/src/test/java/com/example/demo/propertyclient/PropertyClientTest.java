package com.example.demo.propertyclient;

import com.example.demo.propertyclient.dto.ApartmentSnapshot;
import com.example.demo.propertyclient.dto.AssignOccupantResult;
import com.example.demo.propertyclient.dto.Occupant;
import com.example.demo.propertyclient.dto.RemoveOccupantResult;
import com.example.demo.propertyclient.dto.ResidentProjection;
import com.example.demo.propertyclient.dto.SyncApartmentsResult;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.http.HttpMethod;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.test.web.client.MockRestServiceServer;
import org.springframework.web.client.RestClient;

import java.net.ConnectException;
import java.time.Duration;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;

import static org.junit.jupiter.api.Assertions.assertDoesNotThrow;
import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertNotNull;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.springframework.test.web.client.match.MockRestRequestMatchers.content;
import static org.springframework.test.web.client.match.MockRestRequestMatchers.header;
import static org.springframework.test.web.client.match.MockRestRequestMatchers.headerDoesNotExist;
import static org.springframework.test.web.client.match.MockRestRequestMatchers.method;
import static org.springframework.test.web.client.match.MockRestRequestMatchers.requestTo;
import static org.springframework.test.web.client.response.MockRestResponseCreators.withException;
import static org.springframework.test.web.client.response.MockRestResponseCreators.withStatus;
import static org.springframework.test.web.client.response.MockRestResponseCreators.withSuccess;

/**
 * Unit test thuần cho {@link HttpPropertyClient}, không dựng Spring context.
 */
class PropertyClientTest {

    private static final String BASE_URL = "http://property.test";
    private static final String TOKEN = "test-internal-token";

    private MockRestServiceServer server;
    private PropertyClient client;

    @BeforeEach
    void setUp() {
        RestClient.Builder builder = RestClient.builder();
        server = MockRestServiceServer.bindTo(builder).build();
        client = new HttpPropertyClient(builder, properties(BASE_URL));
    }

    @Test
    void assignOccupantSendsPathTokenAndBodyAndParsesResult() {
        server.expect(requestTo(BASE_URL + "/internal/v1/apartments/3/occupants"))
                .andExpect(method(HttpMethod.POST))
                .andExpect(header(HttpPropertyClient.INTERNAL_TOKEN_HEADER, TOKEN))
                .andExpect(content().contentTypeCompatibleWith(MediaType.APPLICATION_JSON))
                .andExpect(content().json("""
                        {"residentId": 101, "requestId": "assign-2026-12-04-001"}
                        """, true))
                .andRespond(withSuccess("""
                        {"firstOccupancy": true, "apartmentStatus": "RENT"}
                        """, MediaType.APPLICATION_JSON));

        AssignOccupantResult result = client.assignOccupant(3L, 101L, "assign-2026-12-04-001");

        assertTrue(result.firstOccupancy());
        assertEquals("RENT", result.apartmentStatus());
        server.verify();
    }

    @Test
    void assignOccupantOmitsNullRequestId() {
        server.expect(requestTo(BASE_URL + "/internal/v1/apartments/3/occupants"))
                .andExpect(method(HttpMethod.POST))
                .andExpect(content().json("""
                        {"residentId": 101}
                        """, true))
                .andRespond(withSuccess("""
                        {"firstOccupancy": false, "apartmentStatus": "OCCUPIED"}
                        """, MediaType.APPLICATION_JSON));

        AssignOccupantResult result = client.assignOccupant(3L, 101L, null);

        assertFalse(result.firstOccupancy());
        assertEquals("OCCUPIED", result.apartmentStatus());
        server.verify();
    }

    @Test
    void getApartmentMaps404ToPropertyNotFoundException() {
        server.expect(requestTo(BASE_URL + "/internal/v1/apartments/99"))
                .andExpect(method(HttpMethod.GET))
                .andRespond(withStatus(HttpStatus.NOT_FOUND)
                        .contentType(MediaType.APPLICATION_JSON)
                        .body("{\"error\":\"not found\"}"));

        PropertyNotFoundException ex = assertThrows(PropertyNotFoundException.class,
                () -> client.getApartment(99L));

        assertEquals(404, ex.getStatusCode().intValue());
        assertEquals("{\"error\":\"not found\"}", ex.getResponseBody());
        assertFalse(ex.isTransportFailure());
        assertFalse(ex.getMessage().contains(TOKEN));
        server.verify();
    }

    @Test
    void getApartmentByNumberUsesByNumberPathAndParsesSnapshot() {
        server.expect(requestTo(BASE_URL + "/internal/v1/apartments/by-number/A0001"))
                .andExpect(method(HttpMethod.GET))
                .andRespond(withSuccess("""
                        {"id":3,"apartmentNumber":"A0001","roomNumber":"201","floor":2,
                         "area":45.0,"status":"VACANT","type":"STANDARD"}
                        """, MediaType.APPLICATION_JSON));

        ApartmentSnapshot snapshot = client.getApartmentByNumber("A0001");

        assertEquals(3L, snapshot.id());
        assertEquals("A0001", snapshot.apartmentNumber());
        assertEquals("201", snapshot.roomNumber());
        assertEquals(2, snapshot.floor());
        assertEquals(45.0, snapshot.area());
        assertEquals("VACANT", snapshot.status());
        assertEquals("STANDARD", snapshot.type());
        server.verify();
    }

    @Test
    void trailingSlashInBaseUrlIsNormalized() {
        RestClient.Builder builder = RestClient.builder();
        MockRestServiceServer slashServer = MockRestServiceServer.bindTo(builder).build();
        PropertyClient slashClient = new HttpPropertyClient(builder, properties(BASE_URL + "/"));

        slashServer.expect(requestTo(BASE_URL + "/internal/v1/apartments/7"))
                .andRespond(withSuccess("""
                        {"id":7,"apartmentNumber":"A0007","roomNumber":"101",
                         "status":"VACANT"}
                        """, MediaType.APPLICATION_JSON));

        ApartmentSnapshot snapshot = slashClient.getApartment(7L);

        assertEquals(7L, snapshot.id());
        slashServer.verify();
    }

    @Test
    void listOccupantsParsesArray() {
        server.expect(requestTo(BASE_URL + "/internal/v1/apartments/3/occupants"))
                .andExpect(method(HttpMethod.GET))
                .andExpect(header(HttpPropertyClient.INTERNAL_TOKEN_HEADER, TOKEN))
                .andRespond(withSuccess("""
                        [{"residentId":102,"fullName":"Tran Thi Binh","email":"binh@example.com",
                          "phone":"0901000002","age":29,"gender":"FEMALE",
                          "status":"THUONGTRU","role":"RESIDENT"}]
                        """, MediaType.APPLICATION_JSON));

        List<Occupant> occupants = client.listOccupants(3L);

        assertEquals(1, occupants.size());
        assertEquals(102L, occupants.get(0).residentId());
        assertEquals("Tran Thi Binh", occupants.get(0).fullName());
        assertEquals(29L, occupants.get(0).age());
        server.verify();
    }

    @Test
    void removeOccupantParsesResult() {
        server.expect(requestTo(BASE_URL + "/internal/v1/apartments/3/occupants/101"))
                .andExpect(method(HttpMethod.DELETE))
                .andRespond(withSuccess("""
                        {"becameVacant": true, "apartmentStatus": "VACANT"}
                        """, MediaType.APPLICATION_JSON));

        RemoveOccupantResult result = client.removeOccupant(3L, 101L);

        assertTrue(result.becameVacant());
        assertEquals("VACANT", result.apartmentStatus());
        server.verify();
    }

    @Test
    void syncResidentApartmentsSendsFullSetAndParsesArrays() {
        server.expect(requestTo(BASE_URL + "/internal/v1/residents/101/apartments"))
                .andExpect(method(HttpMethod.PUT))
                .andExpect(header(HttpPropertyClient.INTERNAL_TOKEN_HEADER, TOKEN))
                .andExpect(content().contentTypeCompatibleWith(MediaType.APPLICATION_JSON))
                .andExpect(content().json("""
                        {"apartmentNumbers": ["A0001", "A0002"]}
                        """))
                .andRespond(withSuccess("""
                        {"added":["A0001"],"removed":["A0003"],
                         "firstOccupancyApartmentNumbers":["A0001"]}
                        """, MediaType.APPLICATION_JSON));

        Set<String> numbers = new LinkedHashSet<>(List.of("A0001", "A0002"));
        SyncApartmentsResult result = client.syncResidentApartments(101L, numbers);

        assertEquals(List.of("A0001"), result.added());
        assertEquals(List.of("A0003"), result.removed());
        assertEquals(List.of("A0001"), result.firstOccupancyApartmentNumbers());
        assertNotNull(result.added());
        assertNotNull(result.removed());
        assertNotNull(result.firstOccupancyApartmentNumbers());
        server.verify();
    }

    @Test
    void syncResidentApartmentsDefaultsMissingArraysToEmptyLists() {
        server.expect(requestTo(BASE_URL + "/internal/v1/residents/101/apartments"))
                .andExpect(method(HttpMethod.PUT))
                .andRespond(withSuccess("{}", MediaType.APPLICATION_JSON));

        SyncApartmentsResult result = client.syncResidentApartments(101L, Set.of("A0001"));

        assertNotNull(result.added());
        assertNotNull(result.removed());
        assertNotNull(result.firstOccupancyApartmentNumbers());
        assertTrue(result.added().isEmpty());
        assertTrue(result.removed().isEmpty());
        assertTrue(result.firstOccupancyApartmentNumbers().isEmpty());
        server.verify();
    }

    @Test
    void upsertResidentProjectionSendsBodyAndAccepts204() {
        server.expect(requestTo(BASE_URL + "/internal/v1/residents/101/projection"))
                .andExpect(method(HttpMethod.PUT))
                .andExpect(header(HttpPropertyClient.INTERNAL_TOKEN_HEADER, TOKEN))
                .andExpect(content().json("""
                        {"residentId":101,"fullName":"Nguyen Van An","email":"an@example.com",
                         "phone":"0901000001","age":35,"gender":"MALE",
                         "status":"THUONGTRU","role":"RESIDENT"}
                        """, true))
                .andRespond(withStatus(HttpStatus.NO_CONTENT));

        ResidentProjection projection = new ResidentProjection(
                101L, "Nguyen Van An", "an@example.com", "0901000001",
                35L, "MALE", "THUONGTRU", "RESIDENT");

        assertDoesNotThrow(() -> client.upsertResidentProjection(projection));
        server.verify();
    }

    @Test
    void deleteResidentProjectionAccepts204() {
        server.expect(requestTo(BASE_URL + "/internal/v1/residents/101/projection"))
                .andExpect(method(HttpMethod.DELETE))
                .andExpect(header(HttpPropertyClient.INTERNAL_TOKEN_HEADER, TOKEN))
                .andRespond(withStatus(HttpStatus.NO_CONTENT));

        assertDoesNotThrow(() -> client.deleteResidentProjection(101L));
        server.verify();
    }

    @Test
    void serverErrorMapsToPropertyClientExceptionWithStatusAndBody() {
        server.expect(requestTo(BASE_URL + "/internal/v1/apartments/42"))
                .andRespond(withStatus(HttpStatus.INTERNAL_SERVER_ERROR)
                        .contentType(MediaType.APPLICATION_JSON)
                        .body("{\"error\":\"internal server error\"}"));

        PropertyClientException ex = assertThrows(PropertyClientException.class,
                () -> client.getApartment(42L));

        assertEquals(500, ex.getStatusCode().intValue());
        assertEquals("{\"error\":\"internal server error\"}", ex.getResponseBody());
        assertFalse(ex.isTransportFailure());
        assertFalse(ex.getMessage().contains(TOKEN));
        server.verify();
    }

    @Test
    void transportFailureMapsToPropertyClientExceptionWithoutStatus() {
        server.expect(requestTo(BASE_URL + "/internal/v1/apartments/42"))
                .andRespond(withException(new ConnectException("connection refused")));

        PropertyClientException ex = assertThrows(PropertyClientException.class,
                () -> client.getApartment(42L));

        assertNull(ex.getStatusCode());
        assertNull(ex.getResponseBody());
        assertTrue(ex.isTransportFailure());
        assertNotNull(ex.getCause());
        assertFalse(ex.getMessage().contains(TOKEN));
        server.verify();
    }

    @Test
    void blankTokenDoesNotSendInternalTokenHeader() {
        RestClient.Builder builder = RestClient.builder();
        MockRestServiceServer noTokenServer = MockRestServiceServer.bindTo(builder).build();
        PropertyClient noTokenClient = new HttpPropertyClient(builder, new PropertyClientProperties(
                BASE_URL, "  ", Duration.ofSeconds(1), Duration.ofSeconds(2)));

        noTokenServer.expect(requestTo(BASE_URL + "/internal/v1/residents/101/projection"))
                .andExpect(method(HttpMethod.DELETE))
                .andExpect(headerDoesNotExist(HttpPropertyClient.INTERNAL_TOKEN_HEADER))
                .andRespond(withStatus(HttpStatus.NO_CONTENT));

        assertDoesNotThrow(() -> noTokenClient.deleteResidentProjection(101L));
        noTokenServer.verify();
    }

    private static PropertyClientProperties properties(String baseUrl) {
        return new PropertyClientProperties(baseUrl, TOKEN, Duration.ofSeconds(1), Duration.ofSeconds(2));
    }
}
