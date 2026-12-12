package com.example.demo.billingclient;

import com.example.demo.billingclient.dto.BillSnapshot;
import com.example.demo.billingclient.dto.FeeUnitSnapshot;
import com.example.demo.billingclient.dto.FirstOccupancyResult;
import com.example.demo.config.BillingClientConfig;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.http.HttpMethod;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.test.web.client.MockRestServiceServer;
import org.springframework.web.client.RestClient;

import java.math.BigDecimal;
import java.net.ConnectException;
import java.time.Duration;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.util.List;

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
 * Unit test thuần cho {@link HttpBillingClient}, không dựng Spring context.
 */
class BillingClientTest {

    private static final String BASE_URL = "http://billing.test";
    private static final String TOKEN = "test-billing-internal-token";

    private MockRestServiceServer server;
    private BillingClient client;

    @BeforeEach
    void setUp() {
        RestClient.Builder builder = RestClient.builder();
        server = MockRestServiceServer.bindTo(builder).build();
        client = new HttpBillingClient(builder, properties(BASE_URL));
    }

    @Test
    void createFirstOccupancySendsPathTokenAndBodyAndParsesResult() {
        server.expect(requestTo(BASE_URL + "/internal/v1/bills/first-occupancy"))
                .andExpect(method(HttpMethod.POST))
                .andExpect(header(HttpBillingClient.INTERNAL_TOKEN_HEADER, TOKEN))
                .andExpect(content().contentTypeCompatibleWith(MediaType.APPLICATION_JSON))
                .andExpect(content().json("""
                        {"apartmentNumber": "A0001", "requestId": "fo-2026-12-05-001"}
                        """, true))
                .andRespond(withSuccess("""
                        {"requestId":"fo-2026-12-05-001","created":true,"bills":[
                          {"id":1,"apartmentNumber":"A0001","billType":"FIXED_COST",
                           "amount":450000.00,"dueDate":"2026-12-31",
                           "description":"phí thuê căn hộ A0001","status":"UNPAID",
                           "createdAt":"2026-12-05T08:20:12.957",
                           "qrCodeUrl":"https://qr.test/1","transactionId":null,
                           "lastCheckTime":null,"paymentError":null,
                           "paymentReferenceCode":"RF123456","invoiceId":null,
                           "paid":false}
                        ]}
                        """, MediaType.APPLICATION_JSON));

        FirstOccupancyResult result = client.createFirstOccupancyBills("A0001", "fo-2026-12-05-001");

        assertEquals("fo-2026-12-05-001", result.requestId());
        assertTrue(result.created());
        assertEquals(1, result.bills().size());

        BillSnapshot bill = result.bills().get(0);
        assertEquals(1L, bill.id());
        assertEquals("A0001", bill.apartmentNumber());
        assertEquals("FIXED_COST", bill.billType());
        assertEquals(0, new BigDecimal("450000.00").compareTo(bill.amount()));
        assertEquals(LocalDate.of(2026, 12, 31), bill.dueDate());
        assertEquals("phí thuê căn hộ A0001", bill.description());
        assertEquals("UNPAID", bill.status());
        assertEquals(LocalDateTime.of(2026, 12, 5, 8, 20, 12, 957_000_000), bill.createdAt());
        assertEquals("https://qr.test/1", bill.qrCodeUrl());
        assertNull(bill.transactionId());
        assertNull(bill.lastCheckTime());
        assertNull(bill.paymentError());
        assertEquals("RF123456", bill.paymentReferenceCode());
        assertNull(bill.invoiceId());
        assertFalse(bill.paid());
        server.verify();
    }

    @Test
    void createFirstOccupancyDefaultsMissingBillsToEmptyList() {
        server.expect(requestTo(BASE_URL + "/internal/v1/bills/first-occupancy"))
                .andExpect(method(HttpMethod.POST))
                .andRespond(withSuccess("""
                        {"requestId":"fo-2","created":false}
                        """, MediaType.APPLICATION_JSON));

        FirstOccupancyResult result = client.createFirstOccupancyBills("A0002", "fo-2");

        assertEquals("fo-2", result.requestId());
        assertFalse(result.created());
        assertNotNull(result.bills());
        assertTrue(result.bills().isEmpty());
        server.verify();
    }

