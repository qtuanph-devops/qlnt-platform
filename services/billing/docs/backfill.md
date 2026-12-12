# Backfill & reconcile — core → billing

Tool một lần (one-shot job) copy `bills` và singleton `apartment_fee_units`
(id=1) từ core DB (`bluemoon_db`) sang billing DB (`qlnt_billing`) rồi
reconcile kết quả. Đây là migration job, không phải API runtime: billing
service vẫn không đọc DB của service khác.

## Thành phần

| File | Vai trò |
|---|---|
| `cmd/backfill/main.go` | CLI: đọc env, kết nối DB, in report, exit code |
| `internal/backfill/config.go` | Parse `CORE_DATABASE_URL`, target URL, `DRY_RUN`, `BATCH_SIZE` |
| `internal/backfill/source.go` | Kiểm tra schema core + đọc bills/fee unit/apartment IDs |
| `internal/backfill/target.go` | Đọc billing, upsert theo batch, set sequence, query reconcile |
| `internal/backfill/plan.go` | Diff/plan thuần, conflict reference, normalize amount/date |
| `internal/backfill/runner.go` | Orchestration, report, reconcile |
| `internal/backfill/report.go` | Report text/JSON |
| `internal/backfill/backfill_test.go` | Unit test plan/idempotency/conflict/report |
| `scripts/backfill.sql` | Preflight READ-ONLY trên core DB |
| `scripts/reconcile.sql` | Reconcile READ-ONLY trên billing DB |

## Điều kiện trước khi chạy

1. Billing migrations đã chạy:
   ```bash
   cd services/billing
   make migrate-up DATABASE_URL="$BILLING_DATABASE_URL"
   ```
2. Core schema có đủ bảng/cột tối thiểu. Tool chỉ query các cột cần copy và
   fail sớm với danh sách `table.column` thiếu; không tự sửa schema.
   - `bills(id, apartment_number, bill_type, amount, due_date, description,
     status, created_at, qr_code_url, transaction_id, last_check_time,
     payment_error, payment_reference_code, invoice_id)`
   - `apartment_fee_units(id, apartment_price_per_m2, service_fee_per_m2,
     motorbike_parking_fee_by_month, motorbike_parking_fee_by_hour,
     car_parking_fee_by_month, car_parking_fee_by_hour, water_fee_per_m3,
     electricity_fee_per_kwh)`
   - `apartments(apartment_number, id)` là optional: chỉ dùng để resolve
     `bills.apartment_id` cho row mới.
3. Nên chạy preflight trên core:
   ```bash
   psql "$CORE_DATABASE_URL" -v ON_ERROR_STOP=1 -f scripts/backfill.sql
   ```
4. Chạy trong cửa sổ cutover hoặc lúc core ít ghi. Tool không theo dõi thay đổi
   tăng dần; chạy lại ngay trước cutover để bắt kịp dữ liệu mới.
5. Khuyến nghị snapshot billing DB trước lần apply đầu tiên. Tool không xóa dữ
   liệu nhưng upsert sẽ ghi đè các cột được copy của row trùng ID.

## Cấu hình

| Biến | Bắt buộc | Mặc định | Ghi chú |
|---|---:|---|---|
| `CORE_DATABASE_URL` | Có | — | PostgreSQL URL của `bluemoon_db` |
| `BILLING_DATABASE_URL` | Có | — | PostgreSQL URL của billing DB (`qlnt_billing`) |
| `PROPERTY_DATABASE_URL` | Không | — | Property DB (`qlnt_property`) cho check orphan; **không phải** target billing |
| `PROPERTY_SERVICE_DATABASE_URL` | Không | — | Alias tường minh cho property DB, ưu tiên hơn `PROPERTY_DATABASE_URL` |
| `DRY_RUN` | Không | `true` | `true` = chỉ đọc, không ghi row/sequence; phải set `false` để apply |
| `BATCH_SIZE` | Không | `500` | Số bill mỗi transaction ghi; cho phép `1`–`10000` |

`BILLING_DATABASE_URL` là target duy nhất; tool không fallback sang
`PROPERTY_DATABASE_URL`. Nếu không cấu hình property DB, check orphan bị **skip**
và report ghi `orphan_bills` là INFO. Để check đầy đủ khi cả hai DB tồn tại:

