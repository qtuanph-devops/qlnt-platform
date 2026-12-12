# notification — Notification Service

Dịch vụ lưu hộp thư thông báo và tiêu thụ outbox hóa đơn từ Billing. Service
được tách từ `services/core` (Java/Spring) sang Go/Gin. Contract đầy đủ nằm ở
[`docs/microservices-contract.md`](../../docs/microservices-contract.md).

## Phạm vi v1

**Trong phạm vi:**

- Hộp thư theo cư dân: check, mark read, mark all read, delete.
- Admin gửi thông báo thủ công cho danh sách cư dân.
- Admin chọn danh sách user (`prepare-batch`) rồi gửi hàng loạt.
- Internal API tạo notification idempotent theo `sourceEventId`.
- Outbox consumer đọc Billing mỗi 2 giây và tạo notification cho
  `bill.created`, `bill.updated`, `bill.paid`, `bill.due-soon`.
- Retry có backoff khi Property/Billing/store tạm thời lỗi.

**Ngoài phạm vi:**

- Gửi email/SMS/OTP. Contract v1 chỉ lưu thông báo trong database.
- Template thông báo.
- Trả về danh sách resident đầy đủ cho `manual_notifications` (xem ghi chú
  tương thích bên dưới).

## Dữ liệu sở hữu

| Bảng | Ghi chú |
|---|---|
| `notifications` | một dòng cho mỗi cư dân; `source_event_id` unique khi khác NULL |
| `manual_notifications` | một dòng cho mỗi lần admin gửi; `resident_ids` là JSONB |
| `notification_batches` | lựa chọn user đang chờ gửi của admin; TTL 30 phút |

Service **không** đọc database của Identity/Property/Billing. Cư dân được tra
qua Identity internal API, người ở được tra qua Property internal API.

## Cấu hình

| Biến | Bắt buộc | Mặc định | Ý nghĩa |
|---|---|---|---|
| `PORT` | không | `8084` | cổng HTTP |
| `DATABASE_URL` | có | — | PostgreSQL DSN |
| `APP_JWT_SECRET` | có | — | base64, >= 32 byte sau decode |
| `APP_CORS_ALLOWED_ORIGINS` | không | `http://localhost:3000` | CSV các origin |
| `NOTIFICATION_INTERNAL_TOKEN` | nên có | — | token cho `/internal/v1/**`; rỗng thì từ chối mọi request internal |
| `IDENTITY_BASE_URL` | có | — | ví dụ `http://localhost:8082` |
| `IDENTITY_INTERNAL_TOKEN` | nên có | — | gửi trong `X-Internal-Token` |
| `PROPERTY_BASE_URL` | có | — | ví dụ `http://localhost:8080` |
| `PROPERTY_INTERNAL_TOKEN` | nên có | — | gửi trong `X-Internal-Token` |
| `BILLING_BASE_URL` | có | — | ví dụ `http://localhost:8081` |
| `BILLING_INTERNAL_TOKEN` | nên có | — | gửi trong `X-Internal-Token` |
| `OUTBOX_POLL_INTERVAL` | không | `2s` | chu kỳ poll outbox |
| `LOG_LEVEL` | không | `info` | `debug`, `info`, `warn`, `error` |
| `GIN_MODE` | không | `release` | do main tự set nếu trống |

Nếu token nội bộ rỗng, service vẫn khởi động nhưng log cảnh báo; middleware
internal sẽ từ chối request và client gửi header rỗng sẽ bị đối tác từ chối.

## API public

Tất cả endpoint public cần `Authorization: Bearer <JWT>`. JWT HS256 có `sub` là
username, `role` là `ROLE_ADMIN` hoặc `ROLE_USER`.

| Method | Path | Role | Body / response |
|---|---|---|---|
| POST | `/api/admin/send-noti` | admin | `{residentIds?,userIds?,message}` → `{success,message}` (+ `failedUsers`, `failedCount` khi có user bị skip) |
| GET | `/api/admin/notifications/manual` | admin | danh sách `{id,message,residentIds,createdAt}` |
| POST | `/api/admin/notifications/prepare-batch` | admin | `[userIds]` → text `success` |
| POST | `/api/admin/notifications/batch/send` | admin | `{message}` → `{success,successCount,failedUsers,failedCount,message}` |
| GET | `/api/notifications/check` | user | `{unreadNotifications,readNotifications,unreadCount}` |
| POST | `/api/notifications/mark-as-read` | user | mark tất cả của cư dân hiện tại |
| PUT | `/api/notifications/mark-as-read/{id}` | user | mark một notification thuộc cư dân hiện tại |
| DELETE | `/api/notifications/delete/{id}` | user | xóa một notification thuộc cư dân hiện tại |

