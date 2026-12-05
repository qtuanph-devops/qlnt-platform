# Billing contract fixtures

## Seed

- `seed-core.sql` chạy trên `bluemoon_db` (core Java).
- `seed-billing.sql` chạy trên `qlnt_billing` sau migration.

Cả hai seed 6 bill giống nhau:

| ID | Apartment | Type | Amount | Status |
|---|---|---|---|---|
| 1 | A0001 | FIXED_COST | 1,500,000 | UNPAID |
| 2 | A0001 | FIXED_COST | 300,000 | UNPAID |
| 3 | A0002 | SERVICE_COST | 75,000 | PAID |
| 4 | A0003 | ELECTRICITY | 123,456.5 | UNPAID |
| 5 | A0004 | WATER | 45,000 | UNPAID |
| 6 | A0005 | CONTRIBUTION | 200,000 | UNPAID |

## Runtime capture

| Ngày | Core | Kết quả | REA Evidence |
|---|---|---|---|
| 2026-12-05 | `79ef536` | Core baseline 24 request | `ev_1052ffedc7f33fc8c45b5f27fdc5548b8152f67bac00e8f40d09919dfae0089c` |
| 2026-12-05 | `79ef536` | Core vs Billing parity 26 request, `parity=true` | `ev_78132bd386f826994ef5f52efb0fdf52fce89ba558a1def778370fde0cb24f48` |

Parity scenario bao gồm read + write + confirm + delete. Hai deviation có chủ
đích:

- `mark-paid` missing: core 500 text, Billing 404 JSON.
- no-token: core 403 empty, Billing 401 JSON.

## Chạy contract test read-only

```powershell
$env:CORE_BASE_URL="http://127.0.0.1:19090"
$env:BILLING_BASE_URL="http://127.0.0.1:18080"
$env:CONTRACT_ADMIN_TOKEN="<jwt ROLE_ADMIN>"
$env:CONTRACT_USER_TOKEN="<jwt ROLE_USER>"
go test ./contract -v
```

Test skip nếu thiếu token. Test không mutate dữ liệu. Hiện có 16 case
(read-only + delete/confirm missing) và một case deviation no-token.

## Chạy parity đầy đủ

1. Seed lại cả hai DB:
   ```powershell
   docker cp contract/seed-core.sql qlnt-property-test:/tmp/seed-core.sql
   docker cp contract/seed-billing.sql qlnt-property-test:/tmp/seed-billing.sql
   docker exec qlnt-property-test psql -U postgres -d bluemoon_db -f /tmp/seed-core.sql
   docker exec qlnt-property-test psql -U postgres -d qlnt_billing -f /tmp/seed-billing.sql
   ```
2. Chạy core, billing, property theo docs/verification.md.
3. Chạy REA browser scenario core vs billing.
4. Cập nhật evidence ID vào `docs/verification.md`.

Lưu ý: parity scenario tạo bill id 7 và xóa nó, sau đó mark-paid bill id 2.
Seed lại trước mỗi lần chạy.
