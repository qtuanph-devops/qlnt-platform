# Services

Thư mục này chứa backend services. Mỗi service là một project độc lập (có `go.mod`/`pom.xml`, `Dockerfile` và cấu hình riêng), không phụ thuộc local vào nhau.

## Các service hiện có

| Service | Stack | Port | Trạng thái |
|---|---|---|---|
| `core` | Java 17, Spring Boot 3.4 | `9090` | Monolith cũ (đang chạy trên `staging`/`main`) |
| `gateway` | Go 1.25, Gin | `9090` | Đã migrate — API Gateway reverse proxy `/api/*` & `/admin/*` |
| `bff` | Go 1.25, Gin | `8085` | Đã migrate — Aggregation & orchestration liên service |
| `identity` | Go 1.25, Gin, PostgreSQL + Redis | `8082` | Đã migrate — Auth, JWT, user, resident, OTP |
| `property` | Go 1.25, Gin, PostgreSQL | `8080` | Đã migrate — Căn hộ, tầng, cư trú |
| `billing` | Go 1.25, Gin, PostgreSQL | `8081` | Đã migrate — Hóa đơn, đơn giá, điện nước, outbox |
| `notification` | Go 1.25, Gin, PostgreSQL | `8084` | Đã migrate — Thông báo & outbox consumer |
| `reporting` | Go 1.25, Gin | `8083` | Đã migrate — Báo cáo tổng hợp & xuất XLSX (bills, apartments, users) |

## Nguyên tắc

- Mỗi service là một module/image độc lập hoàn toàn (`services/<service>/go.mod`, `services/<service>/Dockerfile`). Không dùng `replace => ../` hay thư viện local dùng chung.
- Mỗi service có database/schema riêng, không đọc/ghi trực tiếp database của service khác.
- Giao tiếp liên service qua HTTP `/internal/v1/*` (header `X-Internal-Token`) hoặc outbox event.
- Trong Kubernetes, service gọi nhau qua DNS nội bộ: `http://<service>.<namespace>.svc.cluster.local:<port>`.
- Frontend không gọi trực tiếp service nội bộ; trình duyệt gọi qua Ingress / API Gateway (`gateway`).