```bash
export BILLING_DATABASE_URL='postgres://postgres:postgres@127.0.0.1:15432/qlnt_billing?sslmode=disable'
export PROPERTY_DATABASE_URL='postgres://postgres:postgres@127.0.0.1:15432/qlnt_property?sslmode=disable'
```

CLI flag duy nhất: `-format text|json` (mặc định `text`). Log đi ra `stderr`
(JSON), report đi ra `stdout`; `-format json` an toàn để pipe.

Ví dụ PowerShell:

```powershell
$env:CORE_DATABASE_URL = 'postgres://postgres:postgres@127.0.0.1:15432/bluemoon_db?sslmode=disable'
$env:BILLING_DATABASE_URL = 'postgres://postgres:postgres@127.0.0.1:15432/qlnt_billing?sslmode=disable'
$env:PROPERTY_DATABASE_URL = 'postgres://postgres:postgres@127.0.0.1:15432/qlnt_property?sslmode=disable'
$env:DRY_RUN = 'true'
go run ./cmd/backfill -format text
```

## Quy trình chạy

```bash
cd services/billing

# 1. Preflight core (read-only)
psql "$CORE_DATABASE_URL" -v ON_ERROR_STOP=1 -f scripts/backfill.sql

# 2. Dry run: đọc, tính diff, in report; không ghi gì (DRY_RUN mặc định true)
go run ./cmd/backfill -format json > /tmp/billing-backfill-dry-run.json

# 3. Apply
DRY_RUN=false go run ./cmd/backfill -format text

# 4. Reconcile độc lập trên billing DB
psql "$BILLING_DATABASE_URL" -v ON_ERROR_STOP=1 -f scripts/reconcile.sql

# 5. Kiểm tra idempotency: lần 2 phải không còn insert/update
DRY_RUN=true go run ./cmd/backfill -format text
```

Lần chạy thứ hai (sau apply) được kỳ vọng:

- `bills: would_insert=0 would_update=0`
- `fee_unit: would_insert=0 would_update=0`
- `reconciliation: PASS`

Nếu vẫn còn `would_update`, kiểm tra amount rounding, timestamp timezone hoặc
dữ liệu core đổi giữa hai lần chạy. Nếu còn `would_insert`, có bill mới phát
sinh trong core.

## Thuật toán

### 1. `bills`

- Đọc `id, apartment_number, bill_type, amount, due_date, description, status,
  created_at, qr_code_url, transaction_id, last_check_time, payment_error,
  payment_reference_code, invoice_id` theo `id`.
- Core dùng `amount double precision`; tool đọc dạng text, parse `decimal` và
  round 2 chữ số để khớp `NUMERIC(14,2)`. Giá trị vượt
  `999999999999.99` bị coi là lỗi fatal thay vì ghi tràn cột.
- `created_at`/`last_check_time` là `TIMESTAMP WITHOUT TIME ZONE` ở core. Tool
  đổi sang `timestamptz` bằng `AT TIME ZONE 'UTC'`, giữ đúng wall-clock mà các
  row parity hiện có trong `qlnt_billing` đang dùng. `created_at` NULL được
  thay bằng Unix epoch (deterministic) và report warning.
- Upsert theo `id`. Khác biệt dữ liệu cùng ID là update và được đếm; không
  phải conflict.
- `apartment_id`: core bills không có cột này. Tool resolve
  `apartment_number → apartments.id` từ `core.apartments` nếu bảng tồn tại và
  chỉ dùng cho row insert. Với row update, giá trị `apartment_id` đang có
  trong target được giữ (`COALESCE(bills.apartment_id, EXCLUDED.apartment_id)`).
  Không resolve được thì để NULL.
- String rỗng của `payment_reference_code` được chuẩn hóa thành NULL để tránh
  duplicate vô nghĩa. Các cột text khác copy nguyên.
- `version` tăng thêm 1 khi update dữ liệu; insert dùng default `0`.
- Không copy `payments`, `outbox_events`, `billing_requests`: đây là dữ liệu
  runtime của billing, không có nguồn tương ứng ở core.

### 2. Conflict `payment_reference_code`

- Tool build index reference code → target bill IDs.
- Nếu core bill có reference code đã thuộc một target bill **khác ID**, row đó
  bị **skip**, ghi vào `paymentReferenceConflicts` và warning. Tool không xóa,
  không sửa row đang sở hữu code, không tạo duplicate.
- Nếu target có cùng ID và cùng code thì không phải conflict; so sánh dữ liệu
  bình thường.
