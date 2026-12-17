# Proposal: Convert Java Monolith to Go Microservices

## Summary
Chuyển đổi hệ thống quản lý nhà trọ/chung cư từ Java Spring Boot monolith (`services/core`) sang kiến trúc **Go Microservices + Clean Architecture** gồm 6 service (`gateway`, `bff`, `identity`, `property`, `billing`, `notification`) và thư viện dùng chung `go-common`, giữ nguyên contract API cho Frontend (`apps/web`).

## Motivation
- Tách biệt rõ ràng các domain nghiệp vụ (`identity`, `property`, `billing`, `notification`) với database PostgreSQL độc lập.
- Giảm footprint bộ nhớ và thời gian khởi động so với JVM, tối ưu cho Kubernetes & HPA auto-scaling.
- Giữ tương thích 100% URL và DTO với Frontend hiện tại thông qua `gateway` và `bff`.

## Scope
- **In Scope**:
  - 6 Go services (`gateway`, `bff`, `identity`, `property`, `billing`, `notification`) + `go-common`.
  - Database-per-service trên PostgreSQL 16 + Redis 7.
  - Dockerfiles, Kubernetes manifests (`k8s/`), và script kiểm thử `scripts/curl-coverage.ps1`.
- **Out of Scope**:
  - Thay đổi code Frontend (`apps/web`).
  - `reporting` service (chưa triển khai).
