package com.example.orchestrator.controller;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.*;
import org.springframework.web.client.RestClient;

import java.util.Map;

@RestController
@RequestMapping("/api/orchestrator/residents")
public class ResidentOrchestratorController {

    private final RestClient restClient;
    private final String authUserServiceUrl;
    private final String apartmentServiceUrl;

    public ResidentOrchestratorController(
            RestClient.Builder restClientBuilder,
            @Value("${services.auth-user-url}") String authUserServiceUrl,
            @Value("${services.apartment-url}") String apartmentServiceUrl) {
        this.restClient = restClientBuilder.build();
        this.authUserServiceUrl = authUserServiceUrl;
        this.apartmentServiceUrl = apartmentServiceUrl;
    }

    /**
     * Saga: Create user in auth-user-service -> create/assign resident in apartment-service.
     * Compensates by deleting the created user if resident assignment fails.
     */
    @PostMapping
    @SuppressWarnings("unchecked")
    public ResponseEntity<?> registerResidentWithUser(@RequestBody Map<String, Object> request) {
        Map<String, Object> createdUser = restClient.post()
                .uri(authUserServiceUrl + "/api/register")
                .body(request)
                .retrieve()
                .body(Map.class);

        Object userId = createdUser != null ? createdUser.get("id") : null;

        try {
            Object resident = restClient.post()
                    .uri(apartmentServiceUrl + "/api/residents")
                    .body(request)
                    .retrieve()
                    .body(Object.class);
            return ResponseEntity.ok(Map.of("user", createdUser, "resident", resident));
        } catch (Exception ex) {
            if (userId != null) {
                try {
                    restClient.delete()
                            .uri(authUserServiceUrl + "/api/admin/users/" + userId)
                            .retrieve()
                            .toBodilessEntity();
                } catch (Exception ignored) {
                }
            }
            throw ex;
        }
    }
}
