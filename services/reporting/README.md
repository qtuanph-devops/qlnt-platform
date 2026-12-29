# reporting — Reporting & Export Service

Stateless read-only reporting and XLSX export microservice for QuanLyPhongTro (Go 1.25 / Gin). It owns no database; it aggregates data via internal APIs from `identity`, `property`, and `billing`.

- Module: `github.com/qtuanph-devops/qlnt-platform/services/reporting`
- Default port: `8083`

## Configuration

| Variable | Required | Default | Purpose |
|---|---:|---|---|
| `PORT` | no | `8083` | HTTP listen port |
| `APP_JWT_SECRET` | yes | — | Base64 HS256 key, >= 32 decoded bytes |
| `APP_CORS_ALLOWED_ORIGINS` | no | `http://localhost:3000` | Comma-separated allowed origins |
| `IDENTITY_BASE_URL` | yes | — | Example: `http://identity:8082` |
| `IDENTITY_INTERNAL_TOKEN` | yes | — | `X-Internal-Token` for Identity |
| `PROPERTY_BASE_URL` | yes | — | Example: `http://property:8080` |
| `PROPERTY_INTERNAL_TOKEN` | yes | — | `X-Internal-Token` for Property |
| `BILLING_BASE_URL` | yes | — | Example: `http://billing:8081` |
| `BILLING_INTERNAL_TOKEN` | yes | — | `X-Internal-Token` for Billing |
| `REPORTING_REQUEST_TIMEOUT_SECONDS` | no | `15` | Per-downstream-call timeout (1..120) |
| `LOG_LEVEL` | no | `info` | `debug`, `info`, `warn`, `error` |

## Endpoints

All `/api/**` endpoints require `Authorization: Bearer <JWT>` with role `ROLE_ADMIN`.

| Method | Path | Purpose |
|---|---|---|
| GET | `/api/reports/revenue` | Revenue & bill breakdown (`?from=YYYY-MM-DD&to=YYYY-MM-DD&groupBy=month\|quarter\|year`) |
| GET | `/api/reports/apartments` | Apartment occupancy, area, type, status, and per-floor statistics |
| GET | `/api/reports/overview` | Combined admin dashboard overview across users, apartments, and billing |
| GET | `/api/admin/export/bills` | Export bills workbook (`bills.xlsx`) |
| GET | `/api/export/apartments` | Export apartments workbook (`apartments.xlsx`) |
| GET | `/api/export/users` | Export users & resident details workbook (`users.xlsx`) |
| GET | `/healthz`, `/readyz` | Liveness and readiness probes |

## Build & Test

```bash
make test
make vet
make build
docker build -t ghcr.io/qtuanph-devops/qlnt-reporting:local .
```
