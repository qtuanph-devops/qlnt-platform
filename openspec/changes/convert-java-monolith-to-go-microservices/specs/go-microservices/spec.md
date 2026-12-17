# Specification: Go Microservices Architecture

## ADDED Requirements

### Requirement: API Gateway Routing & Compatibility
Hệ thống PHẢI cung cấp `gateway` (`:9090`) làm điểm vào duy nhất cho mọi request `/api/*`, giữ nguyên đường dẫn và CORS headers như Spring Boot monolith.
#### Scenario: Health & Routing
- **WHEN** client gọi `GET /healthz` hoặc `GET /readyz` trên `gateway`
- **THEN** hệ thống trả về `200 OK` với `{"status":"ok"}`.

### Requirement: Identity & JWT Authentication
`identity` (`:8082`) PHẢI quản lý xác thực người dùng, phát hành JWT bằng `APP_JWT_SECRET` và đồng bộ trạng thái qua PostgreSQL (`qlnt_identity`) + Redis.
#### Scenario: Admin Login
- **WHEN** client gửi `POST /api/auth/login` với `admin` / `admin123`
- **THEN** hệ thống trả về `200 OK` kèm chuỗi JWT token hợp lệ.

### Requirement: Domain Services & Database Isolation
Mỗi domain service (`property` `:8080`, `billing` `:8081`, `notification` `:8084`) PHẢI sở hữu database PostgreSQL riêng và chỉ giao tiếp liên service qua `/internal/v1/*` với `X-Internal-Token`.
#### Scenario: Cross-service Query
- **WHEN** `billing` xử lý `GET /api/utility-bills`
- **THEN** `billing` gọi nội bộ sang `property` qua `PROPERTY_BASE_URL` và trả về danh sách phòng kèm đơn giá.