Notification item:

```json
{
  "id": 12,
  "residentId": 7,
  "message": "Hóa đơn WATER mới cho căn hộ A0001...",
  "linkHeader": "Bill: Tiền nước tháng 12",
  "linkApi": "/bills/5/payment",
  "linkAPI": "/bills/5/payment",
  "read": false,
  "createdAt": "2026-12-05T09:00:00"
}
```

`linkApi` là tên trong contract; `linkAPI` được trả thêm vì frontend hiện tại
đọc `notification.linkAPI` (`NavbarLinksAdmin.js`). Hai field luôn cùng giá trị.

`GET /api/notifications/check` trả đúng ba key. Khi user không có `residentId`,
service trả `{"unreadNotifications":[],"readNotifications":[],"unreadCount":0}`.

Khi user đánh dấu/xóa, service giới hạn theo `resident_id` của JWT subject; ID
của cư dân khác trả 404.

`POST /api/admin/send-noti` nhận `residentIds`, `userIds`, hoặc cả hai:

```json
{"residentIds":[10,11],"userIds":[1,2],"message":"Thông báo"}
```

- `residentIds` được dùng trực tiếp (sau khi xác thực tồn tại bên dưới).
- `userIds` được tra qua Identity `GET /internal/v1/users/{id}` để lấy
  `residentId`.
- Nếu có cả hai, service merge theo thứ tự `residentIds` trước rồi đến resident
  của `userIds`, và dedupe toàn bộ danh sách.
- Danh sách resident sau merge được xác thực qua Identity
  `POST /internal/v1/residents/batch-get`. Resident không còn tồn tại bị bỏ
  qua và trả trong `failedResidents` (key là resident ID dạng chuỗi, value
  `resident not found`), không tạo notification cho ID đó.
- User không tồn tại hoặc không có `residentId` bị bỏ qua và trả trong
  `failedUsers` (key là user ID dạng chuỗi).
- `failedCount` là tổng số user + resident bị bỏ qua. `N` trong message chỉ
  đếm cư dân thực sự nhận thông báo.
- Identity lỗi tạm thời → trả 502 và không tạo notification/manual row nào.
- Nếu tất cả ID bị bỏ qua, trả 200 với `N=0`, không tạo dòng
  `manual_notifications`.

Response khi mọi cư dân đều hợp lệ giữ đúng hai key:

```json
{"success":true,"message":"Đã gửi thông báo đến 3 cư dân"}
```

Notification và dòng `manual_notifications` được ghi trong cùng transaction.
Frontend `NotifModal.js` hiện gửi user ID trong field `residentIds`; backend đã
hỗ trợ field đúng là `userIds` và frontend sẽ được cập nhật riêng.

`POST /api/admin/notifications/batch/send` tra từng user qua Identity:

- user có `residentId` → tạo notification;
- user không có `residentId` hoặc không tồn tại → ghi vào `failedUsers`
  (key là user ID dạng chuỗi, value là username hoặc `User ID: N`);
- Identity lỗi tạm thời → trả 502 và **không** xóa batch để có thể gửi lại;
- batch hết hạn trong lúc resolve → trả 400 `Batch đã hết hạn, vui lòng chọn
  lại người dùng`; batch bị prepare-batch khác thay thế → trả 409 `Batch đã
  thay đổi, vui lòng chọn lại người dùng`;
- gửi xong (kể cả 0 cư dân) → xóa đúng snapshot batch đã đọc.

Batch được lưu theo username admin, hết hạn sau 30 phút. `prepare-batch` loại
ID trùng và ID <= 0. Completion chỉ xóa khi
`admin_username`, `created_at` và `expires_at` còn khớp snapshot; không có
notification nào được ghi nếu batch đã hết hạn hoặc bị thay thế.

## API internal

| Method | Path | Body | Response |
|---|---|---|---|
| POST | `/internal/v1/notifications` | `{residentId,message,linkHeader,linkAPI,sourceEventId}` | 201 nếu tạo mới, 200 nếu replay |

Mọi request cần `X-Internal-Token`. `sourceEventId` bắt buộc. Unique partial
index trên `notifications(source_event_id)` bảo đảm insert lại không tạo bản
ghi trùng.

## Outbox consumer

Mỗi chu kỳ:

