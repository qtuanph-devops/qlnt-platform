# Kubernetes Deployment Guide — QLNT Platform Go

Tài liệu mô tả cấu hình hạ tầng, biến môi trường và quy trình deploy 6 Go microservices lên Kubernetes (namespace `qlnt-go`).

## 1. Thành phần hạ tầng (`k8s/base/`)

| File | Thành phần | Cấu hình chính |
| :--- | :--- | :--- |
| `postgres.yaml` | PostgreSQL 16 (`postgres:5432`) | Tự động tạo 4 DB qua `init.sql`: `qlnt_identity`, `qlnt_property`, `qlnt_billing`, `qlnt_notification` (`postgres`/`postgres`) |
| `redis.yaml` | Redis 7 (`redis:6379`) | Lưu session / cache cho `identity` (`redis://redis:6379/0`) |
| `secrets.yaml` | Secret `qlnt-go-secrets` | `APP_JWT_SECRET`, `APP_ADMIN_PASSWORD`, `IDENTITY_INTERNAL_TOKEN`, `PROPERTY_INTERNAL_TOKEN`, `BILLING_INTERNAL_TOKEN`, `NOTIFICATION_INTERNAL_TOKEN` |

## 2. Go Microservices (`k8s/services/all-services.yaml`)

| Service | Port | Service Type | Biến môi trường chính |
| :--- | :--- | :--- | :--- |
| `gateway` | `9090` | `NodePort` (`30090`) | `IDENTITY_URL`, `PROPERTY_URL`, `BILLING_URL`, `NOTIFICATION_URL`, `BFF_URL` |
| `bff` | `8085` | `ClusterIP` | `APP_JWT_SECRET`, `*_BASE_URL`, `*_INTERNAL_TOKEN` |
| `identity` | `8082` | `ClusterIP` | `DATABASE_URL` (`qlnt_identity`), `REDIS_URL`, `APP_JWT_SECRET`, `APP_ADMIN_PASSWORD`, `IDENTITY_INTERNAL_TOKEN` |
| `property` | `8080` | `ClusterIP` | `DATABASE_URL` (`qlnt_property`), `APP_JWT_SECRET`, `PROPERTY_INTERNAL_TOKEN`, `IDENTITY_BASE_URL` |
| `billing` | `8081` | `ClusterIP` | `DATABASE_URL` (`qlnt_billing`), `APP_JWT_SECRET`, `BILLING_INTERNAL_TOKEN`, `PROPERTY_BASE_URL`, `PROPERTY_INTERNAL_TOKEN` |
| `notification` | `8084` | `ClusterIP` | `DATABASE_URL` (`qlnt_notification`), `APP_JWT_SECRET`, `NOTIFICATION_INTERNAL_TOKEN`, `IDENTITY_BASE_URL`, `IDENTITY_INTERNAL_TOKEN`, `PROPERTY_BASE_URL`, `BILLING_BASE_URL` |

## 3. Build Docker & Deploy K8s

```powershell
# 1. Build 6 Go images (context là thư mục services/ để có go-common)
cd services
foreach ($svc in @("gateway","bff","identity","property","billing","notification")) {
  docker build --build-arg SERVICE=$svc -t "qlnt-go/${svc}:latest" -f Dockerfile .
}

# 2. Tạo namespace và apply manifests
kubectl create namespace qlnt-go --dry-run=client -o yaml | kubectl apply -f -
kubectl apply -n qlnt-go -f k8s/base
kubectl apply -n qlnt-go -f k8s/services

# 3. Chạy SQL migrations cho 4 database
foreach ($svc in @("identity","property","billing","notification")) {
  Get-ChildItem "services\$svc\migrations\*.up.sql" | Sort-Object Name | ForEach-Object {
    Get-Content $_.FullName -Raw | kubectl exec -i -n qlnt-go deployment/postgres -- psql -U postgres -d "qlnt_$svc"
  }
}

# 4. Kiểm tra trạng thái Pod
kubectl get pods -n qlnt-go
```

## 4. Kiểm thử API qua Gateway

```powershell
powershell -ExecutionPolicy Bypass -File "scripts\curl-coverage.ps1"
```

API Gateway truy cập tại: `http://localhost:30090`.
