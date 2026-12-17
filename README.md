# QuanLyPhongTro Platform

Monorepo chứa toàn bộ code ứng dụng của QuanLyPhongTro.

Repo này là một phần trong bộ 3 repo:

```text
qtuanph-devops/
├── qlnt-platform   # repo này: code monorepo
├── qlnt-deploy     # Helm charts + danh sách biến secret
└── qlnt-docs       # kiến trúc, runbook, tài liệu
```

## Cấu trúc

```text
qlnt-platform/
├── apps/
│   └── web/                  # React + Chakra UI (standalone Dockerfile)
├── services/
│   ├── core/                 # Spring Boot monolith cũ
│   ├── gateway/              # Go/Gin API Gateway (độc lập, standalone Dockerfile)
│   ├── bff/                  # Go/Gin BFF orchestration (độc lập, standalone Dockerfile)
│   ├── identity/             # Go/Gin Auth & Users (độc lập, standalone Dockerfile)
│   ├── property/             # Go/Gin Apartments & Occupancy (độc lập, standalone Dockerfile)
│   ├── billing/              # Go/Gin Bills, Fee Units & Ledger (độc lập, standalone Dockerfile)
│   ├── notification/         # Go/Gin Notifications & Outbox Consumer (độc lập, standalone Dockerfile)
│   └── reporting/            # Go/Gin Reporting & XLSX Exports (độc lập, standalone Dockerfile)
├── .github/workflows/ci.yml  # CI cho monorepo
└── README.md
```

Mỗi microservice Go đều là một project độc lập hoàn toàn (có `go.mod`, `Dockerfile`, `.dockerignore`, tests riêng, không dùng chung code qua local `replace`). Toàn bộ 7 microservice (`gateway`, `bff`, `identity`, `property`, `billing`, `notification`, `reporting`) đều đã được migrate sang Go 1.25 / Gin.

## Công nghệ

- Backend (microservices): Go 1.25, Gin, PostgreSQL 17, Redis 7
- Backend (monolith cũ): Java 17, Spring Boot 3.4, Maven
- Frontend: React 18, Node.js 26 LTS
- Deploy: Helm + Rancher/Kubernetes

## Chạy local

### 1. PostgreSQL

Tạo database một lần bằng user admin (ví dụ `postgres`):

```sql
CREATE ROLE qlnt LOGIN PASSWORD 'mat-khau-manh';
CREATE DATABASE bluemoon_db OWNER qlnt ENCODING 'UTF8' TEMPLATE template0;
```

`bluemoon_db` là tên **database**, không phải schema. Schema mặc định là
`public`; không cần tạo tay. Hibernate tạo bảng khi app start, còn
`ApartmentConfig` và `AdminUserInitializer` seed dữ liệu mẫu.

Mặc định local:

```text
Host: localhost:5432
Database: bluemoon_db
Schema: public
Username: postgres
Password: (để trống hoặc set SPRING_DATASOURCE_PASSWORD)
```

Có thể override bằng biến môi trường:

```bash
SPRING_DATASOURCE_URL=jdbc:postgresql://localhost:5432/bluemoon_db
SPRING_DATASOURCE_USERNAME=qlnt
SPRING_DATASOURCE_PASSWORD=your-password
```

### 2. Backend

```bash
cd services/core
./mvnw spring-boot:run
```

Backend chạy ở `http://localhost:9090`.

Các biến môi trường quan trọng:

```bash
APP_JWT_SECRET=<base64-encoded-random-key-at-least-32-bytes>
SPRING_MAIL_USERNAME=your-email@gmail.com
SPRING_MAIL_PASSWORD=your-gmail-app-password
APP_ADMIN_PASSWORD=<set-a-unique-admin-password>
```

`APP_JWT_SECRET` và `APP_ADMIN_PASSWORD` là bắt buộc. Backend không có giá trị
mặc định cho hai biến này; hãy cấp qua environment hoặc secret manager, không
ghi secret thật vào file hay commit.

Không commit secret thật vào repo. Danh sách biến cần khai báo trong Rancher nằm
ở repo `qlnt-deploy/secrets/README.md`.

### 3. Frontend

```bash
cd apps/web
cp .env.example .env
npm ci --legacy-peer-deps
npm start
```

Frontend chạy ở `http://localhost:3000`.

`REACT_APP_API_BASE_URL` là URL công khai của API/Ingress, không phải secret.
Mặc định local là `http://localhost:9090`.

## Dữ liệu khởi tạo

Hiện project chưa có file `.sql` seed. Dữ liệu mẫu được tạo bằng Java khi app
start:

- `ApartmentConfig`: tạo căn hộ mẫu.
- `AdminUserInitializer`: tạo tài khoản admin.
- `ApartmentFeeUnitService`: tạo đơn giá mặc định khi được gọi lần đầu.

Schema do Hibernate tạo với `spring.jpa.hibernate.ddl-auto=update`.
Khi tách microservice, nên chuyển sang Flyway/Liquibase.

## CI

Workflow `.github/workflows/ci.yml`:

- Chạy kiểm tra frontend/backend (`web` và 7 Go services: `gateway`, `bff`, `identity`, `property`, `billing`, `notification`, `reporting`) trên `dev`, `staging`, `main` và pull request vào các nhánh này.
- Chỉ chạy verify (`gofmt`, `go vet`, `go test -race`, `go build`) và build Docker image độc lập cho các service có file thay đổi (khi push `staging`/`main` sẽ publish GHCR và cập nhật image tag sang `qlnt-deploy`). Thay đổi workflow CI sẽ chạy verify tất cả 7 Go services.
- `dev` chỉ kiểm tra và build image CI-local.
- Frontend được test/build một lần; chính artifact đã verify được đóng gói vào
  image qua cùng một Dockerfile. Frontend API URL trong verify và image giống nhau.
- Push lên `staging` build/publish image với tag theo commit
  `staging-<12-ky-tu-SHA>` và cập nhật chart service đã đổi trong
  `qlnt-deploy:deploy/development`.
- Push lên `main` build/publish image production riêng với tag
  `production-<12-ky-tu-SHA>` và cập nhật chart service đã đổi trong
  `qlnt-deploy:deploy/production`.
- Pull request và `dev` build image CI-local với tag `sha-<12-ky-tu-SHA>`.
- Cần GitHub App được cài riêng trên `qlnt-deploy`, với quyền repository
  Contents và Pull requests read/write. Lưu `DEPLOY_APP_CLIENT_ID` thành
  repository variable và `DEPLOY_APP_PRIVATE_KEY` thành repository secret trong
  `qlnt-platform`; workflow tạo installation token ngắn hạn. GHCR publish dùng
  `GITHUB_TOKEN` với quyền `packages: write`.
- Bảo vệ `staging` và `main` bằng PR; `dev` cho phép push trực tiếp.

Khi thêm service mới, thêm path filter, verify, Docker build và cập nhật Helm
chart tương ứng trong workflow.

## Deploy

Chart nằm ở repo `qlnt-deploy`, thư mục `helm-charts/`.
Không đặt chart, manifest Kubernetes hay secret thật trong repo này.

## Ghi chú kiến trúc

- `qlnt-platform` là monorepo: nhiều app/service trong một repo.
- `qlnt-deploy` là deploy monorepo: nhiều Helm chart trong một repo.
- Ở tầng tổ chức, 3 repo tạo thành mô hình polyrepo.
- Chưa cần tách mỗi microservice thành repo riêng. Khi service đủ độc lập mới tách.

## Credits

Project mẫu được phát triển từ bài tập nhập môn công nghệ phần mềm.
Xem thêm lịch sử đóng góp trong repo.