    @Test
    void listBillsByApartmentSendsEncodedStatusFilterAndParsesList() {
        server.expect(requestTo(BASE_URL + "/internal/v1/bills?apartmentNumber=A0001&status=UNPAID%7CPAID"))
                .andExpect(method(HttpMethod.GET))
                .andExpect(header(HttpBillingClient.INTERNAL_TOKEN_HEADER, TOKEN))
                .andRespond(withSuccess("""
                        [
                          {"id":1,"apartmentNumber":"A0001","billType":"FIXED_COST",
                           "amount":450000,"dueDate":"2026-12-31","description":"rent",
                           "status":"UNPAID","createdAt":"2026-12-01T00:00:00",
                           "qrCodeUrl":null,"transactionId":null,"lastCheckTime":null,
                           "paymentError":null,"paymentReferenceCode":null,
                           "invoiceId":null,"paid":false},
                          {"id":2,"apartmentNumber":"A0001","billType":"SERVICE_COST",
                           "amount":67500.50,"dueDate":null,"description":"service",
                           "status":"PAID","createdAt":"2026-12-02T10:15:30.5",
                           "qrCodeUrl":null,"transactionId":"TX-2",
                           "lastCheckTime":"2026-12-03T09:00:00","paymentError":null,
                           "paymentReferenceCode":"RF2","invoiceId":77,"paid":true}
                        ]
                        """, MediaType.APPLICATION_JSON));

        List<BillSnapshot> bills = client.listBillsByApartment("A0001", List.of("UNPAID", "PAID"));

        assertEquals(2, bills.size());
        assertEquals("UNPAID", bills.get(0).status());
        assertEquals(LocalDate.of(2026, 12, 31), bills.get(0).dueDate());
        assertNull(bills.get(0).qrCodeUrl());
        assertEquals("PAID", bills.get(1).status());
        assertEquals("TX-2", bills.get(1).transactionId());
        assertEquals(77L, bills.get(1).invoiceId());
        assertTrue(bills.get(1).paid());
        assertEquals(LocalDateTime.of(2026, 12, 2, 10, 15, 30, 500_000_000), bills.get(1).createdAt());
        server.verify();
    }

    @Test
    void listBillsByApartmentOmitsStatusWhenNullOrEmpty() {
        server.expect(requestTo(BASE_URL + "/internal/v1/bills?apartmentNumber=A0002"))
                .andExpect(method(HttpMethod.GET))
                .andRespond(withSuccess("[]", MediaType.APPLICATION_JSON));
        server.expect(requestTo(BASE_URL + "/internal/v1/bills?apartmentNumber=A0002"))
                .andExpect(method(HttpMethod.GET))
                .andRespond(withSuccess("[]", MediaType.APPLICATION_JSON));

        assertTrue(client.listBillsByApartment("A0002", null).isEmpty());
        assertTrue(client.listBillsByApartment("A0002", List.of()).isEmpty());
        server.verify();
    }

    @Test
    void getBillParsesNullableFields() {
        server.expect(requestTo(BASE_URL + "/internal/v1/bills/9"))
                .andExpect(method(HttpMethod.GET))
                .andExpect(header(HttpBillingClient.INTERNAL_TOKEN_HEADER, TOKEN))
                .andRespond(withSuccess("""
                        {"id":9,"apartmentNumber":"A0003","billType":"OTHER",
                         "amount":1234.50,"dueDate":null,"description":null,
                         "status":"UNPAID","createdAt":"2026-12-05T08:20:12",
                         "qrCodeUrl":null,"transactionId":null,"lastCheckTime":null,
                         "paymentError":null,"paymentReferenceCode":null,
                         "invoiceId":null,"paid":false}
                        """, MediaType.APPLICATION_JSON));

        BillSnapshot bill = client.getBill(9L);

        assertEquals(9L, bill.id());
        assertEquals("A0003", bill.apartmentNumber());
        assertEquals(0, new BigDecimal("1234.50").compareTo(bill.amount()));
        assertNull(bill.dueDate());
        assertNull(bill.description());
        assertNull(bill.qrCodeUrl());
        assertNull(bill.transactionId());
        assertNull(bill.lastCheckTime());
        assertNull(bill.paymentError());
        assertNull(bill.paymentReferenceCode());
        assertNull(bill.invoiceId());
        assertEquals(LocalDateTime.of(2026, 12, 5, 8, 20, 12), bill.createdAt());
        assertFalse(bill.paid());
        server.verify();
    }

