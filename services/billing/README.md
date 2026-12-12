# billing — Bill & Payment Service

## Vai trò

Quản lý hóa đơn, đơn giá và thanh toán thủ công. Service được tách từ
`services/core` (Java/Spring) sang Go/Gin.

## Phạm vi v1

**Trong phạm vi:**

- CRUD hóa đơn và các API list/filter/detail tương thích core.
- Admin tạo/sửa/xóa hóa đơn, xác nhận thanh toán.
- Public admin API đọc/cập nhật đơn giá căn hộ (`/api/fee-units`).
- Batch bill creation và batch status update.
- Utility bill form + generate bill nước/điện.
- Excel export `/api/admin/export/bills`.
- Outbox event `bill.created`, `bill.updated`, `bill.paid`, `bill.deleted`,
  `bill.due-soon` cùng internal API poll/ack cho consumer.
- Internal API tạo bill khi resident đầu tiên vào căn hộ.
- Backfill/reconcile từ `bluemoon_db` — xem [docs/backfill.md](docs/backfill.md).

**Ngoài phạm vi v1:**

- Webhook SePay/VNPay/MoMo.
- `contributions` như một module riêng; batch bill chỉ hỗ trợ nước và điện.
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
GET    /api/admin/export/bills

POST   /api/bills/batch
POST   /api/bills/batch-update-status
GET    /api/fee-units
PUT    /api/fee-units
GET    /api/utility-bills
POST   /api/utility-bills/generate
```

`GET /api/fee-units` trả **JSON array** cho dropdown batch, mỗi phần tử là một
loại bill được chọn:

```json
[
  {
    "id": 1,
    "code": "WATER",
    "name": "Nước",
    "price": 15000,
    "unit": "m³",
    "active": true,
    "waterFeePerM3": 15000,
    "electricityFeePerKWh": 3500,
    "apartmentPricePerM2": 300000,
    "serviceFeePerM2": 15000,
    "motorbikeParkingFeeByMonth": 100000,
    "motorbikeParkingFeeByHour": 5000,
    "carParkingFeeByMonth": 1500000,
    "carParkingFeeByHour": 15000
  },
  {
    "id": 2,
    "code": "ELECTRICITY",
    "name": "Điện",
    "price": 3500,
    "unit": "kWh",
    "active": true,
    "waterFeePerM3": 15000,
    "electricityFeePerKWh": 3500,
    "apartmentPricePerM2": 300000,
    "serviceFeePerM2": 15000,
    "motorbikeParkingFeeByMonth": 100000,
    "motorbikeParkingFeeByHour": 5000,
    "carParkingFeeByMonth": 1500000,
    "carParkingFeeByHour": 15000
  }
]
```

`price` của từng phần tử lấy từ `waterFeePerM3` hoặc
`electricityFeePerKWh`. Các raw rate fields được lặp lại trên cả hai phần tử
để client không cần gọi thêm API.

`PUT /api/fee-units` vẫn nhận **raw FeeUnit singleton** (id=1, tất cả 8 rate
fields) và trả raw FeeUnit sau cập nhật; endpoint này chưa được frontend dùng.
Các rate dùng để tính bill (`apartmentPricePerM2`, `serviceFeePerM2`,
`waterFeePerM3`, `electricityFeePerKWh`) phải `>= 1`; các parking fee được phép
`0` để biểu diễn miễn phí. Rate âm luôn bị từ chối.

`POST /api/bills/batch` body:

```json
{
  "billType": "WATER",
  "dueDate": "2026-12-30",
  "apartments": [{"apartmentId": 1, "meterReading": 10.5}]
}
```

Batch chỉ chấp nhận `WATER` và `ELECTRICITY` — đúng hai lựa chọn của
dropdown. Bill type khác trả 400 với body
`{"error":"billType: must be WATER or ELECTRICITY"}`.

Amount được tính ở server, không lấy từ client:

| Bill type | Công thức |
|---|---|
| `WATER` | `meterReading * waterFeePerM3` |
| `ELECTRICITY` | `meterReading * electricityFeePerKWh` |

Apartment được resolve qua Property internal API
(`GET /internal/v1/apartments/{id}`). Toàn bộ bill được tạo trong một
transaction, mỗi bill phát một outbox `bill.created`. Mỗi `apartmentId` chỉ
được xuất hiện một lần trong một request; trùng trả 400.

`POST /api/bills/batch-update-status` body `{ids,status}`; chỉ bill đổi trạng
thái mới phát `bill.updated`, response `{updated:n}`. Khi chuyển
`UNPAID -> PAID`, mỗi bill chưa có successful payment được ghi thêm một dòng
`payments` `MANUAL/SUCCEEDED` với `confirmed_by` là JWT subject, trong cùng
transaction. Chuyển `PAID -> UNPAID` bị từ chối 409 nếu bill đã có successful
payment. Nếu một bill không ghi được ledger, toàn bộ batch rollback.

`GET /api/utility-bills` trả apartment list từ Property
(`GET /internal/v1/apartments`), `waterFeePerM3`, `electricityFeePerKWh` và
`defaultDueDate` (hôm nay + 10 ngày). `POST /api/utility-bills/generate` nhận:

```json
{
  "formData": {
    "water_A0001": 10.5,
    "electricity_A0001": 220
  },
  "dueDate": "2026-12-30"
}
```

Mỗi reading dương tạo một bill `WATER` hoặc `ELECTRICITY`; reading 0/rỗng bị
bỏ qua **sau khi** apartment đã được validate. Reading âm, key sai định dạng,
apartment không tồn tại, hoặc hai key normalize về cùng
`(billType, apartmentNumber)` trả 400. Response `{created:n,bills:[...]}`.

`GET /api/admin/export/bills` trả file XLSX attachment với các cột
`id, apartmentNumber, billType, amount, dueDate, status, description, createdAt`.
Amount được ghi dưới dạng decimal string chính xác với number format `0.00`,
không đi qua `float64`.

### Ràng buộc dữ liệu và lỗi 409

- `DELETE /api/bills/{id}` trả 409 nếu bill còn payment ledger; FK
  `payments.bill_id` là `ON DELETE RESTRICT`.
- `PUT /api/admin/bills/edit/{id}` trả 409 nếu bill `PAID` hoặc đã có
  successful payment.
- `POST /api/bills/batch-update-status` trả 409 khi revert một bill đã có
  successful payment.
- `confirm-payment` idempotent theo `Idempotency-Key`; partial unique index
  `payments(bill_id) WHERE provider='MANUAL' AND status='SUCCEEDED'` chặn
  payment thủ công thành công thứ hai.
- Filter `floors` chấp nhận dấu phẩy, `|` và `;` (ví dụ `floors=1,2`,
  `floors=1|2`).

## API nội bộ

```text
POST /internal/v1/bills/first-occupancy
GET  /internal/v1/bills?apartmentNumber=&status=
GET  /internal/v1/bills/{id}
GET  /internal/v1/bills/by-reference/{code}
POST /internal/v1/bills/{id}/payments/manual
GET  /internal/v1/fee-units
GET  /internal/v1/outbox?limit=50
POST /internal/v1/outbox/{id}/ack
```

`GET /internal/v1/outbox` trả các event chưa publish, order by `id`:

```json
[{"id":1,"aggregateType":"bill","aggregateId":1,"type":"bill.created",
  "payload":{"billId":1},"createdAt":"2026-12-05T08:00:00"}]
