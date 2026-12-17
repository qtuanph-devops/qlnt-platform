# Billing verification

## Môi trường

- Core Java chạy tại `127.0.0.1:19090`, DB `bluemoon_db`.
- Billing Go chạy tại `127.0.0.1:18080`, DB `qlnt_billing`.
- Property Go chạy tại `127.0.0.1:18082`, DB `qlnt_property`.
- PostgreSQL 17 container `qlnt-property-test` tại `127.0.0.1:15432`.
- Seed chung: 5 apartments, 3 residents, 6 bills, 1 fee unit.

## REA evidence

### Core baseline

- Evidence: `ev_1052ffedc7f33fc8c45b5f27fdc5548b8152f67bac00e8f40d09919dfae0089c`
- 24 request, không page error.
- Xác nhận:
  - list/filter DTO rút gọn, `description` null -> `""`.
  - full Bill có `paid`, `createdAt` không timezone.
  - admin create/edit trả `text/plain;charset=UTF-8`.
  - validation trả Spring default error body.
  - confirm-payment đã paid trả 400 text tiếng Việt.
  - mark-paid missing trả 500 text.
  - no-token trả 403 body rỗng.
  - user vào admin trả 403 Spring error body.

### Core vs Billing parity

- Evidence: `ev_78132bd386f826994ef5f52efb0fdf52fce89ba558a1def778370fde0cb24f48`
- `parity: true` cho 26 request, không page error.
- Bao gồm:
  - list, filter AND/OR/floors/invalid status/OR-empty
  - detail 1/999
  - admin list/detail 1/999
  - create invalid apartment/amount/date
  - create success
  - admin detail new, edit, detail after edit
  - confirm payment, confirm again
  - admin delete
  - mark-paid success
  - public delete missing
  - user vào admin
- Deviations đúng `docs/decisions.md`:
  - `mark-paid` missing: core 500 text, Billing 404 JSON.
  - no-token: core 403 empty, Billing 401 JSON.

### Internal API idempotency

- Evidence: `ev_39da5dfd3a2cf2cb72c6c039351260630bec64ddb9dcc35bbc1fe7e4252e1dbd`
- Scenario:
  - `GET /internal/v1/fee-units` -> 200 camelCase JSON.
  - `POST /internal/v1/bills/first-occupancy` cho A0002, requestId
    `rea-internal-1` -> tạo bill 7,8,9.
  - Gọi lại cùng requestId -> cùng bill 7,8,9, `created=false`.
  - `GET /internal/v1/bills?apartmentNumber=A0002` -> 4 bill (1 seed A0002 +
    3 bill mới).
  - `POST /internal/v1/bills/7/payments/manual` requestId `rea-manual-1` ->
    bill PAID.
  - Gọi lại cùng requestId -> cùng bill, không tạo payment mới.
  - `GET /internal/v1/bills/by-reference/{code}` -> bill 7.
  - Sai `X-Internal-Token` -> 401 JSON.
- DB sau scenario:
  - `bills=9`
  - `payments=1`
  - `outbox_events=4` (3 bill.created + 1 bill.paid)
  - `billing_requests=2` (`rea-internal-1`, `rea-manual-1`)

## Go verification

```text
go build ./...                         PASS
go test -count=1 ./...                 PASS
go vet ./...                           PASS
gofmt -l .                             clean
golangci-lint run --timeout 5m         0 issues
```

`internal/backfill` có thêm test env naming (`config_test.go`) và unit test
plan/idempotency/conflict.

### PostgreSQL integration

`TEST_DATABASE_URL=postgres://postgres:postgres@127.0.0.1:15432/qlnt_billing_it?sslmode=disable`

Đã pass:

- create + reference/QR + outbox.
- list/filter/apartment filter.
- OR empty.
- get missing.
- confirm payment idempotent theo requestId; payment không tăng; outbox không
  tăng; request mới trên bill PAID -> `ErrAlreadyPaid`.
- first-occupancy tạo 3 bill đúng amount; repeat cùng requestId trả cùng IDs;
  không tạo thêm.
- delete idempotent.
- fee unit seed default.

### Contract test

```text
CONTRACT_ADMIN_TOKEN=... CONTRACT_USER_TOKEN=... go test ./contract -v
```

Pass 16 case read-only core vs Billing. Test skip nếu không có token.

## Backfill/reconcile

DB test riêng `qlnt_billing_verify` (migration `000001_init`), source `bluemoon_db`:

- Dry-run: `wouldInsert=6`, `wouldUpdate=0`, fee unit unchanged, reconcile PASS.
- Apply: `inserted=6`, `sum_amount=2243456.50`, sequence `next=7`.
- Rerun dry-run: `wouldInsert=0`, `wouldUpdate=0`, reconcile PASS.
- `scripts/reconcile.sql`: `SUMMARY|0|...|OK`.
- Conflict test: thêm target bill id=100 dùng reference của bill 1 ->
  `paymentReferenceConflicts=1`, `skipped=1`, reconcile FAIL; xóa row, rerun
  PASS.
- Không ảnh hưởng `qlnt_billing` đang dùng cho parity.

## Java core

- `BillingClient` + `HttpBillingClient` + DTOs + config bean đã thêm; chưa wire
  vào controller/service.
- `BillingClientTest`: 18 test pass.
- Full core suite `mvnw -q test` pass với PostgreSQL 17 thật, `JAVA_TOOL_OPTIONS=-Duser.timezone=UTC`.
- Config mới:
  `app.billing.base-url`, `app.billing.internal-token`,
  `app.billing.connect-timeout`, `app.billing.read-timeout`.
- `FeeUnitSnapshot` dùng `@JsonAlias` để parse cả camelCase (Billing hiện tại)
  và PascalCase (response cũ trong lúc phát triển).

## Limitations

- REA browser scenario chỉ chứng minh các request đã khai báo, không chứng minh
  mọi hành vi ngoài scenario.
- Timestamp fractional precision khác giữa Java nanos và PostgreSQL micros.
- Core `mark-paid`/no-token deviations là có chủ đích.
- Chưa chạy `go test -race` trên Windows vì thiếu cgo/gcc.
- Chưa có webhook/payment provider thật.
