# Billing behavior matrix

Nguồn: source Java core + REA runtime baseline
`ev_1052ffedc7f33fc8c45b5f27fdc5548b8152f67bac00e8f40d09919dfae0089c`
(24 request) và REA parity `ev_78132bd386f826994ef5f52efb0fdf52fce89ba558a1def778370fde0cb24f48`
(26 request).

## Public bill API

| Method | Path | Auth | Success | Ghi chú |
|---|---|---|---|---|
| GET | `/api/bills/list` | authenticated | 200 array DTO rút gọn | `description` null -> `""` |
| GET | `/api/bills/filter` | authenticated | 200 array DTO rút gọn | AND/OR, filter semantics bên dưới |
| GET | `/api/bills/{id}` | authenticated | 200 full Bill | 404 body rỗng |
| POST | `/api/bills/{id}/mark-paid` | Billing: ROLE_ADMIN | 200 `{status,message}` | Core: mọi user; missing -> 500 text |
| DELETE | `/api/bills/{id}` | authenticated | 200 `{status,message}` | Missing vẫn 200 |

### DTO list

```json
{
  "id": 1,
  "apartmentNumber": "A0001",
  "billType": "FIXED_COST",
  "amount": 1500000,
  "dueDate": "2026-12-10",
  "description": "phí thuê căn hộ A0001",
  "status": "UNPAID"
}
```

### Full Bill

```json
{
  "id": 1,
  "apartmentNumber": "A0001",
  "billType": "FIXED_COST",
  "amount": 1500000,
  "dueDate": "2026-12-10",
  "description": "phí thuê căn hộ A0001",
  "status": "UNPAID",
  "createdAt": "2026-12-01T08:00:00",
  "qrCodeUrl": "https://qr.randompay.vn/",
  "transactionId": null,
  "lastCheckTime": null,
  "paymentError": null,
  "paymentReferenceCode": "RF120261201080000",
  "invoiceId": null,
  "paid": false
}
```

`paid` là field derive từ `status == PAID`.

## Admin bill API

| Method | Path | Auth | Success | Ghi chú |
|---|---|---|---|---|
| GET | `/api/admin/bills` | ROLE_ADMIN | 200 full list | order by id |
| POST | `/api/admin/bills` | ROLE_ADMIN | 200 text `Bill added successfully` | validate apartment qua Property |
| GET | `/api/admin/bills/{id}` | ROLE_ADMIN | 200 full Bill | 404 body rỗng |
| PUT | `/api/admin/bills/edit/{id}` | ROLE_ADMIN | 200 text `Bill updated successfully` | không đổi status |
| DELETE | `/api/admin/bills/{id}` | ROLE_ADMIN | 204 | missing vẫn 204 |
| POST | `/api/admin/bills/{id}/confirm-payment` | ROLE_ADMIN | 200 full Bill | lỗi trả 400 text |

Không xóa bill `PAID`, kể cả khi bill chưa có payment ledger row; bill có bất kỳ
payment ledger row nào cũng bị từ chối xóa với 409.

### Create/edit validation

Core dùng `BillDTO`:

- `apartmentNumber`: not null, không rỗng, phải tồn tại.
- `billType`: not null, thuộc enum.
- `description`: not null; rỗng được phép.
- `amount`: not null, `>= 1`.
- `dueDate`: not null, `> today` theo calendar date.

Core trả Spring default error body khi validation fail:

```json
{
  "timestamp": "2026-12-05T08:20:12.957+00:00",
  "status": 400,
  "error": "Bad Request",
  "path": "/api/admin/bills"
}
```

Billing giữ shape này.

### Create side effects

- `status=UNPAID`.
- `createdAt=now`.
- `paymentReferenceCode = "RF" + id + yyyyMMddHHmmss`.
- `qrCodeUrl = BILLING_QR_BASE_URL` (mặc định `https://qr.randompay.vn/`).
- Outbox `bill.created`.
- Không cập nhật `apartment.billIds`.
- Không tạo notification.

### Confirm payment

- Bill missing -> 400 text `Không tìm thấy hóa đơn`.
- Bill đã PAID -> 400 text `Hóa đơn đã được thanh toán`.
- Success:
  - `status=PAID`
  - `lastCheckTime=now`
  - `paymentError=null`
  - payment row `MANUAL/SUCCEEDED`
  - outbox `bill.paid`
  - trả full Bill JSON.
- Hỗ trợ header `Idempotency-Key`: request lặp trả lại bill cũ.

## Filter semantics

Query params:

- `apartmentNumber`: substring, case-insensitive.
- `description`: substring, case-insensitive.
- `minAmount`, `maxAmount`: inclusive, number.
- `billType`: `|` separated, invalid token bị bỏ.
- `fromDueDate`, `toDueDate`: ISO date, inclusive.
- `status`: `|` separated, invalid token bị bỏ.
- `floors`: `,` separated integer, invalid token bị bỏ.
- `filterLogic`: `OR` case-insensitive; còn lại AND.

Hành vi:

- AND không điều kiện -> toàn bộ bill.
- OR không điều kiện -> `[]`.
- AND + floors không match -> `[]`.
- OR + floors không match + không điều kiện khác -> `[]`.
- OR + floors không match + còn điều kiện khác -> bỏ nhánh floor, các nhánh khác
  vẫn áp dụng.
- Billing order by id; core OR dùng HashSet nên thứ tự không đảm bảo.

## Internal API

### First occupancy

```json
POST /internal/v1/bills/first-occupancy
{
  "apartmentNumber": "A0001",
  "requestId": "first-occupancy:A0001:101:episode-1"
}
```

Response:

```json
{
  "requestId": "...",
  "created": true,
  "bills": [ ... ]
}
```

- `created=false` khi requestId đã xử lý.
- Bill set:
  - nếu apartment status `RENT`: `phí thuê căn hộ {number}`, amount = area ×
    `apartmentPricePerM2`.
  - luôn có `phí dịch vụ căn hộ{number}`, amount = area × `serviceFeePerM2`.
  - luôn có `phí quản lý căn hộ{number}`, amount = area × 7000.
- `billType=FIXED_COST`, `dueDate = occurredAt + 10 days`.
- Transaction + outbox `bill.created` cho từng bill.

### Other internal endpoints

| Method | Path | Response |
|---|---|---|
| GET | `/internal/v1/bills?apartmentNumber=&status=` | full bill array |
| GET | `/internal/v1/bills/{id}` | full bill / 404 |
| GET | `/internal/v1/bills/by-reference/{code}` | full bill array |
| POST | `/internal/v1/bills/{id}/payments/manual` | full bill; idempotent theo requestId |
| GET | `/internal/v1/fee-units` | fee unit |

## Error contract

| Tình huống | Billing |
|---|---|
| Không token | 401 `{"error":"unauthorized"}` |
| Sai role | 403 Spring error body |
| Internal token sai | 401 `{"error":"unauthorized"}` |
| Bill không tồn tại (GET) | 404 body rỗng |
| Bill không tồn tại (mark-paid) | 404 `{"error":"not found"}` |
| Validation admin | 400 Spring error body |
| Property unavailable | 503 `{"error":"property service unavailable"}` |
| Property 404 khi create | 400 Spring error body |
| Lỗi nội bộ | 500 `{"error":"internal server error"}` |

## Enum

```text
BillStatus: UNPAID | PAID
BillType:   FIXED_COST | SERVICE_COST | CONTRIBUTION | ELECTRICITY | WATER | OTHER
```

Không thêm `OVERDUE` trong v1; frontend có case nhưng core chưa bao giờ trả.
