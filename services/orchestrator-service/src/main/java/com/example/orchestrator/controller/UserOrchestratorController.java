package com.example.orchestrator.controller;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.*;
import org.springframework.web.client.RestClient;

import java.util.Map;

@RestController
@RequestMapping("/api/orchestrator/users")
public class UserOrchestratorController {

    private final RestClient restClient;
    private final String authUserServiceUrl;
    private final String apartmentServiceUrl;

    public UserOrchestratorController(
            RestClient.Builder restClientBuilder,
            @Value("${services.auth-user-url}") String authUserServiceUrl,
            @Value("${services.apartment-url}") String apartmentServiceUrl) {
        this.restClient = restClientBuilder.build();
        this.authUserServiceUrl = authUserServiceUrl;
        this.apartmentServiceUrl = apartmentServiceUrl;
    }

    /**
     * Enriches user home info from auth-user-service with resident details from apartment-service.
     */
    @GetMapping("/home/{userId}")
    @SuppressWarnings("unchecked")
    public ResponseEntity<?> getUserHomeWithResident(@PathVariable Long userId) {
        Map<String, Object> userInfo = restClient.get()
                .uri(authUserServiceUrl + "/api/admin/users/resident-info/" + userId)
                .retrieve()
                .body(Map.class);

        Object residentId = userInfo != null ? userInfo.get("residentId") : null;
        Object resident = null;
        if (residentId != null) {
            resident = restClient.get()
                    .uri(apartmentServiceUrl + "/api/residents/" + residentId)
                    .retrieve()
                    .body(Object.class);
        }

        return ResponseEntity.ok(Map.of(
                "user", userInfo != null ? userInfo : Map.of(),
                "resident", resident != null ? resident : Map.of()
        ));
    }
}
