# Billing migration decisions

Các quyết định dưới đây áp dụng cho Billing v1. Mỗi mục ghi rõ hành vi core,
hành vi Billing và lý do.

## D1 — Data ownership

- Billing sở hữu `bills`, `apartment_fee_units`, `payments`, `outbox_events`,
  `billing_requests`.
- Property sở hữu `apartments`, occupancy và floor/area/status.
- Identity sở hữu `residents`.
- Billing chỉ đọc apartment qua `GET /internal/v1/apartments/by-number/{number}`
  và `GET /internal/v1/apartments/by-floor`.
- Billing không ghi `apartment.billIds`; core vẫn giữ tập này trong giai đoạn
  parallel và sẽ bỏ khi cutover.

## D2 — Money type

- Core dùng `Double`.
- Billing dùng `NUMERIC(14,2)` trong PostgreSQL và `decimal.Decimal` trong Go.
- JSON trả `amount` dạng number, không phải string; giá trị `1500000` và
  `1500000.0` tương đương khi so sánh JSON.
- NUMERIC(14,2) làm tròn tối đa 2 chữ số thập phân; dữ liệu core có nhiều hơn
  2 chữ số sẽ bị làm tròn khi backfill.
- Contract test normalize số; frontend không phải sửa.

## D3 — Auth error shape

- Core: request không token trả 403 body rỗng; token hợp lệ sai role trả
  Spring error JSON.
- Billing:
  - Không token/sai token -> 401 `{"error":"unauthorized"}`.
  - Thiếu internal token -> 401 `{"error":"unauthorized"}`.
  - Token hợp lệ sai role -> 403 Spring error shape
    `{timestamp,status,error,path}`.
- Đây là deviation có chủ đích để lỗi auth rõ ràng và nhất quán với Property.

## D4 — `mark-paid` security

- Core: mọi user authenticated đều gọi được `POST /api/bills/{id}/mark-paid`;
  bill không tồn tại trả 500 text do `GlobalExceptionHandler`.
- Billing:
  - Yêu cầu `ROLE_ADMIN`.
  - Bill không tồn tại trả 404 JSON `{"error":"not found"}`.
  - Bill tồn tại trả đúng body core `{"status":"success","message":"..."}`.
- Lý do: endpoint này không được frontend sử dụng và hành vi core là lỗ hổng
  phân quyền.

## D5 — Validation error body

- Core trả Spring Boot default error body cho `@Valid` failures:
  `{timestamp,status,error,path}`; không trả field message.
- Billing giữ đúng shape này cho admin create/edit và filter parse errors.
- Field-level chi tiết được log nội bộ, không đưa ra response.

## D6 — Notification

- Core tạo `notifications` trực tiếp trong `BillService`.
- Billing chỉ ghi `outbox_events` (`bill.created`, `bill.updated`, `bill.paid`,
  `bill.deleted`).
- Trong giai đoạn parallel, core vẫn gửi notification. Khi Notification service
  hoàn thành, consumer đọc outbox.
- Billing không ghi DB notification.
- `mark-paid` là endpoint compatibility, không ghi payment ledger và không phát
  outbox; `confirm-payment`/manual payment mới phát `bill.paid`.

## D7 — Floor filter

- Core filter `floors` bằng cách join `apartments` trong cùng DB.
- Billing gọi Property internal by-floor, sau đó filter `bills.apartment_number`.
- Nếu Property không reachable, Billing trả 503 thay vì trả kết quả sai.
- `floors` rỗng hoặc toàn token invalid bị bỏ qua giống core.
- AND + floor không match apartment nào -> `[]`.
- OR + floor không match + không còn điều kiện khác -> `[]`.

## D8 — First occupancy

- Core tạo 2–3 bill khi resident đầu tiên vào căn hộ:
  - thuê nhà nếu status `RENT`
  - dịch vụ
  - quản lý (7000/m2)
- Billing nhận `POST /internal/v1/bills/first-occupancy` với `requestId`.
- Billing đọc apartment snapshot + fee unit, tạo bill trong một transaction,
  lưu `billing_requests` và outbox.
- Gọi lại cùng `requestId` trả `created=false` và cùng bill IDs.
- `requestId` do orchestrator sinh và phải unique theo từng episode
  (apartment + resident + lần vào ở). Billing không tự suy ra từ resident.

## D9 — Ordering

- Core dùng `findAll()` hoặc `HashSet` cho OR, nên thứ tự không đảm bảo.
- Billing luôn `ORDER BY id`.
- Đây là deviation có chủ đích để kết quả deterministic.

## D10 — Timestamp precision

- Core `LocalDateTime` có thể trả fractional seconds tới nanosecond
  (ví dụ `.2320638`).
- PostgreSQL `TIMESTAMPTZ` lưu microsecond; Billing trả tối đa 6 chữ số thập
  phân và bỏ trailing zeros.
- Contract test normalize timestamp; sai khác precision không ảnh hưởng frontend.

## D11 — Bill/apartment link

- Core lưu `Apartment.billIds` và cập nhật khi create/delete bill.
- Billing chỉ lưu `apartment_number` + `apartment_id` snapshot.
- Không cập nhật `apartment.billIds`.
- Trước khi cutover write, core phải đọc bill qua Billing internal API và bỏ
  phụ thuộc `billIds`.

## D12 — Deferred endpoints

Các endpoint frontend đang gọi nhưng core chưa implement được defer khỏi v1:

- `POST /api/bills/batch-update-status`
- `POST /api/bills/batch`
- `GET /api/fee-units`
- `/api/utility-bills/**`
- `/api/admin/export/bills`

Không thêm contract mới khi chưa chốt với frontend.
