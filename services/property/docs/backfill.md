# Backfill & reconcile — core → property

Tool một lần (one-shot job) copy dữ liệu `apartments` / `resident_projection` /
`apartment_occupancies` từ core DB (`bluemoon_db`) sang property DB
(`qlnt_property`) và reconcile kết quả. Đây là migration job, không phải API
runtime: property service vẫn không đọc DB của service khác.

## Thành phần

| File | Vai trò |
|---|---|
| `cmd/backfill/main.go` | CLI: đọc env, kết nối hai DB, in report, exit code |
| `internal/backfill/config.go` | Parse `CORE_DATABASE_URL`, `PROPERTY_DATABASE_URL`, `DRY_RUN`, `BATCH_SIZE` |
| `internal/backfill/source.go` | Kiểm tra schema core + đọc dữ liệu core |
| `internal/backfill/target.go` | Đọc property, upsert theo batch, set sequence, structural checks |
| `internal/backfill/merge.go` | Union/dedupe membership thuần (không DB) + conflict detection |
| `internal/backfill/plan.go` | Diff/plan thuần (apartments, residents, occupancies) |
| `internal/backfill/runner.go` | Orchestration, report, reconcile |
| `internal/backfill/report.go` | Report text/JSON |
| `internal/backfill/backfill_test.go` | Unit test merge/dedupe/plan |
| `scripts/backfill.sql` | Preflight READ-ONLY trên core DB |
| `scripts/reconcile.sql` | Reconcile READ-ONLY trên property DB |

## Điều kiện trước khi chạy

1. Property migrations đã chạy:
   ```bash
   cd services/property
   make migrate-up DATABASE_URL="$PROPERTY_DATABASE_URL"
   ```
2. Core schema có đủ bảng/cột tối thiểu. Tool chỉ query các cột cần copy và
   fail sớm với danh sách `table.column` thiếu; không tự sửa schema.
   - `apartments(id, apartment_number, room_number, floor, area, status, type)`
   - `residents(id, full_name, email, phone, age, gender, role, status)`
   - `apartment_residents(apartment_id, resident_id)`
   - `resident_apartment_numbers(resident_id, apartment_number)`
3. Nên chạy preflight trên core:
   ```bash
   psql "$CORE_DATABASE_URL" -v ON_ERROR_STOP=1 -f scripts/backfill.sql
   ```
4. Chạy trong cửa sổ cutover hoặc lúc core ít ghi. Tool không theo dõi thay đổi
   tăng dần; chạy lại ngay trước cutover để bắt kịp dữ liệu mới.
5. Khuyến nghị snapshot property DB trước lần apply đầu tiên. Tool không xóa
   dữ liệu nhưng upsert sẽ ghi đè các cột được copy của row trùng ID.

## Cấu hình

| Biến | Bắt buộc | Mặc định | Ghi chú |
|---|---:|---|---|
| `CORE_DATABASE_URL` | Có | — | PostgreSQL URL của `bluemoon_db` |
| `PROPERTY_DATABASE_URL` | Có | — | PostgreSQL URL của `qlnt_property` |
| `DRY_RUN` | Không | `false` | `true` = chỉ đọc, không ghi row/sequence |
| `BATCH_SIZE` | Không | `500` | Số row mỗi transaction ghi; cho phép `500`–`1000` |

CLI flag duy nhất: `-format text|json` (mặc định `text`). Log đi ra `stderr`
(JSON), report đi ra `stdout`; `-format json` an toàn để pipe.

Ví dụ PowerShell:

```powershell
$env:CORE_DATABASE_URL = 'postgres://postgres:postgres@localhost:5432/bluemoon_db?sslmode=disable'
$env:PROPERTY_DATABASE_URL = 'postgres://postgres:postgres@localhost:5432/qlnt_property?sslmode=disable'
go run ./cmd/backfill -format text
```

## Quy trình chạy

```bash
cd services/property

# 1. Preflight core (read-only)
psql "$CORE_DATABASE_URL" -v ON_ERROR_STOP=1 -f scripts/backfill.sql

# 2. Dry run: đọc, tính diff, in report; không ghi gì
DRY_RUN=true go run ./cmd/backfill -format json > /tmp/backfill-dry-run.json

# 3. Apply
go run ./cmd/backfill -format text

# 4. Reconcile độc lập trên property DB
psql "$PROPERTY_DATABASE_URL" -v ON_ERROR_STOP=1 -f scripts/reconcile.sql

# 5. Kiểm tra idempotency: lần 2 phải không còn insert/update
DRY_RUN=true go run ./cmd/backfill -format text
```