- Nếu **core** có nhiều bill dùng cùng một code, tool copy đủ các row (không
  âm thầm bỏ dữ liệu), báo `coreDuplicateReferences` + warning. Sau apply,
  check `duplicate_payment_reference_code` sẽ FAIL cho đến khi sửa core.

### 3. `apartment_fee_units`

- Chỉ copy row `id=1` nếu core có.
- Core không có row → không ghi gì; default do migration seed trong target được
  giữ nguyên.
- Có row và target chưa có → insert. Đã có và khác → update toàn bộ 8 cột +
  `updated_at=now()`. Giống hệt → unchanged.
- `apartment_fee_units` không có sequence.

### 4. Sequence

- `bills.id` là `BIGSERIAL`; tool set `bills_id_seq` về `max(id)` với
  `is_called=true`, nên ID kế tiếp là `max(id)+1`.
- Bảng rỗng: `setval(seq, 1, false)` → next = 1.
- Dry-run chỉ in `nextValue`, không gọi `setval`.
- Nếu không tìm thấy sequence: report `skipped=true` + warning.

### 5. Report & reconcile

Report gồm:

- Counts core vs billing (`before`/`after`) cho bills, fee units.
- Totals: số bill, `sum(amount)`, count + amount theo status, fee unit.
- Plan/write stats: `wouldInsert`, `wouldUpdate`, `unchanged`, `skipped`,
  `inserted`, `updated`.
- Sequence update.
- Conflict reference, duplicate reference ở core, orphan bills (tối đa 200
  item mỗi loại; count vẫn đầy đủ).
- Warnings.
- Reconcile checks.

Exit code:

| Code | Ý nghĩa |
|---:|---|
| 0 | Thành công, reconcile PASS |
| 1 | Lỗi fatal (config, kết nối, schema thiếu, SQL/write error, amount overflow) |
| 2 | Chạy xong nhưng reconcile FAIL |

Dry-run không ghi DB nhưng vẫn reconcile trên **trạng thái sau plan** cho các
check missing/mismatch, nên một dry-run sạch trên target rỗng vẫn có thể PASS;
các query structural (sequence, duplicate, fee unit) phản ánh DB thật.

## Reconcile checks

Các check `FAIL` làm exit code = 2:

| Check | Ý nghĩa |
|---|---|
| `bills_missing_in_target` | Core bill ID không có trong target sau plan |
| `bills_content_mismatch` | Row target vẫn khác core sau plan (thường do conflict bị skip) |
| `payment_reference_conflicts` | Row bị skip vì code thuộc target ID khác |
| `duplicate_payment_reference_code` | Target có code dùng cho nhiều bill |
| `bills_id_sequence_next` | Next ID không lớn hơn `max(id)`, hoặc không thấy sequence |
| `fee_unit_id_1_present` | Thiếu singleton `apartment_fee_units id=1` |

Check `WARN` (không làm fail, cần biết):

- `core_duplicate_references` — core đã có duplicate reference code.
- `orphan_bills` — `apartment_number` không tồn tại trong property DB. Check
  này chỉ chạy khi cấu hình property DB; nếu không, nó là INFO "skipped".
- `bills_negative_amount` (script SQL) — amount âm, thường là lỗi nhập liệu.

Check `INFO`: `bills_total`, `bills_sum_amount`, `bills_status_<STATUS>`,
`fee_units_total`, `bills_not_in_core` (row billing tạo sau cutover, được giữ).

`scripts/reconcile.sql` chạy độc lập trên billing DB và in dòng cuối
`SUMMARY|<failed>|...|FAIL|OK`; có thể dùng cho CI gate.

## Idempotency & an toàn dữ liệu

- Upsert theo ID; không `DELETE`, `TRUNCATE`, `DROP`.
- Không đổi row billing không có trong core; row đó chỉ được đếm INFO
  (`bills_not_in_core`).
- Không xóa row đang sở hữu `payment_reference_code` khi core có conflict.
- Ghi theo batch transaction (`BATCH_SIZE`); lỗi giữa chừng có thể để lại các
  batch trước đã commit — chạy lại an toàn.
- Dry-run không ghi row, không set sequence, không tạo temp table.
- Amount được round 2 chữ số ngay từ plan nên lần chạy lại không sinh update
  giả do precision.

## Giới hạn / khác biệt có chủ đích

