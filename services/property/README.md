# property — Apartment & Occupancy Service

## Vai trò

Quản lý tài sản căn hộ và quan hệ cư dân–căn hộ. Đây là service được tách từ
`services/core` (Java/Spring) sang Go/Gin.

## Phạm vi v1

**Trong phạm vi:**

- CRUD căn hộ/apartment.
- Quản lý cư dân thuộc căn hộ (`apartment_occupancies`).
- Quản lý trạng thái căn hộ: trống, đang thuê, đã ở.
- Cung cấp thông tin căn hộ/occupancy cho `billing` qua API nội bộ.

**Ngoài phạm vi v1:**

- `rooms`, `rentals`, `parking_lots` — chưa có trong code core.
- Tạo hóa đơn, thanh toán, QR.
- Quản lý tài khoản đăng nhập, hồ sơ resident gốc.

## Dữ liệu sở hữu

| Dữ liệu | Owner | Ghi chú |
|---|---|---|
| `apartments` | property | source of truth |
| `apartment_occupancies` | property | thay cho `apartment_residents` + `resident_apartment_numbers` |
| `resident_projection` | property | read-only projection, sync từ identity/core |
| `residents` (profile gốc) | identity | property không ghi |
| `bills`, `apartment_fee_units` | billing | property không ghi |
| `notifications` | notification | property không ghi |

## Implementation standard

- Go 1.23+ (pin version trong `go.mod`).
- Gin.
- PostgreSQL, pgx/v5.
- JWT HS256 dùng chung `APP_JWT_SECRET` giai đoạn đầu; JWKS sau.
- Migration bằng `golang-migrate`, không chạy lúc app start.
- `/healthz`, `/readyz`, `/metrics`.
- Public API giữ nguyên path/JSON của core để frontend không phải sửa.

## API public

Giữ tương thích với core:

```text
GET    /api/apartments/list                 (ROLE_ADMIN)
GET    /api/apartments/filter               (ROLE_ADMIN)
GET    /api/apartments/floors               (authenticated)
POST   /api/apartments/batch-update-status  (ROLE_ADMIN)

GET    /api/admin/apartment-list
POST   /api/admin/apartment-list/add-apartment
GET    /api/admin/apartment-list/residents/{apartmentId}
GET    /api/admin/apartment-list/edit-apartment/{id}
POST   /api/admin/apartment-list/edit-apartment
DELETE /api/admin/apartment-list/delete/{id}
```

## API nội bộ

```text
GET    /internal/v1/apartments
GET    /internal/v1/apartments/{id}
GET    /internal/v1/apartments/by-floor?floors=1,2
GET    /internal/v1/apartments/by-number/{number}
GET    /internal/v1/apartments/{id}/occupants
POST   /internal/v1/apartments/{id}/occupants
DELETE /internal/v1/apartments/{id}/occupants/{residentId}
GET    /internal/v1/residents/{id}/apartments
PUT    /internal/v1/residents/{id}/apartments
POST   /internal/v1/residents/{id}/apartments/{apartmentNumber}/billing-complete
PUT    /internal/v1/residents/{id}/projection
DELETE /internal/v1/residents/{id}/projection
```

Internal API yêu cầu header `X-Internal-Token`.

### First-occupancy billing signal

Khi occupancy ACTIVE đầu tiên của một căn hộ được tạo (qua assign hoặc sync),
property ghi `apartment_occupancies.billing_status='PENDING'`; occupancy thứ hai
trở đi ghi `DONE`. `PUT /internal/v1/residents/{id}/apartments` trả:

```json
{
  "added": ["A0001"],
  "removed": [],
  "firstOccupancy": [
    {"apartmentNumber": "A0001", "occupancyId": 42}
  ],
  "firstOccupancyApartmentNumbers": ["A0001"]
}
```

`firstOccupancy` là trạng thái bền vững: nó liệt kê mọi occupancy ACTIVE còn
`PENDING` của resident (kể cả từ lần sync trước), sắp theo apartment ID. Nhờ vậy
retry sync sau khi billing fail vẫn thấy apartment cần tạo bill, còn second
occupant đã `DONE` không bị trả lại. `firstOccupancyApartmentNumbers` chỉ giữ
cho tương thích và chỉ liệt kê first occupancy tạo trong lần sync hiện tại.

Sau khi billing tạo bill thành công, gọi
`POST /internal/v1/residents/{id}/apartments/{apartmentNumber}/billing-complete`
để set `DONE` (idempotent, 204; 404 nếu không có occupancy ACTIVE).

## Auth

- JWT HS256, claim `role` (`ROLE_ADMIN`, `ROLE_USER`).
- `/api/admin/**` yêu cầu `ROLE_ADMIN`.
- `GET /api/apartments/list`, `GET /api/apartments/filter` và
  `POST /api/apartments/batch-update-status` yêu cầu `ROLE_ADMIN` vì list/filter
  trả tên cư dân (PII); các endpoint `/api/**` còn lại chỉ cần authenticated.
- `/internal/v1/**` yêu cầu internal token.

## Biến môi trường

| Biến | Bắt buộc | Mặc định |
|---|---:|---|
| `PORT` | Không | `8080` |
| `DATABASE_URL` | Có | — |
| `APP_JWT_SECRET` | Có | — |
| `APP_CORS_ALLOWED_ORIGINS` | Không | `http://localhost:3000` |
| `PROPERTY_INTERNAL_TOKEN` | Không | — |
| `IDENTITY_BASE_URL` | Không | — |

## Chạy local

```bash
cd services/property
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
- Filter semantics AND/OR, `|`, case-insensitive.
- Ordering.
- Side effects: status transition, `firstOccupancy`.
- Transaction/idempotency.

Golden response và seed data nằm trong `contract/`. OpenAPI nằm trong
`api/openapi.yaml`. Hành vi chi tiết nằm trong `docs/property-behavior.md`.

## Definition of Done

- [ ] Contract test core vs Go pass.
- [ ] Auth 401/403 đúng.
- [ ] Transaction/side effect đúng.
- [ ] `/healthz`, `/readyz`.
- [ ] Golden test cho các endpoint public.
- [ ] README/OpenAPI cập nhật.

## Ghi chú

`billing` chỉ lấy thông tin căn hộ/occupancy qua API của `property`, không đọc
trực tiếp database. Property không tạo hóa đơn; khi resident đầu tiên vào căn hộ,
property trả `firstOccupancy=true` để orchestrator gọi billing.
