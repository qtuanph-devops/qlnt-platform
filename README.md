# QuanLyPhongTro Platform

Monorepo chứa toàn bộ code ứng dụng của QuanLyPhongTro (React web + 7 Go microservices).

Repo này là một phần trong bộ 3 repo:

```text
qtuanph-devops/
├── qlnt-platform   # repo này: code monorepo
├── qlnt-deploy     # Helm charts + danh sách biến Secret/ConfigMap
└── qlnt-docs       # kiến trúc, file SQL thủ công, runbook, tài liệu
```

## Cấu trúc

```text
qlnt-platform/
├── apps/
│   └── web/                  # React + Chakra UI (standalone Dockerfile, port 8080)
├── services/
│   ├── gateway/              # Go/Gin API Gateway (độc lập, standalone Dockerfile, port 9090)
│   ├── bff/                  # Go/Gin BFF orchestration (độc lập, standalone Dockerfile, port 8085)
│   ├── identity/             # Go/Gin Auth & Users (độc lập, standalone Dockerfile, port 8082)
│   ├── property/             # Go/Gin Apartments & Occupancy (độc lập, standalone Dockerfile, port 8080)
│   ├── billing/              # Go/Gin Bills, Fee Units & Ledger (độc lập, standalone Dockerfile, port 8081)
│   ├── notification/         # Go/Gin Notifications & Outbox Consumer (độc lập, standalone Dockerfile, port 8084)
│   └── reporting/            # Go/Gin Reporting & XLSX Exports (độc lập, standalone Dockerfile, port 8083)
├── .github/workflows/ci.yml  # CI cho monorepo
└── README.md
```

Mỗi microservice Go đều là một project độc lập hoàn toàn (có `go.mod`, `Dockerfile`, `.dockerignore`, `.gitignore`, `.golangci.yml` và tests riêng, không dùng chung code qua local `replace`). Toàn bộ 7 microservice đều đã được migrate sang Go 1.25 / Gin.

## Công nghệ

- Backend: Go 1.25, Gin, PostgreSQL 17, Redis 7 (cho `identity`)
- Frontend: React 18, Node.js 26 LTS
- Deploy: Helm + Rancher/Kubernetes

## Chạy local

### 1. Database PostgreSQL 17 & Redis 7

Các Go service **không tự tạo database hoặc tự chạy SQL migration**. Tạo 4 database (`qlnt_identity`, `qlnt_property`, `qlnt_billing`, `qlnt_notification`), chạy schema và dữ liệu mẫu (tùy chọn) từ thư mục `database/` trong repo `qlnt-docs`. Riêng `identity` cần thêm Redis 7.

### 2. Backend (7 Go microservices)

Mỗi service chạy độc lập từ thư mục `services/<name>`:

```bash
cd services/gateway
go run ./cmd/api
```

Không commit secret thật vào repo. Danh sách đầy đủ biến **Secret** và **ConfigMap** xem tại `qlnt-docs/configuration-security.md` và `qlnt-deploy/secrets/README.md`.

### 3. Frontend

```bash
cd apps/web
cp .env.example .env
npm ci --legacy-peer-deps
npm start
```

Frontend chạy ở `http://localhost:3000` (dev proxy `/api` tới `gateway` ở `http://localhost:9090`).

## CI

Workflow `.github/workflows/ci.yml`:

- Chạy kiểm tra frontend/backend (`web` và 7 Go services: `gateway`, `bff`, `identity`, `property`, `billing`, `notification`, `reporting`) trên `dev`, `staging`, `main` và pull request vào các nhánh này.
- Chỉ chạy verify (`gofmt`, `go vet`, `go test -race`, `go build`) và build Docker image độc lập cho các service có file thay đổi. Thay đổi workflow CI sẽ chạy verify tất cả 7 Go services.
- `dev` và pull request chỉ kiểm tra và build image CI-local với tag `sha-<12-ky-tu-SHA>`.
- Push lên `staging` publish image lên GHCR với tag `staging-<12-ky-tu-SHA>` và cập nhật chart tương ứng trong `qlnt-deploy:deploy/development`.
- Push lên `main` publish image lên GHCR với tag `production-<12-ky-tu-SHA>` và cập nhật chart tương ứng trong `qlnt-deploy:deploy/production`.

## Deploy

Chart nằm ở repo `qlnt-deploy`, thư mục `helm-charts/`.
Không đặt chart, manifest Kubernetes hay secret thật trong repo này.
