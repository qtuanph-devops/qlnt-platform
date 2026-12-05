package com.example.orchestrator.controller;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.*;
import org.springframework.web.client.RestClient;

import java.util.Collections;
import java.util.HashMap;
import java.util.Map;

@RestController
@CrossOrigin
public class ApartmentDetailOrchestratorController {

    private final RestClient restClient;
    private final String apartmentServiceUrl;
    private final String billingServiceUrl;

    public ApartmentDetailOrchestratorController(
            RestClient.Builder restClientBuilder,
            @Value("${services.apartment-url}") String apartmentServiceUrl,
            @Value("${services.billing-url}") String billingServiceUrl) {
        this.restClient = restClientBuilder.build();
        this.apartmentServiceUrl = apartmentServiceUrl;
        this.billingServiceUrl = billingServiceUrl;
    }

    /**
     * Matches legacy GET /api/user/apartment-detail?apartmentNumber=...
     * Aggregates apartment, residents (from apartment-service), and bills (from billing-service).
     */
    @GetMapping({"/api/user/apartment-detail", "/api/orchestrator/apartments/{apartmentNumber}/detail"})
    @SuppressWarnings("unchecked")
    public ResponseEntity<?> getApartmentDetailWithBills(
            @RequestParam(value = "apartmentNumber", required = false) String queryApartmentNumber,
            @PathVariable(value = "apartmentNumber", required = false) String pathApartmentNumber) {

        String apartmentNumber = queryApartmentNumber != null ? queryApartmentNumber : pathApartmentNumber;
        Map<String, Object> detail = restClient.get()
                .uri(apartmentServiceUrl + "/api/user/apartment-detail?apartmentNumber=" + apartmentNumber)
                .retrieve()
                .body(Map.class);

        Object bills = restClient.get()
                .uri(billingServiceUrl + "/api/bills/apartment/" + apartmentNumber)
                .retrieve()
                .body(Object.class);

        Map<String, Object> response = new HashMap<>();
        response.put("apartment", detail != null ? detail.getOrDefault("apartment", Map.of()) : Map.of());
        response.put("residents", detail != null ? detail.getOrDefault("residents", Collections.emptySet()) : Collections.emptySet());
        response.put("bills", bills != null ? bills : Collections.emptySet());

        return ResponseEntity.ok(response);
    }
}
