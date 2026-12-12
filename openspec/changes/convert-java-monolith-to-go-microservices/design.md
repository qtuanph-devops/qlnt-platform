# Design: Go Microservices & Kubernetes Deployment

## Architecture
- **Clean Architecture** trong từng service: `cmd/api/main.go` → `internal/http` → `internal/domain` → `internal/repository`.
- **Shared Library**: `services/go-common` được import qua `replace` trong `go.mod`.
- **BFF (`:8085`)**: Tổng hợp dữ liệu từ `identity`, `property`, `billing` cho các màn hình phức tạp.

## Kubernetes & Containerization
- `services/Dockerfile`: Multi-stage build (`golang:1.25-alpine` → `alpine:3.21`) với `ARG SERVICE`.
- `k8s/base/`: `postgres.yaml` (4 DBs), `redis.yaml`, `secrets.yaml`.
- `k8s/services/all-services.yaml`: 6 Deployments + Services trong namespace `qlnt-go`, `gateway` mở NodePort `30090`.