1. `GET {BILLING_BASE_URL}/internal/v1/outbox?limit=50`
2. Với mỗi event theo thứ tự:
   - `bill.deleted`: bỏ qua vĩnh viễn, ack.
   - `bill.created`, `bill.updated`, `bill.paid`, `bill.due-soon`:
     `GET /internal/v1/apartments/by-number/{apartmentNumber}` rồi
     `GET /internal/v1/apartments/{id}/occupants`;
     tạo một notification cho mỗi `residentId` với
     `sourceEventId = "<eventId>:<residentId>"`.
   - event type lạ, payload hỏng, thiếu `billId`/`apartmentNumber`, hoặc
     apartment không tồn tại: bỏ qua vĩnh viễn, ack để không chặn outbox.
   - `domain.ValidationError` từ internal create được coi là permanent.
3. `POST /internal/v1/outbox/{id}/ack` sau khi xử lý xong hoặc skip vĩnh viễn.

Lỗi tạm thời (Property/Billing/store không truy cập được) không ack; worker
chờ backoff 1s, 2s, 4s... tối đa 30s rồi poll lại. Mỗi event có tối đa 5 lần
thử (mặc định); sau lần thứ 5, event được ghi vào `notification_dead_letters`
(event ID, payload JSONB, last error, attempts, created_at) rồi ack Billing để
các event phía sau tiếp tục. Worker log lỗi khi dead-letter. Vì create
idempotent theo `sourceEventId`, retry không tạo notification trùng.

Worker dừng khi nhận SIGINT/SIGTERM cùng lúc với HTTP server.

## Migration

```bash
make migrate-up DATABASE_URL=postgres://user:pass@localhost:5432/qlnt_notification?sslmode=disable
make migrate-down DATABASE_URL=...
```

Migration là `golang-migrate` versioned, gồm `000001_init` (notifications,
manual broadcasts, batches) và `000002_dead_letters`
(`notification_dead_letters`). App không tự chạy migration lúc start.

## Chạy và test

```bash
go build ./...
go test ./...
go vet ./...
gofmt -w .

# chạy service (đã set đủ env)
make run

# integration test cần schema đã migrate và database tên có _test/_review
TEST_DATABASE_URL=postgres://user:pass@localhost:5432/qlnt_notification_test?sslmode=disable go test ./... -count=1
```

Integration test chỉ chạy khi có `TEST_DATABASE_URL` trỏ tới database test có
tên chứa `_test` hoặc `_review`; test tự skip nếu thiếu DSN, sai marker hoặc
chưa migrate. Test **không** fallback sang `DATABASE_URL` và chỉ TRUNCATE sau
khi qua guard, để không thể xóa nhầm database runtime. Unit test dùng fake
store/client nên không cần PostgreSQL, Identity, Property hay Billing.

## Ghi chú tương thích

- Contract dùng `linkApi`; frontend hiện tại đọc `linkAPI`, nên response trả cả
  hai field cùng giá trị.
- `GET /api/admin/notifications/manual` trả `residentIds` (JSONB trong schema
  mới) thay vì danh sách entity `Resident` lồng nhau của Java core.
- Service validate message không rỗng cho cả gửi thủ công và gửi batch; core
  chỉ validate ở batch send.
- Mark read/delete kiểm tra notification thuộc đúng `resident_id` của JWT
  subject; core không kiểm tra quyền sở hữu.
- `send-noti` nhận thêm `userIds`, merge với `residentIds` và dedupe trước khi
  xác thực resident qua Identity batch-get; `prepare-batch` cũng loại ID trùng
  và ID <= 0 trước khi lưu.
- Lỗi trả theo `{"error":"message"}` (Go contract), không dùng text/plain như
  một số nhánh lỗi của Spring core.

## Trạng thái phụ thuộc

Đã đối chiếu với working tree hiện tại của các service khác:

- **Billing** có `GET /internal/v1/outbox?limit=` trả JSON array với
  `createdAt` dạng LocalDateTime (không timezone) và
  `POST /internal/v1/outbox/{id}/ack` idempotent. Client của service này đã
  parse cả LocalDateTime lẫn RFC3339.
- **Identity** có `GET /internal/v1/users/{id}`,
  `GET /internal/v1/users/by-username/{name}` và
  `POST /internal/v1/residents/batch-get`, trả `residentId` nullable.
- **Property** có `GET /internal/v1/apartments/by-number/{number}` và
  `GET /internal/v1/apartments/{id}/occupants` đúng shape consumer cần.
- **Billing** chạy job due-soon hằng ngày và phát `bill.due-soon` vào outbox
  (migration `000002_bill_reminders`); Notification consume event này.

Không cần thay đổi thêm ở Billing/Property/Identity cho phạm vi notification v1.

`/readyz` kiểm tra PostgreSQL (dependency bắt buộc để phục vụ mọi API). Identity,
Property và Billing là outbound dependencies: outage của chúng trả lỗi 502 cho
request liên quan và worker backoff, nhưng không làm pod bị restart hàng loạt.
Lỗi outbound được log kèm event/request context.