Lần chạy thứ hai (sau apply) được kỳ vọng:

- `apartments: would_insert=0 would_update=0`
- `residents: would_insert=0 would_update=0`
- `occupancies: would_insert=0`
- `reconciliation: PASS`

Nếu vẫn còn `would_update`, kiểm tra khác biệt do round area hoặc dữ liệu core
đổi giữa hai lần chạy. Nếu còn `would_insert`, có row mới phát sinh trong core.

## Thuật toán

### 1. `apartments`

- Đọc `id, apartment_number, room_number, floor, area, status, type` theo `id`.
- Upsert theo `id`; **không** copy `bill_ids`, `resident_ids` (property sở hữu
  occupancy, billing sở hữu bill).
- `area` được round 2 chữ số thập phân để khớp `NUMERIC(10,2)` và tránh update
  lặp vô hạn.
- Nếu `apartment_number` đã thuộc về một property row khác ID (property có thể
  đã tạo row sau cutover), row đó bị **skip** và ghi vào
  `apartmentNumberConflicts`; tool không đổi number, không xóa row. Reconcile
  sẽ `FAIL` cho đến khi operator xử lý tay.
- Không đụng `version`; `created_at`/`updated_at` dùng default/`now()`.

### 2. `residents` → `resident_projection`

- Đọc `id, full_name, email, phone, age, gender, role, status`.
- Upsert theo `resident_id` (PK của projection). Không có unique conflict khác.
- Không đọc bảng `users`: auth/login thuộc identity/core; role của resident lấy
  từ `residents.role`.

### 3. Membership union

Hai nguồn legacy:

- `apartment_residents(apartment_id, resident_id)`
- `resident_apartment_numbers(resident_id, apartment_number)`, join
  `apartments` để đổi number → ID.

Xử lý:

- Dedupe từng nguồn (bảng legacy không có PK; JPA dùng `Set` nhưng DB có thể có
  row trùng).
- Union hai nguồn, dedupe theo cặp `(apartment_id, resident_id)`.
- Insert `apartment_occupancies` với `status='ACTIVE'`,
  `start_date=CURRENT_DATE`, `ON CONFLICT DO NOTHING` (partial unique index
  `uq_occupancy_active`).
- Nếu hai nguồn cho resident khác tập apartment (chỉ tính resident tồn tại
  trong `core.residents`) → log `MergeConflict` và vẫn union (không mất dữ
  liệu). Operator nên đối chiếu core. Membership của resident không tồn tại
  được báo ở `orphanMemberships` thay vì conflict.
- `resident_apartment_numbers` trỏ tới number không tồn tại → report
  `unknownApartmentNumbers`, không insert.
- `apartment_residents` trỏ apartment/resident không tồn tại → report
  `orphanMemberships`.
- Membership của resident không có trong `residents` vẫn được insert (giữ dữ
  liệu); report `unknownResidentIds`. Khi identity sync projection sau, D1 cho
  phép API bỏ qua resident thiếu projection.

### 4. Sequence

- `apartments.id` và `apartment_occupancies.id`: set sequence về `max(id)` với
  `is_called=true`, nên giá trị kế tiếp là `max(id)+1`.
- Nếu bảng rỗng: `setval(seq, 1, false)` → next = 1.
- Dry-run chỉ in `nextValue`, không gọi `setval`.
- Nếu không tìm thấy sequence: report `skipped=true` + warning.

### 5. Report & reconcile

Report gồm:

- Counts core vs property (`before`/`after`) cho apartments, residents,
  active occupancies.
- Plan/write stats: `wouldInsert`, `wouldUpdate`, `unchanged`, `skipped`,
  `inserted`, `updated`.
- Merge stats + danh sách conflict/unknown/orphan (tối đa 200 item mỗi loại;
  count vẫn đầy đủ).
- Sequence updates.
- Warnings.
- Reconcile checks.

Exit code:

| Code | Ý nghĩa |
|---:|---|
| 0 | Thành công, reconcile PASS |
| 1 | Lỗi fatal (config, kết nối, schema thiếu, SQL/write error) |
| 2 | Chạy xong nhưng reconcile FAIL |

## Reconcile checks

Các check `FAIL` làm exit code = 2:

