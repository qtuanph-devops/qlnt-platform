# billing — Bill & Payment Service

## Vai trò

Quản lý hóa đơn, đơn giá và thanh toán thủ công. Service được tách từ
`services/core` (Java/Spring) sang Go/Gin.

## Phạm vi v1

**Trong phạm vi:**

- CRUD hóa đơn và các API list/filter/detail tương thích core.
- Admin tạo/sửa/xóa hóa đơn, xác nhận thanh toán.
- Đơn giá căn hộ (`apartment_fee_units`).
- Payment ledger cho thanh toán thủ công.
- Outbox event `bill.created`, `bill.updated`, `bill.paid`, `bill.deleted`.
- Internal API tạo bill khi resident đầu tiên vào căn hộ.
- Backfill/reconcile từ `bluemoon_db` — xem [docs/backfill.md](docs/backfill.md).

**Ngoài phạm vi v1:**

- Webhook SePay/VNPay/MoMo.
- `contributions`, `utility-bills`, batch bill creation.
- Public `/api/fee-units`, `/api/bills/batch`.
- Gửi notification trực tiếp.
- Endpoint tổng hợp `/api/user/apartment-detail` (thuộc core/gateway).
- Dockerfile/CI/Helm/CD.

## Dữ liệu sở hữu

| Dữ liệu | Owner | Ghi chú |
|---|---|---|
| `bills` | billing | source of truth |
| `apartment_fee_units` | billing | singleton id=1 |
| `payments` | billing | ledger mới, core chưa có |
| `outbox_events` | billing | event cho service khác |
| `billing_requests` | billing | idempotency key |
| `apartments` | property | billing chỉ đọc qua internal API |
| `residents` | identity | billing không đọc/ghi trực tiếp |
| `notifications` | notification | billing chỉ phát event |

Billing **không** đọc DB Property/Identity và **không** ghi
`apartment.billIds`.

## Implementation standard

- Go 1.23+ (pin trong `go.mod`).
- Gin, PostgreSQL, pgx/v5.
- JWT HS256 dùng chung `APP_JWT_SECRET`.
- Migration bằng `golang-migrate`, không chạy lúc app start.
- `/healthz`, `/readyz`.
- Public API giữ nguyên path/JSON của core.

## API public

```text
GET    /api/bills/list
GET    /api/bills/filter
GET    /api/bills/{id}
POST   /api/bills/{id}/mark-paid
DELETE /api/bills/{id}

GET    /api/admin/bills
POST   /api/admin/bills
GET    /api/admin/bills/{id}
PUT    /api/admin/bills/edit/{id}
DELETE /api/admin/bills/{id}
POST   /api/admin/bills/{id}/confirm-payment
```

## API nội bộ

```text
POST /internal/v1/bills/first-occupancy
GET  /internal/v1/bills?apartmentNumber=&status=
GET  /internal/v1/bills/{id}
GET  /internal/v1/bills/by-reference/{code}
POST /internal/v1/bills/{id}/payments/manual
GET  /internal/v1/fee-units
```

Internal API yêu cầu header `X-Internal-Token`.

## Auth

- JWT HS256, claim `role` (`ROLE_ADMIN`, `ROLE_USER`).
- `/api/admin/**` yêu cầu `ROLE_ADMIN`.
- `POST /api/bills/{id}/mark-paid` yêu cầu `ROLE_ADMIN`.
- Các endpoint `/api/**` còn lại yêu cầu authenticated.
- `/internal/v1/**` yêu cầu internal token.

## Biến môi trường

| Biến | Bắt buộc | Mặc định |
|---|---:|---|
| `PORT` | Không | `8081` |
| `DATABASE_URL` | Có | — |
| `APP_JWT_SECRET` | Có | — |
| `APP_CORS_ALLOWED_ORIGINS` | Không | `http://localhost:3000` |
| `BILLING_INTERNAL_TOKEN` | Không | — |
| `PROPERTY_BASE_URL` | Có | — |
| `PROPERTY_INTERNAL_TOKEN` | Không | — |
| `BILLING_QR_BASE_URL` | Không | `https://qr.randompay.vn/` |

## Chạy local

```bash
cd services/billing
go mod tidy
go run ./cmd/api
```

Migration:

```bash
make migrate-up
```

## Contract & migration checklist

Mỗi endpoint khi migrate cần đối chiếu:

- Method/path/query/body.
- Auth/role.
- Success status + JSON field name/type.
- Error status + body thực tế của core.
- Format ngày/số/null/enum.
- Filter semantics AND/OR, `|`, `,`, case-insensitive.
- Ordering.
- Side effects: reference code, QR, payment ledger, outbox.
- Transaction/idempotency.

Golden runtime evidence, behavior matrix và các deviation nằm trong `docs/`.
OpenAPI nằm trong `api/`.

## Definition of Done

- [x] Contract test core vs Go pass cho các endpoint read-only.
- [x] REA parity pass cho 26 endpoint.
- [x] Auth 401/403 đúng quyết định.
- [x] Transaction/idempotency cho payment và first-occupancy.
- [x] `/healthz`, `/readyz`.
- [x] PostgreSQL integration test.
- [x] Backfill/reconcile tool.
- [x] Java `BillingClient` (chưa wire).
- [x] README/OpenAPI/docs cập nhật.

## Ghi chú

- Billing không tạo notification; core vẫn gửi notification trong giai đoạn
  parallel. Khi Notification service hoàn thành, consumer đọc `outbox_events`.
- Billing không cập nhật `apartment.billIds`; cutover write cần core đọc bill
  qua internal API trước.