```

`POST /internal/v1/outbox/{id}/ack` set `published_at` và idempotent; ack lại
cùng event trả 200 và giữ nguyên timestamp cũ. Consumer phải ack sau khi xử lý
thành công (hoặc skip vĩnh viễn), không ack trước khi xử lý.

Internal API yêu cầu header `X-Internal-Token`.

### Idempotency records

`billing_requests` lưu `(request_id, request_type, bill_id, response)`:

- `request_id` unique toàn cục (primary key); `UNIQUE (request_id,
  request_type)` cũng được khai báo để schema phản ánh scope.
- Reuse cùng `requestId` cho **request type khác** trả 409
  `requestId already used by another request type`.
- Manual payment replay cùng `requestId` nhưng **bill khác** trả 409
  `requestId already used for another bill`.
- Response JSON hỏng/thiếu `billId`/`billIds` trả lỗi server thay vì bị coi là
  chưa xử lý.
- `requestId` và header `Idempotency-Key` tối đa 128 ký tự; dài hơn trả 400,
  không để PostgreSQL `VARCHAR(128)` biến thành 500.

## Background job: bill due-soon reminders

Khi `BILLING_REMINDER_ENABLED=true` (mặc định), `cmd/api` chạy một job nền
context-aware, dừng theo tín hiệu shutdown:

- Chạy mỗi ngày lúc `BILLING_REMINDER_HOUR` UTC (mặc định `8`).
- Lúc startup, nếu giờ hiện tại đã qua giờ hẹn và job chưa chạy trong ngày,
  job chạy bù một lần.
- Mỗi process giữ last-run-date guard để không chạy lặp trong cùng ngày.
- Nếu run lỗi, job retry sau 15 phút trong cùng ngày thay vì đợi tới hôm sau.
- Chọn các bill `UNPAID` có `due_date BETWEEN current_date AND
  current_date + 5 days` và
  `reminder_sent_on IS NULL OR reminder_sent_on < current_date`. Cửa sổ này
  bắt kịp bill được tạo/sửa sau lần chạy đầu tiên.
- Trong **một transaction**: set `bills.reminder_sent_on = current_date` và
  insert outbox event `bill.due-soon` với payload của `billPayload` cộng thêm
  `dueSoonDate` (due date thực tế của bill, `YYYY-MM-DD`).
- Idempotent: chạy lại trong cùng ngày không phát thêm event; migration
  `000002_bill_reminders` thêm cột `reminder_sent_on` và partial index cho
  bill `UNPAID` theo `due_date`.

Notification service đã consume `bill.due-soon`; job này là producer còn thiếu
so với cron 08:00 của Java core.

Migration `000003_billing_integrity` thêm FK `payments.bill_id ON DELETE
RESTRICT`, `billing_requests.bill_id` + unique `(request_id, request_type)` và
partial unique index `payments(bill_id) WHERE provider='MANUAL' AND
status='SUCCEEDED'`.

## Auth

- JWT HS256, claim `role` (`ROLE_ADMIN`, `ROLE_USER`).
- `/api/admin/**` yêu cầu `ROLE_ADMIN`.
- Toàn bộ `/api/bills/**` yêu cầu `ROLE_ADMIN`: `GET /api/bills/list`,
  `GET /api/bills/filter`, `GET /api/bills/{id}`, `DELETE /api/bills/{id}`,
  `POST /api/bills/{id}/mark-paid`, `POST /api/bills/batch`,
  `POST /api/bills/batch-update-status`.
- `/api/fee-units`, `/api/utility-bills/**` yêu cầu `ROLE_ADMIN`.
- Các endpoint `/api/**` còn lại yêu cầu authenticated.
- `/internal/v1/**` yêu cầu internal token.

### Deviation có chủ đích: admin-only bill reads

Java core chỉ yêu cầu authenticated cho `GET /api/bills/list`,
`GET /api/bills/filter`, `GET /api/bills/{id}` và `DELETE /api/bills/{id}`.
Billing yêu cầu `ROLE_ADMIN` cho cả bốn route để đóng lỗ hổng IDOR/leo thang
quyền: trước đây `ROLE_USER` có thể đọc và xóa bill của mọi căn hộ. Đây là
deviation có chủ đích, không phải lỗi parity. User flow hợp lệ dùng BFF
`GET /api/user/apartment-detail`, không gọi trực tiếp các route này.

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
| `BILLING_REMINDER_ENABLED` | Không | `true` |
| `BILLING_REMINDER_HOUR` | Không | `8` (UTC, 0–23) |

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
- [x] Payment-ledger integrity, idempotency-scope, reminder-retry và duplicate
  input tests.
- [x] Handler test cho fee units, batch, utility, export, outbox.
- [x] Backfill/reconcile tool.
- [x] Java `BillingClient` (chưa wire).
- [x] README/OpenAPI/docs cập nhật.

## Ghi chú

- Billing không tạo notification; core vẫn gửi notification trong giai đoạn
  parallel. Khi Notification service hoàn thành, consumer đọc `outbox_events`.
- Billing không cập nhật `apartment.billIds`; cutover write cần core đọc bill
  qua internal API trước.
