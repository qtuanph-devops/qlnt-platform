---
name: qlnt-go-architecture
description: Kiến trúc hệ thống, luồng xử lý, cấu hình K8s và quy trình build/test cho dự án Go microservices qlnt-platform-go. Đọc skill này trước khi sửa code, thêm API hoặc deploy K8s trong repo qlnt-platform-go.
---

# QLNT Platform Go — Architecture & Operations Skill

## 1. Tổng quan kiến trúc

Dự án sử dụng mô hình **Go Microservices + Clean Architecture** kết hợp **API Gateway** và **BFF (Backend for Frontend)**, mỗi domain service sở hữu database PostgreSQL riêng.

| Service | Port | Database / Store | Vai trò chính |
| :--- | :--- | :--- | :--- |
| `gateway` | `9090` (NodePort `30090`) | — | Reverse proxy, CORS, `X-Request-ID`, điều phối `/api/*` tới các service |
| `bff` | `8085` | — | Tổng hợp dữ liệu đa service cho Frontend |
| `identity` | `8082` | `qlnt_identity` + Redis | Đăng nhập (`/api/auth/login`), JWT (`APP_JWT_SECRET`), quản lý user & role |
| `property` | `8080` | `qlnt_property` | Quản lý tầng, căn hộ, cư dân |
| `billing` | `8081` | `qlnt_billing` | Quản lý đơn giá (`fee-units`), hóa đơn, điện nước |
| `notification` | `8084` | `qlnt_notification` | Thông báo người dùng & thông báo thủ công |
| `go-common` | — | — | Thư viện dùng chung (JWT, config, HTTP helpers), import qua `replace` trong `go.mod` |

## 2. Luồng giao tiếp (Request Flow)

1. **External Traffic → Gateway (`:9090`)**:
   - Mọi request từ client/Frontend đi qua `gateway`.
   - `gateway` định tuyến dựa trên prefix URL sang `identity`, `property`, `billing`, `notification`, hoặc `bff`.
2. **Service-to-Service (`/internal/v1/*`)**:
   - Các service gọi nhau qua HTTP nội bộ bằng `<SERVICE>_BASE_URL` (ví dụ `http://identity:8082`, `http://property:8080`, `http://billing:8081`).
   - Xác thực nội bộ dùng header `X-Internal-Token` với các biến `<SERVICE>_INTERNAL_TOKEN` trong `qlnt-go-secrets`.
3. **Authentication**:
   - `POST /api/auth/login` trả về **chuỗi JWT thô** (raw string, không bọc JSON object).
   - Các service xác thực JWT bằng cùng `APP_JWT_SECRET` (Base64-encoded).

## 3. Cấu trúc thư mục chuẩn của mỗi Go Service

```text
services/<service>/
├── cmd/api/main.go          # Entrypoint khởi tạo config, DB pool, router
├── internal/
│   ├── config/              # Đọc biến môi trường (PORT, DATABASE_URL, ...)
│   ├── domain/              # Entities, business logic, interfaces
│   ├── http/                # Gin router, handlers, middleware, DTOs
│   └── repository/          # PostgreSQL (pgx/v5) & HTTP clients nội bộ
├── migrations/*.up.sql      # SQL schema migrations
└── go.mod                   # Require ../go-common
```

## 4. Build Docker & Deploy Kubernetes

- **Dockerfile dùng chung**: `services/Dockerfile` (build context bắt buộc là `services/` để có `go-common`).
  ```powershell
  cd services
  docker build --build-arg SERVICE=<service> -t qlnt-go/<service>:latest -f Dockerfile .
  ```
- **Kubernetes Manifests** (namespace `qlnt-go`):
  - `k8s/base/postgres.yaml` (PostgreSQL 16, tự tạo 4 DB)
  - `k8s/base/redis.yaml` (Redis 7)
  - `k8s/base/secrets.yaml` (`APP_JWT_SECRET`, `APP_ADMIN_PASSWORD`, các `*_INTERNAL_TOKEN`)
  - `k8s/services/all-services.yaml` (6 Deployments + Services, `gateway` mở NodePort `30090`)
- **Chạy SQL Migrations** (khi khởi tạo DB mới):
  Chạy lần lượt `services/<service>/migrations/*.up.sql` vào `qlnt_<service>` trên Pod `postgres`.

## 5. Kiểm thử & Lưu ý quan trọng

- **Script kiểm thử**: `scripts/curl-coverage.ps1` (test Health, Login, Property CRUD, Billing, Notification qua `http://localhost:30090`).
- **Lưu ý PowerShell**: Khi gửi JSON bằng `curl.exe` trên Windows PowerShell, luôn pipe qua stdin (`--data-binary "@-"`) để tránh lỗi mất dấu ngoặc kép.
- **Lưu ý K8s**: `notification` bắt buộc phải có đủ `IDENTITY_BASE_URL`, `PROPERTY_BASE_URL`, `BILLING_BASE_URL` và `IDENTITY_INTERNAL_TOKEN` để không bị lỗi `502` khi gọi `/api/notifications/check`.