- Không copy `payments`, `outbox_events`, `billing_requests`,
  `apartment_fee_units` ngoài id=1.
- Không copy JPA `@Version`; `version` của billing chỉ tăng khi tool update row.
- Không tự sửa dữ liệu core. Conflict/duplicate/orphan phải xử lý ở nguồn rồi
  chạy lại.
- Core `created_at` NULL không có nguồn thay thế; tool dùng Unix epoch và cảnh
  báo. Nếu nghiệp vụ cần thời điểm thật, bổ sung dữ liệu trước cutover.
- Không đồng bộ thay đổi tăng dần (CDC/trigger). Đây là job snapshot; chạy lại
  sát cutover.
- `scripts/reconcile.sql` giả định sequence tên `bills_id_seq` (chuẩn của
  `BIGSERIAL`). Go tool dùng `pg_get_serial_sequence` nên vẫn đúng nếu sequence
  bị đổi tên; script SQL chỉ nên dùng cho schema chuẩn.
- Bộ nhớ: tool load toàn bộ bills + fee unit vào RAM để diff chính xác và build
  index reference. Với hàng trăm nghìn bill vẫn ổn; nếu lớn hơn nhiều, cần
  phiên bản streaming/keyset và unique index trên reference code.
- Check orphan cần property DB. Nếu chỉ có một URL, check bị skip và report ghi
  rõ INFO thay vì PASS giả.

## Troubleshooting

| Triệu chứng | Xử lý |
|---|---|
| `core ... schema is missing required tables/columns` | Core cũ thiếu bảng/cột; đối chiếu DDL JPA (`ddl-auto=update`) hoặc nâng cấp core trước |
| `amount ... does not fit NUMERIC(14,2)` | Sửa amount core hoặc mở rộng cột target có chủ đích; tool không ghi tràn |
| `payment_reference_conflicts` | Xem report; quyết định code thuộc bill nào, sửa core/target bằng tay rồi chạy lại |
| `duplicate_payment_reference_code` | Sửa duplicate ở core (hoặc target nếu row phát sinh sau cutover) rồi chạy lại |
| `bills_id_sequence_next` | Chạy apply (không dry-run) để set sequence; nếu vẫn fail, kiểm tra `pg_get_serial_sequence('bills','id')` |
| `orphan_bills` | Kiểm tra typo `apartment_number`; đồng bộ apartment từ property trước khi cutover |
| Dry-run exit 2 | Đọc danh sách FAIL; thường là sequence chưa được set hoặc target đang có duplicate từ trước |
| `BATCH_SIZE must be between...` | Dùng 1–10000; production nên 500–1000 |
| `missing required environment variables` | Set `CORE_DATABASE_URL` và `BILLING_DATABASE_URL` |
| Muốn CI đọc exit code 2 nhưng `go run` trả 1 | `go run` in "exit status 2" rồi trả 1 cho shell. Build binary (`go build -o bin/backfill ./cmd/backfill`) và chạy binary khi cần exit code chính xác |

## Test

```bash
cd services/billing
go build ./...
go test ./...
go vet ./...
gofmt -l .
```

Unit test không cần DB: bao phủ env naming (BILLING target bắt buộc, PROPERTY chỉ
cho orphan), insert/update/unchanged, idempotency, amount rounding/overflow,
conflict reference (skip + không xóa row), duplicate core reference, fee unit,
timezone/date equality và report JSON/text.

Integration test thủ công (PostgreSQL container):

```bash
# DB test riêng, không đụng qlnt_billing
createdb -h 127.0.0.1 -p 15432 -U postgres qlnt_billing_bf_test
migrate -path migrations -database "$TEST_DATABASE_URL" up

CORE_DATABASE_URL=... BILLING_DATABASE_URL="$TEST_DATABASE_URL" PROPERTY_DATABASE_URL=... DRY_RUN=true go run ./cmd/backfill -format json
CORE_DATABASE_URL=... BILLING_DATABASE_URL="$TEST_DATABASE_URL" PROPERTY_DATABASE_URL=... DRY_RUN=false go run ./cmd/backfill -format text
CORE_DATABASE_URL=... BILLING_DATABASE_URL="$TEST_DATABASE_URL" PROPERTY_DATABASE_URL=... DRY_RUN=true go run ./cmd/backfill -format text

psql "$TEST_DATABASE_URL" -v ON_ERROR_STOP=1 -f scripts/reconcile.sql
```
