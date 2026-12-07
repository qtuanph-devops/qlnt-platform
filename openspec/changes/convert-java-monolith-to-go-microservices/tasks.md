# Tasks: Convert Java Monolith to Go Microservices

- [x] 1.1 Triển khai `go-common` và 6 Go services (`gateway`, `bff`, `identity`, `property`, `billing`, `notification`)
- [x] 1.2 Tạo `services/Dockerfile` multi-stage build cho cả 6 Go services
- [x] 1.3 Tạo Kubernetes manifests (`k8s/base/`, `k8s/services/all-services.yaml`) và deploy lên namespace `qlnt-go`
- [x] 1.4 Chạy SQL migrations (`*.up.sql`) cho 4 database PostgreSQL
- [x] 1.5 Tạo và chạy `scripts/curl-coverage.ps1` kiểm tra Health, Auth, Property CRUD, Billing, Notification
- [ ] 2.1 Bổ sung `resources.requests/limits` và `HPA` (`autoscaling/v2`) cho load test nếu cần
