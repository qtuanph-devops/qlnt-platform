# Proposal: Refactor Monolith Backend to Microservices

## Why

The current `Backend/` application is a single Spring Boot 3.4.3 monolith (`com.example.demo`) handling authentication, user management, apartment & fee unit management, resident management, billing, and notifications. Refactoring into independent microservices enables independent scaling, deployment, and fault isolation on Kubernetes while preserving the existing REST API contract for the React `FrontEnd/` SPA.

## What Changes

- **Add API Gateway (`api-gateway`)**: Single entry point (Spring Cloud Gateway) routing external requests from `FrontEnd/` to internal microservices and validating JWT tokens.
- **Extract `auth-user-service`**: Handles authentication, registration, forgot password, OTP (Redis), email sending, and user/admin user management.
- **Extract `apartment-service`**: Handles apartment, fee unit (`ApartmentFeeUnit`), and resident (`Resident`) management.
- **Extract `billing-service`**: Handles bill (`Bill`) creation, calculation, and payment status queries.
- **Extract `notification-service`**: Handles system and manual notifications (`Notification`, `ManualNotification`).
- **Kubernetes-native Service Discovery**: Rely on Kubernetes `Service` + CoreDNS (no standalone Eureka registry).
- **Update `FrontEnd/` API configuration**: Point `apiConfig.js` to the `api-gateway` endpoint without breaking existing UI routes or DTOs.

## Capabilities

### New Capabilities
- `microservices-architecture`: Decomposes the monolith into 4 domain services behind an API Gateway, using Kubernetes Service Discovery and isolated schemas/databases.

### Modified Capabilities
- None (external REST API contracts for `FrontEnd/` remain backward-compatible).

## Impact

- **Backend**: `Backend/` monolith will be superseded by `services/api-gateway`, `services/auth-user-service`, `services/apartment-service`, `services/billing-service`, and `services/notification-service`.
- **FrontEnd**: `FrontEnd/src/services/apiConfig.js` updated to target the API Gateway URL.
- **Infrastructure**: Kubernetes manifests (`k8s/`) for deployment.
