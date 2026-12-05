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
- Batch/utility validation trả Go shape `{"error":"<field>: <message>"}` để
  client đọc được lý do cụ thể (ví dụ billType phải WATER/ELECTRICITY).
- Field-level chi tiết khác được log nội bộ, không đưa ra response.

## D6 — Notification

- Core tạo `notifications` trực tiếp trong `BillService`.
- Billing chỉ ghi `outbox_events` (`bill.created`, `bill.updated`, `bill.paid`,
  `bill.deleted`, `bill.due-soon`).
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
- Billing chấp nhận comma, `|` và `;` làm separator để tương thích các bản
  frontend cũ; contract vẫn ghi comma là format chuẩn.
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

Các endpoint từng bị defer đã được implement trong các cut sau:

- `POST /api/bills/batch-update-status`
- `POST /api/bills/batch`
- `GET /api/fee-units`
- `/api/utility-bills/**`
- `/api/admin/export/bills`

Chúng vẫn giữ path/JSON đã chốt với frontend.

## D13 — Payment ledger integrity

- `payments.bill_id` dùng `ON DELETE RESTRICT`; xóa bill còn payment trả 409
  `{"error":"Không thể xóa hóa đơn đã có thanh toán"}`.
- Bill `PAID` hoặc bill có successful payment là immutable: admin edit trả 409.
- Batch `PAID -> UNPAID` bị từ chối 409 nếu bill có successful payment; nếu
  không có payment (ví dụ bill được mark-paid compatibility) thì được phép.
- Batch `UNPAID -> PAID` tạo một payment `MANUAL/SUCCEEDED` với amount bằng
  bill amount và `confirmed_by` là JWT subject, trong cùng transaction với
  status update/outbox.
- Partial unique index `payments(bill_id) WHERE provider='MANUAL' AND
  status='SUCCEEDED'` bảo đảm không thể có hai successful manual payment cho
  cùng bill. Confirm-payment replay cùng `Idempotency-Key` trả lại bill cũ.

## D14 — Idempotency scope

- `billing_requests` lưu `bill_id` và có `UNIQUE (request_id, request_type)`;
  `request_id` vẫn là primary key nên một ID không thể thuộc hai operation.
- Lookup/save luôn scope theo `request_type`.
- Manual payment so sánh cả `billing_requests.bill_id` và `response.billId` với
  bill đang thanh toán; mismatch trả 409.
- Cross-type reuse trả 409. Response JSON hỏng/thiếu bill IDs trả lỗi server
  thay vì bị coi là chưa xử lý.
- `requestId`/`Idempotency-Key` dài quá 128 ký tự trả 400.

## D15 — Fee-unit zero semantics

- Parking fee được phép `0`.
- Các rate dùng để tạo bill (`apartmentPricePerM2`, `serviceFeePerM2`,
  `waterFeePerM3`, `electricityFeePerKWh`) phải `>= 1`; vì vậy positive reading
  luôn tạo amount `>= 1`.
- Utility generation validate apartment cho cả reading `0` trước khi skip.

## D16 — Duplicate batch input

- Mỗi `apartmentId` chỉ xuất hiện một lần trong batch create.
- Utility key được normalize bằng `(billType, trimmed apartmentNumber)`;
  hai key trùng normalized trả 400.
- Lý do: tránh hai bill/outbox event cho cùng apartment và cùng loại.

## D17 — Reminder window and retry

- Job chọn `due_date BETWEEN current_date AND current_date + 5` để bắt kịp bill
  tạo/sửa sau lần chạy đầu.
- Run lỗi retry sau 15 phút trong cùng ngày; `lastRunDate` chỉ được set sau khi
  run thành công. `reminder_sent_on` vẫn là idempotency guard ở DB.
- `dueSoonDate` trong event là due date thực tế của từng bill.
