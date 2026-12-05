# Tasks: Refactor Monolith to Microservices

## 1. Infrastructure & Gateway Setup
- [x] 1.1 Create `services/api-gateway` (Spring Boot 3.4.3 + Spring Cloud Gateway) with routing rules for all 4 domain services and CORS configuration.
- [x] 1.2 Prepare Kubernetes base manifests (`k8s/base/`) for MySQL (separate schemas) and Redis.
- [x] 1.3 Update `FrontEnd/src/services/apiConfig.js` to point to `api-gateway` (configurable via `.env`).

## 2. Extract `auth-user-service`
- [x] 2.1 Scaffold `services/auth-user-service` (Spring Boot 3.4.3, Java 17, JPA, Redis, Mail, Security, `Dockerfile`).
- [x] 2.2 Migrate `User`, `ChangePasswordRequest`, `UserRepository`, `UserService`, `CustomUserDetailsService`, `JwtService`, `OTPService`, `MailService`, and Auth/User controllers.
- [x] 2.3 Remove unused cross-service DTOs/validators (`ApartmentConfig`, `ApartmentExistsValidator`, `ResidentBelongsToApartmentValidator`, etc.) and replace `Resident`/`Apartment` repository/service calls in `UserService`, `OTPService`, `AdminController`, `AdminListUserController`, `UserController`, `AdminUserInitializer` with HTTP client calls to `apartment-service`.
- [ ] 2.4 Verify `auth-user-service` compiles and passes `mvn test`.

## 3. Extract `apartment-service`
- [x] 3.1 Scaffold `services/apartment-service` (Spring Boot 3.4.3, Java 17, JPA, `Dockerfile`).
- [x] 3.2 Migrate `Apartment`, `ApartmentFeeUnit`, `Resident`, their repositories, services, and controllers.
- [x] 3.3 Remove unused cross-service DTOs/validators (`UniqueEmailValidator`, `UniqueNameValidator`, etc.) and replace `Bill`/`User` repository/service calls in `ApartmentService`, `UserApartmentDetailController`, `ResidentController`, `ResidentService` with HTTP client calls.
- [ ] 3.4 Verify `apartment-service` compiles and passes `mvn test`.

## 4. Extract `billing-service`
- [x] 4.1 Scaffold `services/billing-service` (Spring Boot 3.4.3, Java 17, JPA, `Dockerfile`).
- [x] 4.2 Migrate `Bill`, `BillRepository`, `BillService`, `AdminBillController`, `BillAPIController`, replacing direct repository dependencies on Apartment/User with HTTP client calls.
- [x] 4.3 Remove unused cross-service DTOs/validators (`ApartmentExistsValidator`, `UniqueEmailValidator`, etc.) and replace `ApartmentRepository`/`ResidentRepository` calls in `BillService` with HTTP client calls to `apartment-service`.
- [ ] 4.4 Verify `billing-service` compiles and passes `mvn test`.

## 5. Extract `notification-service`
- [x] 5.1 Scaffold `services/notification-service` (Spring Boot 3.4.3, Java 17, JPA, `Dockerfile`).
- [x] 5.2 Migrate `Notification`, `ManualNotification`, their repositories, services, and `AdminNotificationController`.
- [x] 5.3 Remove unused cross-service DTOs/validators and replace `Resident`/`User` repository/service calls in `NotificationService`, `ManualNotificationService`, `NotificationRepository`, `AdminNotificationController` with HTTP client calls.
- [ ] 5.4 Verify `notification-service` compiles and passes `mvn test`.

## 6. Implement `orchestrator-service` (Saga Orchestration)
- [x] 6.1 Scaffold `services/orchestrator-service` (Spring Boot 3.4.3, Java 17, `RestClient`, `Dockerfile`, `k8s/services/orchestrator-service.yaml`).
- [x] 6.2 Implement `BillingOrchestratorController` (bill creation, apartment `billIds` update, resident notification, and Saga rollback on failure).
- [x] 6.3 Implement `ResidentOrchestratorController` (user creation in `auth-user-service` + resident assignment in `apartment-service` + Saga rollback).
- [x] 6.4 Implement `ApartmentDetailOrchestratorController` (aggregate apartment + bills for user view) and update `api-gateway` routes.
- [ ] 6.5 Verify `orchestrator-service` compiles and passes `mvn test`.

## 7. Kubernetes & End-to-End Verification
- [x] 7.1 Add Kubernetes manifests (`k8s/`) with `Deployment` and `Service` for `api-gateway`, all 4 microservices, MySQL, and Redis.
- [ ] 7.2 Deploy and verify full stack on Kubernetes (`kubectl apply -f k8s/`) and test key `FrontEnd/` flows through `api-gateway`.
