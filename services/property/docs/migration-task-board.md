# Property service — migration task board

Cập nhật: 2026-12-04

## Trạng thái

| ID | Task | Agent | Depends | Status |
|---|---|---|---|---|
| T0 | Toolchain Go + golangci-lint | user | — | done |
| T1 | Contract extraction từ core | general | — | done |
| T2 | Go foundation | general | T1 (partial) | done |
| T3 | Apartment domain + read APIs | general | T2 | done |
| T4 | Admin CRUD + residents-by-apartment | general | T2, T3 | done |
| T5 | Occupancy + internal API + projection | general | T2, T3 | done |
| T6 | Contract parity + integration tests | general | T3, T4, T5 | done |
| T7 | Core adapter + dual-write | general | T6 | done (T7a client; T7b refactor pending) |
| T8 | Backfill/reconcile tool | general | T2, T5 | done |

## File ownership

| Path | Owner |
|---|---|
| `api/**`, `docs/property-behavior.md`, `contract/golden/**`, `contract/seed.sql` | T1 |
| `go.mod`, `go.sum`, `cmd/api/**`, `internal/config/**`, `internal/platform/**`, `internal/http/router.go`, `internal/http/middleware/**`, `migrations/000001_*`, `Makefile` | T2 |
| `internal/domain/apartment/**`, `internal/repository/apartment/**`, `internal/http/handler/apartment_read*`, `internal/http/routes_apartment.go` | T3 |
| `internal/http/handler/admin_apartment*`, `internal/http/routes_admin.go` | T4 |
| `internal/domain/occupancy/**`, `internal/domain/resident/**`, `internal/repository/occupancy/**`, `internal/http/handler/internal_*`, `internal/http/routes_internal.go` | T5 |
| `contract/contract_test.go`, `contract/testdata/**` | T6 |
| `services/core/**` property client + flags | T7 |
| `cmd/backfill/**`, `scripts/**` | T8 |

## Quy tắc

- Một path chỉ một owner tại một thời điểm.
- Không sửa `go.mod`, `router.go`, migration `000001` nếu không được giao.
- Cần dependency/schema mới → báo T2.
- Router integration do T2/T6 làm sau khi T3/T4/T5 xong.
- Public API giữ nguyên path/JSON của core.
- Internal API dưới `/internal/v1/**`, yêu cầu `X-Internal-Token`.

## Ghi chú

- Core Java là behavior reference; property không ghi `residents` gốc.
- `resident_projection` là read model.
- Property không tạo bill; trả `firstOccupancy` cho orchestrator.
