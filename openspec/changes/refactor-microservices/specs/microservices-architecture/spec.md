# Microservices Architecture Specification

## ADDED Requirements

### Requirement: Single API Gateway Entry Point
The system SHALL expose a single `api-gateway` (Spring Cloud Gateway) as the entry point for all `FrontEnd/` REST requests, routing traffic to internal microservices while preserving existing URL paths and DTO schemas.

#### Scenario: FrontEnd calls existing API path through Gateway
- **WHEN** `FrontEnd/` sends a request to an existing endpoint (e.g., `/api/auth/login`, `/api/apartments`, `/api/bills`, `/api/notifications`)
- **THEN** `api-gateway` routes the request to the corresponding backend microservice and returns the compatible response format

### Requirement: Domain Service Decomposition
The system SHALL decompose the monolith into 4 independent Spring Boot 3.4.3 (Java 17) services: `auth-user-service`, `apartment-service`, `billing-service`, and `notification-service`.

#### Scenario: Independent service build and startup
- **WHEN** each service is built with Maven (`mvn test` / `mvn package`) and started in its own container
- **THEN** each service starts independently without depending on the monolith JAR

### Requirement: Kubernetes-Native Service Discovery
The system SHALL use Kubernetes `Service` + CoreDNS for inter-service and gateway-to-service routing, without a standalone Eureka registry.

#### Scenario: Gateway routes to service by DNS name
- **WHEN** `api-gateway` forwards a request to `auth-user-service`
- **THEN** it resolves `http://auth-user-service:<port>` via DNS

### Requirement: Data Isolation per Service
Each domain service SHALL own its own MySQL database/schema (and `auth-user-service` owns Redis for OTP) without cross-service direct database joins.

#### Scenario: Service accesses only its own schema
- **WHEN** `billing-service` needs apartment or user data
- **THEN** it queries `apartment-service` or `auth-user-service` via REST/HTTP rather than joining their MySQL tables directly
