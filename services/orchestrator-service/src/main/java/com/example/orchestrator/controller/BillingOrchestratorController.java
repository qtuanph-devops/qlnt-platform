package com.example.orchestrator.controller;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.*;
import org.springframework.web.client.RestClient;

import java.util.List;
import java.util.Map;

@RestController
@RequestMapping("/api/orchestrator/bills")
public class BillingOrchestratorController {

    private final RestClient restClient;
    private final String apartmentServiceUrl;
    private final String billingServiceUrl;
    private final String notificationServiceUrl;

    public BillingOrchestratorController(
            RestClient.Builder restClientBuilder,
            @Value("${services.apartment-url}") String apartmentServiceUrl,
            @Value("${services.billing-url}") String billingServiceUrl,
            @Value("${services.notification-url}") String notificationServiceUrl) {
        this.restClient = restClientBuilder.build();
        this.apartmentServiceUrl = apartmentServiceUrl;
        this.billingServiceUrl = billingServiceUrl;
        this.notificationServiceUrl = notificationServiceUrl;
    }

    /**
     * Saga: Create bill -> update apartment billIds -> send notification.
     * Compensates by deleting the created bill if apartment update fails.
     */
    @PostMapping
    @SuppressWarnings("unchecked")
    public ResponseEntity<?> createBillWithNotification(@RequestBody Map<String, Object> billRequest) {
        Map<String, Object> createdBill = restClient.post()
                .uri(billingServiceUrl + "/api/admin/bills")
                .body(billRequest)
                .retrieve()
                .body(Map.class);

        Object billId = createdBill != null ? createdBill.get("id") : null;

        try {
            String apartmentNumber = String.valueOf(billRequest.get("apartmentNumber"));
            restClient.post()
                    .uri(apartmentServiceUrl + "/api/admin/apartments/" + apartmentNumber + "/bills/" + billId)
                    .retrieve()
                    .toBodilessEntity();
        } catch (Exception ex) {
            if (billId != null) {
                try {
                    restClient.delete()
                            .uri(billingServiceUrl + "/api/admin/bills/" + billId)
                            .retrieve()
                            .toBodilessEntity();
                } catch (Exception ignored) {
                }
            }
            throw ex;
        }

        try {
            restClient.post()
                    .uri(notificationServiceUrl + "/api/admin/notifications/internal/bill-created")
                    .body(billRequest)
                    .retrieve()
                    .toBodilessEntity();
        } catch (Exception ignored) {
        }

        return ResponseEntity.ok(createdBill);
    }

    /**
     * Delegates initial apartment bill calculation and creation to billing-service.
     */
    @PostMapping("/initial-apartment")
    public ResponseEntity<?> createInitialApartmentBills(@RequestBody Map<String, Object> request) {
        Object result = restClient.post()
                .uri(billingServiceUrl + "/api/admin/bills/initial-apartment")
                .body(request)
                .retrieve()
                .body(Object.class);
        return ResponseEntity.ok(result);
    }

    /**
     * Sends payment confirmation notifications to all residents of the billed apartment.
     */
    @PostMapping("/payment-confirmation")
    public ResponseEntity<?> sendPaymentConfirmation(@RequestBody Map<String, Object> billInfo) {
        String apartmentNumber = String.valueOf(billInfo.get("apartmentNumber"));
        List<?> residents = restClient.get()
                .uri(apartmentServiceUrl + "/api/apartments/" + apartmentNumber + "/residents")
                .retrieve()
                .body(List.class);

        if (residents != null && !residents.isEmpty()) {
            restClient.post()
                    .uri(notificationServiceUrl + "/api/admin/send-noti")
                    .body(Map.of(
                            "residentIds", residents,
                            "message", "Thanh toán thành công hóa đơn cho căn hộ " + apartmentNumber
                    ))
                    .retrieve()
                    .toBodilessEntity();
        }
        return ResponseEntity.ok(Map.of("status", "confirmation sent"));
    }

    /**
     * Triggers payment reminder notifications for due bills.
     */
    @PostMapping("/reminders")
    public ResponseEntity<?> sendPaymentReminders(@RequestBody Map<String, Object> reminderRequest) {
        restClient.post()
                .uri(notificationServiceUrl + "/api/admin/send-noti")
                .body(reminderRequest)
                .retrieve()
                .toBodilessEntity();
        return ResponseEntity.ok(Map.of("status", "reminders sent"));
    }

    /**
     * Filters bills by floor(s) by resolving apartmentNumbers from apartment-service first.
     */
    @PostMapping("/filter")
    public ResponseEntity<?> filterBillsByFloors(@RequestBody Map<String, Object> filterParams) {
        Object result = restClient.post()
                .uri(billingServiceUrl + "/api/admin/bills/filter")
                .body(filterParams)
                .retrieve()
                .body(Object.class);
        return ResponseEntity.ok(result != null ? result : List.of());
    }
}
