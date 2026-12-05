# Design: Monolith to Microservices Refactoring

## Context

The existing `Backend/` is a Spring Boot 3.4.3 (Java 17) monolith using MySQL (Spring Data JPA) and Redis (for OTP). The `FrontEnd/` is a React 18 SPA (Horizon UI Chakra) communicating via `axios` (`FrontEnd/src/services/apiConfig.js`) with JWT authentication.

## Goals / Non-Goals

**Goals:**
- Split `Backend/` into `api-gateway` + 4 domain services (`auth-user-service`, `apartment-service`, `billing-service`, `notification-service`).
- Preserve all existing REST API paths and JSON DTOs consumed by `FrontEnd/`.
- Support Kubernetes (`k8s/`) deployment using DNS-based service discovery.

**Non-Goals:**
- Rewriting `FrontEnd/` UI components or changing business logic.
- Adding a standalone Eureka Service Registry (Kubernetes Service + CoreDNS handles discovery).

## Architecture

```text
+------------------+       +-----------------------------------+
|  FrontEnd (SPA)  | ----> |  api-gateway (Spring Cloud GW)    |
+------------------+       +-----------------------------------+
                              |        |          |          |
          +-------------------+        |          |          +-------------------+
          v                            v          v                              v
+-------------------+   +-------------------+   +-------------------+   +----------------------+
| auth-user-service |   | apartment-service |   |  billing-service  |   | notification-service |
| (Auth, User, OTP) |   | (Apt, Fee, Resid) |   | (Bill)            |   | (Notify, Manual)     |
+-------------------+   +-------------------+   +-------------------+   +----------------------+
     |         |                  |                       |                        |
   MySQL     Redis              MySQL                   MySQL                    MySQL
```

### Service Mapping from Monolith

1. **`auth-user-service`**
   - Controllers: `AuthController`, `RegisterController`, `RegisterAuthController`, `ForgotPasswordController`, `UserController`, `AdminController`, `AdminListUserController`
   - Entities: `User`, `ChangePasswordRequest`
   - Services: `UserService`, `CustomUserDetailsService`, `JwtService`, `OTPService`, `MailService`
2. **`apartment-service`**
   - Controllers: `ApartmentAPIController`, `AdminListApartmentController`, `UserApartmentDetailController`, `ResidentController`
   - Entities: `Apartment`, `ApartmentFeeUnit`, `Resident`
   - Services: `ApartmentService`, `ApartmentFeeUnitService`, `ResidentService`
3. **`billing-service`**
   - Controllers: `AdminBillController`, `BillAPIController`
   - Entities: `Bill`
   - Services: `BillService`
4. **`notification-service`**
   - Controllers: `AdminNotificationController`
   - Entities: `Notification`, `ManualNotification`
   - Services: `NotificationService`, `ManualNotificationService`
5. **`orchestrator-service`** (Saga Orchestrator, port `8085`)
   - **Purpose**: Coordinates multi-service workflows so the 4 domain services never call each other directly.
   - **Responsibilities**:
     - Sequential execution & data aggregation across `auth-user-service`, `apartment-service`, `billing-service`, and `notification-service` (e.g., creating a bill and triggering resident notifications, or registering a resident with an apartment).
     - Saga compensation / rollback handling when a downstream step fails.
     - Decoupling domain services from knowing each other's endpoints or internal logic.

## Decisions

- **Gộp `Apartment` + `Resident` vào `apartment-service`**: Residents belong directly to apartments; keeping them together avoids unnecessary distributed joins while keeping the service count manageable (4 domain services).
- **API Gateway**: Spring Cloud Gateway handles routing and JWT validation/forwarding.

### Components Omitted (Handled Natively by Kubernetes / Rancher RKE2)
- **Target Cluster**: **Rancher RKE2** (push container images to a registry such as Docker Hub / `ghcr.io`, and expose `api-gateway` via RKE2 Nginx Ingress or `NodePort` if no `LoadBalancer` is provisioned).
- **Service Registry (Eureka / Consul)**: Replaced by **Kubernetes `Service` + CoreDNS** (automatic Pod IP tracking and DNS resolution).
- **Application-Level Load Balancer (Ribbon / Spring Cloud LoadBalancer)**: Replaced by **Kubernetes `Service` (`kube-proxy`)**.
- **Spring Cloud Config Server**: Replaced by **Kubernetes `ConfigMap` & `Secret`** for centralized environment configuration.
- **Process/Health Supervisor**: Replaced by **Kubernetes `Deployment` + Liveness/Readiness Probes** (`/actuator/health`).

## Risks / Trade-offs

- **Cross-service data & code coupling (verified by code scan)**:
  - `auth-user-service`: `UserService`, `OTPService`, `AdminController`, `AdminListUserController`, `UserController`, `AdminUserInitializer` reference `Resident`/`Apartment`; `ApartmentConfig` references `ApartmentRepository`.
  - `apartment-service`: `ApartmentService`, `UserApartmentDetailController` reference `Bill`/`BillService`/`BillRepository`; `ResidentController`, `ResidentService` reference `User`/`UserService`/`UserRepository`.
  - `billing-service`: `BillService` references `ApartmentRepository` and `ResidentRepository`.
  - `notification-service`: `NotificationService`, `ManualNotificationService`, `NotificationRepository`, `AdminNotificationController` reference `Resident`/`User` entities, repositories, and services.
  - **Shared Validators/DTOs**: `ApartmentExistsValidator`, `ApartmentsExistsValidator`, `ResidentBelongsToApartmentValidator`, `UniqueEmailValidator`, `UniqueNameValidator` were copied to all services and reference repositories from other services. Each service must keep only its own DTOs/validators and replace cross-service repository/service calls with HTTP client calls (`RestClient`).
