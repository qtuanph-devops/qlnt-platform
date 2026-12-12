# Billing migration task board

| ID | Task | Owner | Depends | Status |
|---|---|---|---|---|
| B0 | Freeze behavior bằng REA + Property internal by-floor | main | — | done |
| B1 | Billing skeleton: Go module, config, pgx, migration, middleware, health | main | B0 | done |
| B2 | Bill read APIs + Property client + floor filter | main | B1 | done |
| B3 | Admin CRUD + validation qua Property + QR/reference | main | B2 | done |
| B4 | Payments ledger + outbox + mark-paid/confirm | main | B1 | done |
| B5 | Internal first-occupancy + internal queries | main | B4 | done |
| B6 | Contract/golden/parity tests + router smoke | main | B2–B5 | done |
| B7 | Core Java `BillingClient` (chưa wire) | subagent | B6 | done |
| B8 | Backfill/reconcile CLI + SQL + runbook | subagent | B1 | done |
| B9 | Docs/OpenAPI/verification + final verification + commit/push | main | all | in progress |

## File ownership

- Main:
  - `cmd/api`, `internal/config`, `internal/platform`, `internal/domain`,
    `internal/repository/postgres`, `internal/client/property`,
    `internal/http`, `migrations`, `api`, `contract` (trừ backfill),
    `docs` (trừ backfill).
- Backfill subagent:
  - `cmd/backfill`, `internal/backfill`, `scripts`, `docs/backfill.md`.
- Java subagent:
  - `services/core/src/main/java/com/example/demo/billingclient`,
    `services/core/src/main/java/com/example/demo/config/BillingClientConfig.java`,
    `services/core/src/test/java/com/example/demo/billingclient`,
    `services/core/src/main/resources/application.properties`.
- Property B0:
  - `services/property/internal/domain/occupancy/repository.go`,
    `service.go`, `internal/repository/occupancy/postgres.go`,
    `internal/http/handler/internal_apartment.go`, `internal/http/routes_internal.go`,
    tests, `api/internal-openapi.yaml`, `README.md`.

## Definition of Done

- [x] Public API path/JSON tương thích core (26 endpoint parity).
- [x] Auth 401/403 JSON + deviations documented.
- [x] PostgreSQL integration tests.
- [x] Payment transaction + idempotency.
- [x] First-occupancy idempotency.
- [x] Outbox events.
- [x] Contract test read-only.
- [x] `/healthz`, `/readyz`.
- [x] Backfill end-to-end + reconcile `SUMMARY|0`.
- [x] Java BillingClient + full core tests.
- [x] Final verification + commit/push.
