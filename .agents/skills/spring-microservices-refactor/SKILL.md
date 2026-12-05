---
name: spring-microservices-refactor
description: Standards, constraints, and verification rules for refactoring the cnpm-template Spring Boot monolith into microservices. Use whenever creating, migrating, or modifying microservices in this repository.
---

# Spring Boot Microservices Refactoring Standards

Follow these rules strictly whenever extracting or modifying microservices in `cnpm-template`:

## 1. Tech Stack & Architecture Flow
- **Framework & Runtime:** Spring Boot `3.4.3`, Java `17`, Maven (`pom.xml`).
- **Containerization:** Every microservice MUST include a working `Dockerfile`.
- **Service Discovery & Deployment:** Target **Rancher RKE2** (Kubernetes `Service` + CoreDNS, `k8s/`). Push images to a container registry and expose `api-gateway` via RKE2 Ingress or `NodePort` if no `LoadBalancer` is available. Do NOT add Eureka or a standalone service registry.
- **Request Flow:**
  - `FrontEnd/` -> `api-gateway` (`9090`) -> `orchestrator-service` (`8085`, for cross-service Saga & aggregation flows) or directly to the 4 domain services:
    - `auth-user-service` (`8081`, `auth_user_db` + Redis)
    - `apartment-service` (`8082`, `apartment_db`)
    - `billing-service` (`8083`, `billing_db`)
    - `notification-service` (`8084`, `notification_db`)

## 2. API Contract & Compatibility
- **Preserve FrontEnd Contracts:** Never rename existing REST endpoint paths, HTTP methods, or JSON DTO field names consumed by `FrontEnd/` unless explicitly requested.
- **Legacy Ad-Hoc Endpoints:** `POST /api/residents/a5e324/update/apartment` in `apartment-service` is an ad-hoc manual data-sync endpoint (syncs `Resident.apartmentNumbers` -> `Apartment.residentIds` & `OCCUPIED` within `apartment_db`); it has no scheduler or event trigger.
- **Single Entry Point:** `FrontEnd/` communicates only through `api-gateway` (Spring Cloud Gateway).

## 3. Data & Service Isolation
- **No Cross-Service DB Joins:** Each service owns its own MySQL schema/database (`auth-user-service` also owns Redis for OTP).
- **Inter-Service Communication:** Replace direct repository/entity dependencies across domain boundaries with HTTP client calls (`RestClient`, `WebClient`, or `OpenFeign`).

## 4. Verification Gate (Anti-Hallucination)
- Do NOT invent business logic, endpoints, or DTO fields not present in the original `Backend/` monolith.
- After creating or modifying any service, you MUST run `mvn test` (or `.\mvnw test`) in that service directory and confirm it passes before marking the task complete.
