package com.example.orchestrator.controller;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.*;
import org.springframework.web.client.RestClient;

import java.util.Map;

@RestController
@RequestMapping("/api/orchestrator/apartments")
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
     * Aggregates apartment details and its bills for the user apartment detail view.
     */
    @GetMapping("/{apartmentNumber}/detail")
    public ResponseEntity<?> getApartmentDetailWithBills(@PathVariable String apartmentNumber) {
        Object apartment = restClient.get()
                .uri(apartmentServiceUrl + "/api/apartments/" + apartmentNumber)
                .retrieve()
                .body(Object.class);

        Object bills = restClient.get()
                .uri(billingServiceUrl + "/api/bills/apartment/" + apartmentNumber)
                .retrieve()
                .body(Object.class);

        return ResponseEntity.ok(Map.of(
                "apartment", apartment != null ? apartment : Map.of(),
                "bills", bills != null ? bills : java.util.List.of()
        ));
    }
}
