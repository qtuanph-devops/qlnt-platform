# Property service — verification log

## 2026-12-05 — Go service với PostgreSQL thật

Môi trường:

- PostgreSQL 17 container `postgres:17`
- Database `qlnt_property`
- Port host `15432`
- Migration `000001_init` + `contract/seed.sql`

### Migration + seed

```text
migrate up -> version 1, OK
seed.sql -> 5 apartments, 3 resident_projection, 3 ACTIVE occupancies
```

### Integration tests

```text
go test -count=1 ./internal/repository/apartment ./internal/repository/occupancy
```

Pass:

- `TestPostgresRepositoryReadIntegration`
- `TestOccupancyRepositoryIntegration`
  - assign/remove idempotent
  - sync full-set (add/remove/firstOccupancy)
  - projection upsert/delete

### Service smoke test

Service `bin/property.exe`, port `18080`, JWT HS256, internal token.

| Request | Kết quả |
|---|---|
| `GET /healthz` | 200 `ok` |
| `GET /readyz` | 200 `ok` |
| `GET /api/apartments/list` (admin token) | 5 items, `area=20.0`, `residentName=""` |
| `GET /api/admin/apartment-list` (admin token) | 5 items, `billIds=[]`, A0003 `residentIds=[102,103]` |
| `GET /api/admin/apartment-list/residents/3` | 2 residents, `apartmentNumbers=["A0003"]` |
| `GET /internal/v1/apartments/3` (internal token) | `status=OCCUPIED`, `area=45.0` |
| `POST /api/apartments/batch-update-status` (ROLE_USER) | 403 |
| `GET /api/apartments/floors` | `[1,2,15]` |

## 2026-12-05 — REA evidence

### Binary metadata

- Evidence: `ev_2386c0d45a27a386314a0105a81fbcfe73fd3ea94631ee0b9b2e6a1b75b2e88a`
- Artifact: `bin/property.exe`, SHA-256
  `d983be894371f565cf33cdffdb5d3f420a9177e91a034fbe5ae121d177005eb7`
- Observed: Go `1.27.4`, module
  `github.com/qtuanph-devops/qlnt-platform/services/property`, `CGO_ENABLED=0`,
  `GOOS=windows`, `GOARCH=amd64`.
- Dependencies include Gin `v1.10.1`, pgx `v5.7.4`, golang-jwt `v5.3.0`,
  validator `v10.27.0`.
- Authority: `shipped-artifact`, confidence `observed`.
- Limitation: embedded metadata is not proof of runtime behavior.

### Read-path browser capture

- Evidence: `ev_087db733bb0add05598f77f66f80537a92cc30eacda0cec63128d248a820012c`
- Browser: Chromium 158 headless, controlled replay, origin
  `http://127.0.0.1:18081`.
- Observed responses:
  - `GET /healthz` 200 `{"status":"ok"}`
  - `GET /api/apartments/list` 200, 5 items, `area=20.0`, `residentName=""`
  - `GET /api/admin/apartment-list` 200, `billIds=[]`, A0003 `residentIds=[102,103]`
  - `GET /api/admin/apartment-list/residents/3` 200, 2 residents with
    `apartmentNumbers=["A0003"]`
  - `GET /api/apartments/floors` 200 `[1,2,15]`
  - `GET /internal/v1/apartments/3` 200 `status=OCCUPIED`, `area=45.0`
  - `POST /api/apartments/batch-update-status` with `ROLE_USER` 403
    `{"error":"forbidden"}`
- No page errors.

### Write-path browser capture

- Evidence: `ev_f865341b23f44760fcabb478876a3e14336b0041d28a63e3168c08294dc38c71`
- Observed:
  - `POST /api/admin/apartment-list/add-apartment` 201
    `Apartment created successfully`
  - `POST /api/admin/apartment-list/edit-apartment` 200
    `Apartment updated successfully`
  - edit changed `roomNumber`, `floor`, `area`, `status`; `type` stayed `KIOT`
  - `PUT /internal/v1/residents/{id}/projection` 204
  - `POST /internal/v1/apartments/{id}/occupants` first -> `firstOccupancy=true`,
    `RENT`; second -> `false`
  - `GET /internal/v1/residents/{id}/apartments` 200
  - `DELETE occupants` first -> `becameVacant=true`, `VACANT`; second -> `false`
  - `PUT /internal/v1/residents/{id}/apartments` empty set -> `removed` array
  - `DELETE projection` 204
  - `DELETE /api/admin/apartment-list/delete/{id}` 204
