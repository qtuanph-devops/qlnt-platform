# gateway — API Gateway

Cửa ngõ công khai duy nhất cho frontend. Gateway chỉ định tuyến, CORS và
request ID; không xác thực JWT, không gọi database và không chứa nghiệp vụ.
Các service đích tự xác thực JWT và phân quyền.

## Route table

`/**` khớp cả path gốc lẫn path con. Ví dụ `/api/fee-units/**` khớp
`/api/fee-units` và `/api/fee-units/1`.

| Method | Path | Upstream |
|---|---|---|
| any | `/api/auth/**` | identity |
| any | `/api/user/home`, `/api/user/change-password` | identity |
| any | `/admin/**` | identity |
| GET | `/api/admin/users` | identity |
| GET | `/api/admin/users/edit/**` | identity |
| GET | `/api/admin/users/resident-info/**` | identity |
| POST | `/api/admin/users/batch/notify` | notification |
| POST | `/api/admin/users/**` | bff |
| any | `/api/apartments/**` | property |
| any | `/api/admin/apartment-list/**` | property |
| any | `/api/bills/**` | billing |
| any | `/api/admin/bills/**` | billing |
| any | `/api/fee-units/**` | billing |
| any | `/api/utility-bills/**` | billing |
| any | `/api/payments/**` | billing |
| any | `/api/admin/send-noti` | notification |
| any | `/api/admin/notifications/**` | notification |
| any | `/api/notifications/**` | notification |
| any | `/api/user/apartment-detail` | bff |
| any | `/api/residents/**` | bff |
| any | `/api/reports/**` | reporting |
| any | `/api/admin/export/bills` | reporting |
| any | `/api/export/apartments` | reporting |
| any | `/api/export/users` | reporting |

Thứ tự route có ý nghĩa: `GET /api/admin/users` được chọn trước
`POST /api/admin/users/**`, và method quyết định đích cho các path chung.

## Bảo mật & hành vi

- Forward nguyên method, path, query, body, `Authorization` và `X-Request-ID`.
- Sinh `X-Request-ID` nếu client không gửi hoặc gửi ID không hợp lệ; trả lại
  trong response.
- Gateway là nguồn CORS duy nhất: mọi header `Access-Control-*` và
  `X-Request-ID` từ upstream bị xoá trước khi trả response.
- Xoá `Forwarded`, `X-Forwarded-For/Host/Proto` và `X-Internal-Token` do client
  gửi lên; đặt lại `Host` và các header `X-Forwarded-*` theo upstream/kết nối.
- Không route `/internal/**`, `/healthz` hoặc `/readyz` của upstream.
  Gateway có `GET /healthz` và `GET /readyz` của chính nó.
- Không validate JWT. Identity/Property/Billing/Notification/BFF tự trả
  401/403.
- Upstream lỗi hoặc quá hạn trả `502` với body
  `{"error":"upstream unavailable"}`. Không lộ chi tiết lỗi nội bộ.
- `GATEWAY_TIMEOUT` áp dụng cho dial và thời gian chờ response header từ
  upstream; server có write timeout rộng hơn.
- CORS và recovery dùng middleware độc lập trong `internal/http/middleware`. Recovery
  không ghi JSON 500 sau khi response đã bắt đầu; response được abort.

## Build Docker

```bash
cd services/gateway
docker build -t ghcr.io/qtuanph-devops/qlnt-gateway:local .
```

## Biến môi trường

| Biến | Bắt buộc | Mặc định |
|---|---:|---|
| `PORT` | không | `9090` |
| `APP_CORS_ALLOWED_ORIGINS` | không | `http://localhost:3000` |
| `IDENTITY_URL` | có | — |
| `PROPERTY_URL` | có | — |
| `BILLING_URL` | có | — |
| `NOTIFICATION_URL` | có | — |
| `BFF_URL` | có | — |
| `REPORTING_URL` | có | — |
| `GATEWAY_TIMEOUT` | không | `30s` |
| `LOG_LEVEL` | không | `info` |

URL phải dùng `http`/`https`, có host, không có query/fragment/userinfo. Dấu `/`
cuối được tự động bỏ. Upstream nội bộ không đi qua `HTTP_PROXY`/`HTTPS_PROXY`.

## Chạy local

```bash
cd services/gateway
export IDENTITY_URL=http://localhost:8082
export PROPERTY_URL=http://localhost:8080
export BILLING_URL=http://localhost:8081
export NOTIFICATION_URL=http://localhost:8084
export BFF_URL=http://localhost:8085
export REPORTING_URL=http://localhost:8083
go run ./cmd/api
```

PowerShell:

```powershell
$env:IDENTITY_URL="http://localhost:8082"
$env:PROPERTY_URL="http://localhost:8080"
$env:BILLING_URL="http://localhost:8081"
$env:NOTIFICATION_URL="http://localhost:8084"
$env:BFF_URL="http://localhost:8085"
$env:REPORTING_URL="http://localhost:8083"
go run ./cmd/api
```

Kiểm tra:

```bash
curl http://localhost:9090/healthz
curl http://localhost:9090/readyz
```

## Test & kiểm tra

```bash
make test   # go test ./...
make build  # go build ./...
make vet    # go vet ./...
make check  # fmt + vet + test
```

Test coverage:

- `internal/proxy`: table-driven chọn đích theo method/path (kể cả path gốc
  của `/**`), chặn route trùng/bị che, forward path/query/header/body, header
  hygiene, 502 khi upstream chết hoặc quá hạn, bypass `HTTP_PROXY`, không route
  `/internal/**`, `/healthz`, `/readyz`.
- `internal/http`: health/readiness endpoint của gateway, request ID xuyên
  suốt, CORS sở hữu bởi gateway (một ACAO/ACAC, preflight), chặn internal path
  ở mức HTTP, route public đi đúng proxy.
- `internal/config`: default `9090`/`30s`/CORS, bắt buộc đủ 5 upstream URL,
  validate port, timeout, URL và từ chối userinfo.
