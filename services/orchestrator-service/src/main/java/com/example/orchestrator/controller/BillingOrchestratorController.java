package com.example.orchestrator.controller;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.*;
import org.springframework.web.client.RestClient;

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
            // Notification is best-effort; do not roll back committed bill
        }

        return ResponseEntity.ok(createdBill);
    }
}