- No page errors.

## 2026-12-05 — REA core vs property parity

- Evidence: `ev_92a0692256f7d68389e02f3721f331be85e84e6aa2db51c361906f70c7857205`
- Core Java chạy tại `:19090`, property Go tại `:18080`, cùng seed:
  5 apartments, 3 residents, 3 active occupancies.
- `parity: true` cho 12 endpoint:
  - list, filter AND, filter OR, floors
  - admin list, admin residents, admin edit
  - residents 404 `[]`, edit 404 empty, delete missing 204
  - filter invalid status, filter OR empty
- Không có page error.
- Deviations đúng như `docs/decisions.md`:
  - no-token: core 403 empty, property 401 JSON (D6)
  - batch status với ROLE_USER: core 200 do thiếu `@EnableMethodSecurity`,
    property 403 do enforce ROLE_ADMIN (D3)

### Core test note

`services/core` full test suite pass với PostgreSQL 17 thật:

```text
JAVA_TOOL_OPTIONS=-Duser.timezone=UTC
SPRING_DATASOURCE_URL=jdbc:postgresql://127.0.0.1:15432/bluemoon_db
.\mvnw.cmd -q test
```

Nếu không set timezone UTC, JDBC driver gửi `Asia/Saigon` và PostgreSQL container
trong môi trường test từ chối; đây là vấn đề môi trường, không phải code.

### REA limitations

- Browser capture is controlled replay against localhost, not a comparison with the
  Java core runtime.
- Playwright response-body bytes are API results, not guaranteed wire bytes.
- Some network requests may not have completed when capture ended.
- Binary metadata is observed file content, not proof of compiler identity or
  runtime behavior.

## 2026-12-05 — Coverage matrix

| Chức năng | Contract/golden | Handler test | Repo integration | REA runtime |
|---|---|---|---|---|
| `GET /api/apartments/list` | có | có | có | có (200) |
| `GET /api/apartments/filter` | có | có | có | chưa capture |
| `GET /api/apartments/floors` | có | có | có | có (200) |
| `POST /api/apartments/batch-update-status` | có | có | có | có (403 ROLE_USER) |
| `GET /api/admin/apartment-list` | có | có | có | có (200) |
| `POST /api/admin/apartment-list/add-apartment` | có | có | có | có (201) |
| `POST /api/admin/apartment-list/edit-apartment` | có | có | có | có (200) |
| `GET /api/admin/apartment-list/edit-apartment/{id}` | có | có | có | có (200) |
| `GET /api/admin/apartment-list/residents/{id}` | có | có | có | có (200) |
| `DELETE /api/admin/apartment-list/delete/{id}` | có | có | có | có (204) |
| `GET /internal/v1/apartments/{id}` | có | có | có | có (200) |
| `GET /internal/v1/apartments/by-number/{number}` | có | có | có | chưa capture |
| `GET /internal/v1/apartments/{id}/occupants` | có | có | có | chưa capture |
| `POST /internal/v1/apartments/{id}/occupants` | có | có | có | có (200, idempotent) |
| `DELETE .../occupants/{residentId}` | có | có | có | có (200, idempotent) |
| `GET /internal/v1/residents/{id}/apartments` | có | có | có | có (200) |
| `PUT /internal/v1/residents/{id}/apartments` | có | có | có | có (200, empty set) |
| `PUT /internal/v1/residents/{id}/projection` | có | có | có | có (204) |
| `DELETE /internal/v1/residents/{id}/projection` | có | có | có | có (204) |

Các endpoint chưa capture bằng REA đã được phủ bởi handler/contract test; có thể bổ
sung capture sau nếu cần evidence runtime đầy đủ.

### Chưa verify

- Runtime capture từ core Java: cần chạy core với cùng seed để xác nhận 401/403,
  error body, ordering và các điểm `[VERIFY]` trong
  `docs/property-behavior.md`.
- `golangci-lint` pass; `go test -race` chưa chạy vì Windows thiếu cgo/gcc.
