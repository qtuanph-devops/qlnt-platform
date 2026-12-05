package com.example.orchestrator.controller;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.*;
import org.springframework.web.client.RestClient;

import java.util.List;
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

    /**
     * Matches legacy POST /api/residents/filter.
     * Filters residents in apartment-service and merges user fields (userId, name, role, activation).
     */
    @PostMapping({"/filter", "/../residents/filter"})
    @SuppressWarnings("unchecked")
    public ResponseEntity<?> filterResidentsWithUsers(@RequestBody Map<String, Object> filterParams) {
        List<Map<String, Object>> residents = restClient.post()
                .uri(apartmentServiceUrl + "/api/residents/filter")
                .body(filterParams)
                .retrieve()
                .body(List.class);

        List<Map<String, Object>> users = restClient.get()
                .uri(authUserServiceUrl + "/api/admin/users")
                .retrieve()
                .body(List.class);

        Map<Object, Map<String, Object>> userByResidentId = new java.util.HashMap<>();
        if (users != null) {
            for (Map<String, Object> u : users) {
                Object resId = u.get("residentId");
                if (resId != null) {
                    userByResidentId.putIfAbsent(String.valueOf(resId), u);
                }
            }
        }

        List<Map<String, Object>> merged = new java.util.ArrayList<>();
        if (residents != null) {
            for (Map<String, Object> r : residents) {
                Map<String, Object> item = new java.util.HashMap<>(r);
                Object id = r.get("id");
                Map<String, Object> user = id != null ? userByResidentId.get(String.valueOf(id)) : null;
                if (user != null) {
                    item.put("userId", user.get("id"));
                    item.put("name", user.get("name"));
                    item.put("role", user.get("role"));
                    item.put("activation", user.get("activation"));
                }
                merged.add(item);
            }
        }

        return ResponseEntity.ok(merged);
    }

    /**
     * Coordinates user + resident update across auth-user-service and apartment-service.
     */
    @PutMapping("/{userId}")
    public ResponseEntity<?> updateResidentAndUser(@PathVariable Long userId, @RequestBody Map<String, Object> payload) {
        restClient.post()
                .uri(authUserServiceUrl + "/api/admin/users/edit/" + userId)
                .body(payload)
                .retrieve()
                .toBodilessEntity();

        restClient.put()
                .uri(apartmentServiceUrl + "/api/residents/" + userId)
                .body(payload)
                .retrieve()
                .toBodilessEntity();

        return ResponseEntity.ok(Map.of("status", "updated", "userId", userId));
    }

    /**
     * Coordinates user + resident deletion across auth-user-service and apartment-service.
     */
    @DeleteMapping("/{userId}")
    public ResponseEntity<?> deleteResidentAndUser(@PathVariable Long userId) {
        restClient.post()
                .uri(authUserServiceUrl + "/api/admin/users/delete/" + userId)
                .retrieve()
                .toBodilessEntity();

        restClient.delete()
                .uri(apartmentServiceUrl + "/api/residents/" + userId)
                .retrieve()
                .toBodilessEntity();

        return ResponseEntity.ok(Map.of("status", "deleted", "userId", userId));
    }
}