    @Test
    void getBillMaps404ToBillingNotFoundException() {
        server.expect(requestTo(BASE_URL + "/internal/v1/bills/99"))
                .andExpect(method(HttpMethod.GET))
                .andRespond(withStatus(HttpStatus.NOT_FOUND)
                        .contentType(MediaType.APPLICATION_JSON)
                        .body("{\"error\":\"not found\"}"));

        BillingNotFoundException ex = assertThrows(BillingNotFoundException.class,
                () -> client.getBill(99L));

        assertEquals(404, ex.getStatusCode().intValue());
        assertEquals("{\"error\":\"not found\"}", ex.getResponseBody());
        assertFalse(ex.isTransportFailure());
        assertFalse(ex.getMessage().contains(TOKEN));
        server.verify();
    }

    @Test
    void listBillsByReferenceUsesReferencePathAndParsesList() {
        server.expect(requestTo(BASE_URL + "/internal/v1/bills/by-reference/RF123456"))
                .andExpect(method(HttpMethod.GET))
                .andExpect(header(HttpBillingClient.INTERNAL_TOKEN_HEADER, TOKEN))
                .andRespond(withSuccess("""
                        [{"id":4,"apartmentNumber":"A0004","billType":"WATER",
                          "amount":90000,"dueDate":"2026-12-20","description":"water",
                          "status":"PAID","createdAt":"2026-12-01T00:00:00",
                          "qrCodeUrl":null,"transactionId":null,
                          "lastCheckTime":"2026-12-04T12:00:00","paymentError":null,
                          "paymentReferenceCode":"RF123456","invoiceId":null,"paid":true}]
                        """, MediaType.APPLICATION_JSON));

        List<BillSnapshot> bills = client.listBillsByReference("RF123456");

        assertEquals(1, bills.size());
        assertEquals("RF123456", bills.get(0).paymentReferenceCode());
        assertTrue(bills.get(0).paid());
        server.verify();
    }

    @Test
    void confirmManualPaymentSendsPathTokenAndBodyAndParsesResult() {
        server.expect(requestTo(BASE_URL + "/internal/v1/bills/5/payments/manual"))
                .andExpect(method(HttpMethod.POST))
                .andExpect(header(HttpBillingClient.INTERNAL_TOKEN_HEADER, TOKEN))
                .andExpect(content().contentTypeCompatibleWith(MediaType.APPLICATION_JSON))
                .andExpect(content().json("""
                        {"requestId":"pay-2026-12-05-001","confirmedBy":"admin"}
                        """, true))
                .andRespond(withSuccess("""
                        {"id":5,"apartmentNumber":"A0005","billType":"CONTRIBUTION",
                         "amount":100000,"dueDate":"2026-12-31","description":"fund",
                         "status":"PAID","createdAt":"2026-12-01T00:00:00",
                         "qrCodeUrl":null,"transactionId":"MANUAL-5",
                         "lastCheckTime":"2026-12-05T09:00:00","paymentError":null,
                         "paymentReferenceCode":"RF5","invoiceId":88,"paid":true}
                        """, MediaType.APPLICATION_JSON));

        BillSnapshot bill = client.confirmManualPayment(5L, "pay-2026-12-05-001", "admin");

        assertEquals(5L, bill.id());
        assertEquals("PAID", bill.status());
        assertEquals("MANUAL-5", bill.transactionId());
        assertTrue(bill.paid());
        server.verify();
    }

    @Test
    void confirmManualPaymentMaps409ToBillingConflictException() {
        server.expect(requestTo(BASE_URL + "/internal/v1/bills/6/payments/manual"))
                .andExpect(method(HttpMethod.POST))
                .andRespond(withStatus(HttpStatus.CONFLICT)
                        .contentType(MediaType.APPLICATION_JSON)
                        .body("{\"error\":\"already paid\"}"));

        BillingConflictException ex = assertThrows(BillingConflictException.class,
                () -> client.confirmManualPayment(6L, "pay-6", "admin"));

        assertEquals(409, ex.getStatusCode().intValue());
        assertEquals("{\"error\":\"already paid\"}", ex.getResponseBody());
        assertFalse(ex.isTransportFailure());
        assertFalse(ex.getMessage().contains(TOKEN));
        server.verify();
    }