| Check | Ý nghĩa |
|---|---|
| `apartments_missing_in_property` | Core apartment ID không có trong property sau chạy |
| `resident_projections_missing` | Core resident ID không có projection |
| `occupancies_missing_for_core_memberships` | Membership core không có ACTIVE occupancy tương ứng |
| `apartment_number_conflicts` | Row bị skip vì number thuộc property ID khác |
| `duplicate_apartment_numbers` | Property có number trùng |
| `orphan_occupancies` | Occupancy trỏ apartment không tồn tại |
| `duplicate_active_occupancies` | Cặp `(apartment_id, resident_id)` ACTIVE trùng |

Check `WARN` (không làm fail, cần biết):

- `active_occupancies_without_projection` — D1 cho phép projection chậm.
- `status_without_active_occupancy` — apartment `RENT`/`OCCUPIED` nhưng không có
  occupancy ACTIVE (tool copy nguyên status từ core, không tự transition).
- `id_sequences_behind` — sequence thấp hơn `max(id)` (tool đã sync khi apply;
  warning thường gặp trong dry-run).
- `unknown_apartment_numbers`, `orphan_memberships`, `unknown_resident_ids` —
  dữ liệu legacy không nhất quán.

Check `INFO`: các count tổng và projection không gắn occupancy.

`scripts/reconcile.sql` chạy độc lập trên property DB và in dòng cuối
`SUMMARY|<failed>|...|FAIL|OK`; có thể dùng cho CI gate.

## Idempotency & an toàn dữ liệu

- Upsert theo ID; insert occupancy `ON CONFLICT DO NOTHING`.
- Không `DELETE`, `TRUNCATE`, `DROP`; không đổi row property không có trong core.
- Property row tạo sau cutover được giữ nguyên; nếu trùng `apartment_number` với
  core row khác ID thì bị skip và báo conflict.
- Không kết thúc occupancy cũ, không đổi status apartment.
- Ghi theo batch transaction (`BATCH_SIZE`); lỗi giữa chừng có thể để lại các
  batch trước đã commit — chạy lại an toàn.
- Dry-run không ghi row, không set sequence, không tạo temp table.

## Giới hạn / khác biệt có chủ đích

- Không copy `apartment_bills` / `bill_ids`; billing thuộc service khác.
- Không copy `users` / password; identity sở hữu auth.
- Không có `start_date` gốc trong core; occupancy backfill dùng `CURRENT_DATE`.
  Nếu billing cần ngày bắt đầu thật, phải bổ sung nguồn dữ liệu trước cutover.
- Không tự sửa dữ liệu core. Conflict/unknown/orphan phải xử lý ở nguồn rồi
  chạy lại.
- Không đồng bộ thay đổi tăng dần (CDC/trigger). Đây là job snapshot; chạy lại
  sát cutover.
- `scripts/backfill.sql` kiểm tra sequence theo tên BIGSERIAL mặc định; Go tool
  dùng `pg_get_serial_sequence` nên chính xác hơn nếu sequence bị đổi tên.
- Bộ nhớ: tool load toàn bộ apartments/residents/membership vào RAM để diff và
  union chính xác. Với dữ liệu hàng trăm nghìn row vẫn ổn; nếu lớn hơn nhiều,
  cần phiên bản streaming/keyset.

## Troubleshooting

| Triệu chứng | Xử lý |
|---|---|
| `core ... schema is missing required tables/columns` | Core cũ thiếu bảng/cột; đối chiếu DDL JPA (`ddl-auto=update`) hoặc nâng cấp core trước |
| `duplicate apartment_number ... in core apartments` | Core vi phạm unique; sửa dữ liệu core, không tự ý đổi ID |
| Reconcile `apartment_number_conflicts` | Xem report; quyết định row nào canonical, đổi number ở property/core bằng tay rồi chạy lại |
| `occupancies_missing_for_core_memberships` | Thường đi kèm apartment conflict hoặc write lỗi; xem log lỗi SQL phía trên |
| Exit 2 nhưng counts khớp | Đọc danh sách `FAIL` trong report; `scripts/reconcile.sql` cho góc nhìn property-only |
| `BATCH_SIZE must be between...` | Dùng 500–1000 |

## Test

```bash
cd services/property
go test ./internal/backfill/...
go build ./...
go vet ./...
golangci-lint run --timeout 5m
```

Unit test không cần DB: bao phủ union/dedupe, conflict hai nguồn, unknown
number, orphan, plan insert/update/unchanged, idempotency và round area.
