# Property service — migration decisions

Các quyết định dưới đây áp dụng cho Property v1. Mỗi mục ghi rõ hành vi core
(behavior reference) và quyết định của Property, kèm lý do.

## D1 — Resident projection thiếu

- Core: `GET /api/apartments/list` gọi `residentService.findById` cho từng
  resident ID; thiếu resident → `RuntimeException("Resident not found")` → 500.
- Property: skip resident thiếu, log warning, vẫn trả apartment với
  `residentName` từ các resident còn lại.
- Lý do: `resident_projection` là read model sync từ identity; eventual
  consistency có thể làm projection chậm. Property không nên 500 toàn bộ danh
  sách vì một projection chưa kịp sync.
- Đây là **deviation có chủ đích**; contract test phải ghi rõ.

## D2 — `billIds` trong admin apartment list

- Core: `Apartment.billIds` là element collection; admin list trả array.
- Property: trả `billIds: []` trong v1.
- Lý do: `bills` thuộc Billing; Property không sở hữu và không đọc DB Billing.
- Khi Billing có API, có thể thay bằng call nội bộ hoặc bỏ field.

## D3 — `POST /api/apartments/batch-update-status` role

- Core: có `@PreAuthorize("hasAuthority('ROLE_ADMIN')")` nhưng không bật
  `@EnableMethodSecurity`; thực tế chỉ cần authenticated.
- Property: enforce `ROLE_ADMIN`.
- Lý do: đây là ý định rõ ràng của code; sửa lỗ hổng bảo mật khi tách service.
- Đây là **deviation có chủ đích**; test ROLE_USER → 403.

## D4 — Ordering

- Core: không `ORDER BY`; thứ tự phụ thuộc DB/HashSet.
- Property: `ORDER BY id` cho list/filter/floors/residentIds để deterministic.
- Lý do: contract test và UI ổn định; frontend không phụ thuộc thứ tự.
- Đây là **deviation nhỏ**, không thay đổi tập dữ liệu.

## D5 — Write validation

- Core: `add-apartment` không có `@Valid`; bỏ qua `status` trong body, luôn tạo
  `VACANT`; `edit-apartment` tìm theo `apartmentNumber`, chỉ update
  `roomNumber/floor/area/status`, không update `type`; không tìm thấy → NPE 500.
- Property v1: giữ đúng các hành vi trên để parity.
- Lý do: không trộn migration với việc sửa validation. Nếu muốn validate, làm
  PR riêng sau cutover và ghi rõ divergence.

## D6 — Auth error body

- Core: không cấu hình `AuthenticationEntryPoint`; khả năng cao thiếu/sai token
  → 403 body rỗng.
- Property: middleware trả 401 JSON `{"error":"unauthorized"}` cho thiếu/sai
  token; 403 JSON `{"error":"forbidden"}` cho thiếu role.
- Lý do: chuẩn HTTP và frontend đã có xử lý 401 (logout). Đây là **deviation**
  cần verify lại với core thật; nếu muốn parity tuyệt đối, đổi middleware sau.

## D7 — Ownership

- Identity sở hữu `residents` profile.
- Property sở hữu `apartments`, `apartment_occupancies`.
- Property giữ `resident_projection` như read model; không ghi `residents`.
- Billing sở hữu `bills`; Property không tạo bill.

## D8 — First occupancy → billing

- Property trả `firstOccupancy` / `firstOccupancyApartmentNumbers`.
- Orchestrator (identity/core hoặc billing) gọi billing để tạo bill.
- Property không gọi billing trực tiếp trong v1.
- Sau này có thể thay bằng outbox/event `occupancy.started`.

## D9 — `isActive` admin compatibility field

- Core admin list/edit returns the raw `Apartment` entity, without `isActive`.
- The React batch-bill form filters apartments with `apartment.isActive`, so
  Property adds it to the admin shape as an intentional additive extension.
- It is derived, not stored: `VACANT` and `null` are `false`; `RENT` and
  `OCCUPIED` are `true`. Unknown status strings are currently also `true`.
- The public `ApartmentListItem` shape is unchanged; only `/api/admin/apartment-list`
  and `/api/admin/apartment-list/edit-apartment/{id}` expose it.

## D10 — Generic 500 body instead of raw SQL errors

- Core returns `Runtime Exception occurred: <exception message>` and can leak
  SQL/Hibernate details to clients.
- Property keeps the core text prefix for public/admin 500s but returns
  `Runtime Exception occurred: internal server error` for unexpected
  repository/database failures. Details stay in the structured error log.
- Controlled core-parity cases keep their specific body, for example
  `Runtime Exception occurred: null` for a nil status/type on the public list.

## D11 — Resident-name PII requires admin

- Core allowed any authenticated user to call `/api/apartments/list` and
  `/api/apartments/filter`, and both include `residentName` (resident full
  names).
- Property requires `ROLE_ADMIN` for those two endpoints. All current frontend
  callers are admin pages. `GET /api/apartments/floors` carries no resident PII
  and remains available to every authenticated user.
- This is a deliberate privacy deviation from the core; the BFF apartment
  detail endpoint has a corresponding owner-only check.

## D12 — Per-resident serialization of occupancy writes

- `Assign`, `Remove` and `SyncResidentApartments` acquire
  `pg_advisory_xact_lock(hashtextextended('occupancy-resident:' || resident_id, 0))`
  as the first statement of their transaction.
- This serializes occupancy mutations for the same resident before the current
  ACTIVE set is read, preventing concurrent full-set syncs from applying stale
  snapshots. Apartment rows are still locked in `id` order afterwards to keep
  status transitions and multi-resident assignments safe.
- The advisory lock is transaction-scoped: PostgreSQL releases it automatically
  on commit/rollback. The hash key is stable for a given server version; the
  textual namespace avoids collisions with unrelated advisory-lock users.