    @Test
    void other4xxMapsToBillingClientException() {
        server.expect(requestTo(BASE_URL + "/internal/v1/bills/first-occupancy"))
                .andExpect(method(HttpMethod.POST))
                .andRespond(withStatus(HttpStatus.BAD_REQUEST)
                        .contentType(MediaType.APPLICATION_JSON)
                        .body("{\"error\":\"invalid request\"}"));

        BillingClientException ex = assertThrows(BillingClientException.class,
                () -> client.createFirstOccupancyBills("", "bad"));

        assertEquals(400, ex.getStatusCode().intValue());
        assertEquals("{\"error\":\"invalid request\"}", ex.getResponseBody());
        server.verify();
    }

    @Test
    void serverErrorMapsToBillingClientExceptionWithStatusAndBody() {
        server.expect(requestTo(BASE_URL + "/internal/v1/fee-units"))
                .andRespond(withStatus(HttpStatus.INTERNAL_SERVER_ERROR)
                        .contentType(MediaType.APPLICATION_JSON)
                        .body("{\"error\":\"internal server error\"}"));

        BillingClientException ex = assertThrows(BillingClientException.class,
                () -> client.getFeeUnit());

        assertEquals(500, ex.getStatusCode().intValue());
        assertEquals("{\"error\":\"internal server error\"}", ex.getResponseBody());
        assertFalse(ex.isTransportFailure());
        assertFalse(ex.getMessage().contains(TOKEN));
        server.verify();
    }

    @Test
    void transportFailureMapsToBillingClientExceptionWithoutStatus() {
        server.expect(requestTo(BASE_URL + "/internal/v1/bills/42"))
                .andRespond(withException(new ConnectException("connection refused")));

        BillingClientException ex = assertThrows(BillingClientException.class,
                () -> client.getBill(42L));

        assertNull(ex.getStatusCode());
        assertNull(ex.getResponseBody());
        assertTrue(ex.isTransportFailure());
        assertNotNull(ex.getCause());
        assertFalse(ex.getMessage().contains(TOKEN));
        server.verify();
    }

    @Test
    void feeUnitParsesPascalCaseJsonFromBillingService() {
        server.expect(requestTo(BASE_URL + "/internal/v1/fee-units"))
                .andExpect(method(HttpMethod.GET))
                .andExpect(header(HttpBillingClient.INTERNAL_TOKEN_HEADER, TOKEN))
                .andRespond(withSuccess("""
                        {"ID":1,"ApartmentPricePerM2":300000,"ServiceFeePerM2":15000,
                         "MotorbikeParkingFeeByMonth":100000,"MotorbikeParkingFeeByHour":5000,
                         "CarParkingFeeByMonth":1500000,"CarParkingFeeByHour":15000,
                         "WaterFeePerM3":15000,"ElectricityFeePerKWh":3500}
                        """, MediaType.APPLICATION_JSON));

        FeeUnitSnapshot feeUnit = client.getFeeUnit();

        assertEquals(1L, feeUnit.id());
        assertEquals(300000L, feeUnit.apartmentPricePerM2());
        assertEquals(15000L, feeUnit.serviceFeePerM2());
        assertEquals(100000L, feeUnit.motorbikeParkingFeeByMonth());
        assertEquals(5000L, feeUnit.motorbikeParkingFeeByHour());
        assertEquals(1500000L, feeUnit.carParkingFeeByMonth());
        assertEquals(15000L, feeUnit.carParkingFeeByHour());
        assertEquals(15000L, feeUnit.waterFeePerM3());
        assertEquals(3500L, feeUnit.electricityFeePerKWh());
        server.verify();
    }

    @Test
    void feeUnitParsesCamelCaseJson() {
        server.expect(requestTo(BASE_URL + "/internal/v1/fee-units"))
                .andRespond(withSuccess("""
                        {"id":1,"apartmentPricePerM2":300001,"serviceFeePerM2":15001,
                         "motorbikeParkingFeeByMonth":100001,"motorbikeParkingFeeByHour":5001,
                         "carParkingFeeByMonth":1500001,"carParkingFeeByHour":15001,
                         "waterFeePerM3":15001,"electricityFeePerKWh":3501}
                        """, MediaType.APPLICATION_JSON));

        FeeUnitSnapshot feeUnit = client.getFeeUnit();

        assertEquals(300001L, feeUnit.apartmentPricePerM2());
        assertEquals(3501L, feeUnit.electricityFeePerKWh());
        server.verify();
    }

    @Test
    void blankTokenDoesNotSendInternalTokenHeader() {
        RestClient.Builder builder = RestClient.builder();
        MockRestServiceServer noTokenServer = MockRestServiceServer.bindTo(builder).build();
        BillingClient noTokenClient = new HttpBillingClient(builder, new BillingClientProperties(
                BASE_URL, "  ", Duration.ofSeconds(1), Duration.ofSeconds(2)));

        noTokenServer.expect(requestTo(BASE_URL + "/internal/v1/fee-units"))
                .andExpect(method(HttpMethod.GET))
                .andExpect(headerDoesNotExist(HttpBillingClient.INTERNAL_TOKEN_HEADER))
                .andRespond(withSuccess("""
                        {"ID":1,"ApartmentPricePerM2":1,"ServiceFeePerM2":1,
                         "MotorbikeParkingFeeByMonth":1,"MotorbikeParkingFeeByHour":1,
                         "CarParkingFeeByMonth":1,"CarParkingFeeByHour":1,
                         "WaterFeePerM3":1,"ElectricityFeePerKWh":1}
                        """, MediaType.APPLICATION_JSON));

        assertDoesNotThrow(noTokenClient::getFeeUnit);
        noTokenServer.verify();
    }

    @Test
    void trailingSlashInBaseUrlIsNormalized() {
        RestClient.Builder builder = RestClient.builder();
        MockRestServiceServer slashServer = MockRestServiceServer.bindTo(builder).build();
        BillingClient slashClient = new HttpBillingClient(builder, properties(BASE_URL + "/"));

        slashServer.expect(requestTo(BASE_URL + "/internal/v1/bills/7"))
                .andRespond(withSuccess("""
                        {"id":7,"apartmentNumber":"A0007","billType":"OTHER",
                         "amount":1,"dueDate":null,"description":null,"status":"UNPAID",
                         "createdAt":"2026-12-05T00:00:00","qrCodeUrl":null,
                         "transactionId":null,"lastCheckTime":null,"paymentError":null,
                         "paymentReferenceCode":null,"invoiceId":null,"paid":false}
                        """, MediaType.APPLICATION_JSON));

        assertEquals(7L, slashClient.getBill(7L).id());
        slashServer.verify();
    }

    @Test
    void propertiesApplyDefaultsAndTrimToken() {
        BillingClientProperties defaults = new BillingClientProperties(null, null, null, null);

        assertEquals("http://localhost:8081", defaults.baseUrl());
        assertEquals("", defaults.internalToken());
        assertNotNull(defaults.connectTimeout());
        assertNotNull(defaults.readTimeout());
        assertEquals(Duration.ofSeconds(2), defaults.connectTimeout());
        assertEquals(Duration.ofSeconds(5), defaults.readTimeout());

        BillingClientProperties trimmed = new BillingClientProperties(
                "  " + BASE_URL + "///  ", "  token  ", Duration.ofSeconds(3), Duration.ofSeconds(4));
        assertEquals(BASE_URL, trimmed.baseUrl());
        assertEquals("token", trimmed.internalToken());
    }

    @Test
    void configBeanIsCreatedAndTimeoutsAreNonNull() {
        BillingClientProperties properties = new BillingClientProperties(
                BASE_URL, TOKEN, Duration.ofMillis(500), Duration.ofSeconds(3));

        BillingClient bean = new BillingClientConfig().billingClient(RestClient.builder(), properties);

        assertNotNull(bean);
        assertNotNull(properties.connectTimeout());
        assertNotNull(properties.readTimeout());
    }

    private static BillingClientProperties properties(String baseUrl) {
        return new BillingClientProperties(baseUrl, TOKEN, Duration.ofSeconds(1), Duration.ofSeconds(2));
    }
}
