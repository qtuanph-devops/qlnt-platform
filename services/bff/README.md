# BFF service

Stateless Backend-for-Frontend for the QuanLyPhongTro platform. It owns no
database and no migrations. It aggregates Identity, Property and Billing data
for screens that cannot be served by one domain service, and it orchestrates
the cross-domain user lifecycle (Identity user + Property occupancy + Billing
first-occupancy bills).

- Module: `github.com/qtuanph-devops/qlnt-platform/services/bff`
- Default port: `8085`
- Stack: Go 1.25, Gin, `services/go-common`, `excelize/v2`

## Layout

```text
services/bff/
  cmd/api/main.go                 # process wiring + graceful shutdown
  internal/config                 # environment loading/validation
  internal/model                  # canonical JSON shapes shared by ports/adapters
  internal/client/clienterr       # downstream error taxonomy
  internal/client/transport       # JSON-over-HTTP helper, internal token, request ID
  internal/client/identity        # Identity /internal/v1 client
  internal/client/property        # Property /internal/v1 client
  internal/client/billing         # Billing /internal/v1 client
  internal/service                # orchestration, ports, filtering, export rows
  internal/export                 # XLSX rendering with excelize
  internal/http/handler           # request parsing + HTTP error mapping
  internal/http/router            # middleware, auth/role groups, routes
```

The HTTP handlers depend on the `handler.Service` interface. The orchestration
service depends on the `IdentityAPI`, `PropertyAPI` and `BillingAPI` ports. The
concrete clients are HTTP adapters wired only in `cmd/api/main.go`, so all
orchestration tests run with fakes and never touch a network or database.

## Configuration

| Variable | Required | Default | Purpose |
|---|---|---|---|
| `PORT` | no | `8085` | HTTP listen port |
| `APP_JWT_SECRET` | yes | - | Base64 HS256 key, at least 32 decoded bytes |
| `APP_CORS_ALLOWED_ORIGINS` | no | `http://localhost:3000` | Comma-separated allowed origins; `*` allows all |
| `IDENTITY_BASE_URL` | yes | - | Example: `http://identity:8082` |
| `IDENTITY_INTERNAL_TOKEN` | yes | - | Sent as `X-Internal-Token` to Identity |
| `PROPERTY_BASE_URL` | yes | - | Example: `http://property:8080` |
| `PROPERTY_INTERNAL_TOKEN` | yes | - | Sent as `X-Internal-Token` to Property |
| `BILLING_BASE_URL` | yes | - | Example: `http://billing:8081` |
| `BILLING_INTERNAL_TOKEN` | yes | - | Sent as `X-Internal-Token` to Billing |
| `BFF_REQUEST_TIMEOUT_SECONDS` | no | `10` | Per-downstream-call timeout |

The service fails fast when a required value is missing or malformed. It never
logs tokens. `X-Request-ID` is propagated to every downstream call.

## Endpoints

| Method | Path | Auth | Behavior |
|---|---|---|---|
| GET | `/api/user/apartment-detail?apartmentNumber=` | user | Owner-only aggregation of Property apartment+occupants, Billing bills, Identity residents |
| GET | `/api/residents/filter` | admin | Identity resident filter + Property floor map + local apartment/floor/activation filter (admin-only deviation) |
| GET | `/api/residents/admin/filter` | admin | Same filter, rows enriched with the owning user |
| POST | `/api/admin/users/add` | admin | Create Identity user+resident, Property projection, occupancy sync, first-occupancy bills |
| POST | `/api/admin/users/edit/{id}` | admin | Update Identity, projection, occupancy sync; bills pending first-occupancy entries |
| POST | `/api/admin/users/activate/{id}` | admin | Activate Identity, projection, occupancy sync, first-occupancy bills |
| POST | `/api/admin/users/deactivate/{id}` | admin | Deactivate Identity first, then clear occupancies |
| POST | `/api/admin/users/delete/{id}` | admin | Delete Identity user+resident first, then clear occupancies and delete projection |
| POST | `/api/admin/users/batch/activate` | admin | Loop activate; `{success,activatedCount,failedIds}` |
| POST | `/api/admin/users/batch/delete` | admin | Loop delete; `{success,deletedCount,failedIds}` |
| GET | `/api/export/users` | admin | `users_YYYYMMDD_HHMMSS.xlsx` attachment |
| GET | `/healthz`, `/readyz` | none | Liveness/readiness (stateless: always ready) |

All admin routes require `ROLE_ADMIN`; `/api/user/apartment-detail` requires any
valid JWT. Missing/invalid JWT -> `401`, wrong role -> `403`. Error bodies are
`{"error":"..."}` except the core-compatible success texts below.

`GET /api/user/apartment-detail` enforces object ownership before reading any
apartment data. The JWT `sub` is resolved to the Identity user and resident; the
requested number must be in `resident.apartmentNumbers` or the resident must be
an ACTIVE occupant returned by Property. Otherwise the response is
`403 {"error":"forbidden"}` even when the apartment does not exist, so the
endpoint does not disclose apartment existence. Bills and residents are only
queried for that authorized apartment.

`/api/residents/filter` is admin-only in this app (only admin pages use it),
although the core exposed it to any authenticated user.

### Success bodies

- add: `User added successfully` (text/plain)
- edit: `updated` (text/plain)
- activate/deactivate/delete: `success` (text/plain)
- batch: JSON result
- apartment detail: JSON `{apartment,bills,residents}`
- filters: JSON arrays

### Apartment detail

```json
{
  "apartment": {
    "id": 3,
    "apartmentNumber": "A0003",
    "roomNumber": "201",
    "floor": 2,
    "area": 45.0,
    "status": "RENT",
    "type": "STANDARD",
    "billIds": [10, 11],
    "residentIds": [7]
  },
  "bills": [ { "id": 10, "apartmentNumber": "A0003", "billType": "WATER", "amount": 100000, "status": "UNPAID", "paid": false } ],
  "residents": [ { "id": 7, "fullName": "Alice", "email": "alice@example.com", "apartmentNumbers": ["A0003"], "role": "RESIDENT" } ]
}
```

`billIds` and `residentIds` are not stored in Property v1; the BFF derives them
from the Billing bill list and the Property occupant list to keep the Java core
response shape.

### Filters

Accepted query parameters, for both user and admin variants:

`fullName` (also accepts the frontend spelling `fullname`), `username`, `role`,
`apartment` (repeatable or comma-separated), `floor`, `floors` (repeatable or
comma- or pipe-separated), `status` (user activation, `true`/`false`),
`residentStatus` (resident status values, pipe- or comma-separated),
`filterLogic` (`AND` default, `OR`).

Public rows: `{id,fullName,email,phone,age,gender,apartmentNumbers,role,status}`.

Admin rows have `id` = owning user ID (the user-management table uses it for
actions), `residentId` = resident ID, plus
`userId,name,role,activation`. `apartmentNumbers` is a comma-separated string
(`"A1, A2"`). Residents without an owning user are omitted because the admin
actions cannot target them.

### Export

Sheet `Users`, columns in order:
`id, name, fullName, email, phone, age, role, activation, apartmentNumbers, status`.
Rows come from Identity users plus their residents, sorted by user ID.

## Orchestration

### Identity actor propagation

Every admin mutation (`add`, `edit`, `activate`, `deactivate`, `delete`, batch)
carries the authenticated JWT `sub` to Identity as the `X-Actor-Subject` header
on the Identity `POST`/`PUT`/`DELETE /internal/v1/users/**` call. Identity uses
the actor to enforce the super-admin/non-super-admin hierarchy; the BFF does not
duplicate that policy.

- Actor is taken from the JWT subject set by the BFF auth middleware.
- Missing actor is rejected with `401` before any downstream call.
- Identity `403` is returned by the BFF as `403 {"error":"forbidden"}`. Internal
  token failures (`401`) remain `502` because they are BFF/Identity
  configuration errors, not user authorization decisions.
- Reads (`GET /internal/v1/**`) do not send the actor header.

### Activation flow (add, edit, activate)

Contract: `docs/microservices-contract.md` → BFF → Activation flow. Property
returns durable PENDING entries and a `billing-complete` acknowledgement path.

1. Normalize the actor and pre-validate every requested apartment number with
   Property `GET /internal/v1/apartments` (add/edit; activate uses the
   resident's Identity apartment list).
2. Add creates the Identity user+resident with `activation=false`. Edit loads
   the account and updates Identity (actor-enforced). Activate loads the
   account.
3. `PUT /internal/v1/residents/{id}/projection` on Property.
4. `PUT /internal/v1/residents/{id}/apartments` with the full target set.
5. For each `firstOccupancy` entry returned by Property
   (`{apartmentNumber, occupancyId}`, including entries left PENDING by an
   earlier Billing failure), call Billing
   `POST /internal/v1/bills/first-occupancy` with
   `requestId = first-occupancy:<apartment>:<residentId>:<occupancyId>`.
6. After each successful Billing call, acknowledge Property with
   `POST /internal/v1/residents/{id}/apartments/{apartmentNumber}/billing-complete`.
   Only then is that apartment considered done.
7. For add and activate, call Identity `ActivateUser` last. A Property/Billing
   failure leaves the account inactive.

Billing is idempotent by `requestId`; Property returns the same PENDING entry on
a retry until `billing-complete` succeeds. Only the first occupancy of an
apartment is ever billed, so adding a second occupant does not create another
first-occupancy bill set. A Billing or mark-complete failure leaves the Property
row PENDING and the command retryable; the BFF never reports success while a
PENDING entry remains.

If an older Property build returns only `firstOccupancyApartmentNumbers`
without occupancy refs, the BFF falls back to the legacy
`first-occupancy:<apartment>:<residentId>` key. That key cannot distinguish a
re-occupancy; current Property always returns refs, so this is compatibility
only.

Billing errors keep their class: 400/404/409 are returned as such, 403 as 403,
and 5xx/timeouts as 502. A 5xx Billing failure leaves the occupancy/projection in
place and is retryable; the BFF never reports success. Failures are logged with
request ID, service, operation, target, status and class.

`add` creates an inactive Identity account, so a failure before the final
activation does not grant access. Existing `add` retry still conflicts at the
Identity create step; the documented recovery is `edit` or `activate` (which
re-drive Property's PENDING first-occupancy entries), or deleting the inactive
account.
`edit`, `activate` and `deactivate` are safe to retry. After a delete has removed
the Identity account but Property cleanup failed, retry the Property cleanup
directly; the BFF delete endpoint cannot reload the deleted identity.

### Deactivate and delete

- Deactivate calls Identity `deactivate` first (actor-enforced), then clears
  occupancies. If Property cleanup fails, the BFF returns a retryable error and
  does not re-activate the account; the user is already deactivated.
- Delete calls Identity `delete` first (actor-enforced), then clears
  occupancies and deletes the resident projection. If Property cleanup fails,
  the BFF returns a retryable error and does not restore the user; Identity
  deletion has already succeeded.
- This ordering means the destructive Identity authorization decision always
  happens before any Property mutation. A 403 from Identity leaves Property
  untouched.

### Batch

Each ID is processed independently. A failure never stops the loop.
- batch activate: `success = activatedCount > 0`
- batch delete: `success = failedIds is empty`

Empty `ids` returns `400 {"success":false,"message":"No users selected"}`,
matching the core.

## Deviations and integration assumptions

Identity is a separate service. The BFF codes against its documented
internal API and these shape assumptions:

1. **Identity create user response** must expose the new user ID and resident
   ID (`id`, `residentId`), optionally a nested `resident` or `user`. If only
   IDs are present, the BFF fetches the resident. This extra data is needed to
   run the Property/Billing flow; the public core response only returned text.
2. **Identity update user request** is
   `{fullName,age,phone,role,apartmentNumbers,status}` (ResidentDTO plus the
   owning user role). Email/gender are not part of the public edit DTO.
3. **Identity list/batch responses** accept either a bare JSON array or a
   single-key envelope such as `{"users":[...]}` / `{"residents":[...]}`.
4. **Identity resident filter `status`** is treated as the resident status
   (`THUONGTRU`/`TAMTRU`/`TAMVANG`), while user activation is filtered locally
   from the `activation` field. The contract exposes both public concepts
   (`status` = user activation, `residentStatus` = resident status).
5. **Admin filter** additionally calls `GET /internal/v1/users` to map
   `userId/name/role/activation`, because the documented resident list does not
   include `userId`. The row `id` is the owning user ID and `residentId` is the
   resident ID; residents without an owning user are omitted so the user table
   never targets a resident ID as a user ID.
6. **OR filter logic** unions Identity matches with residents matched locally
   on apartment/floor/activation. The no-criteria "all residents" request uses
   `filterLogic=AND`, because Identity defines an empty OR filter as empty.
7. **Destructive commands are Identity-first.** Deactivate/delete call Identity
   before Property so the actor's admin authority is checked before any
   cross-domain mutation. Property cleanup failures are returned as retryable
   errors and never restore or re-activate the Identity account.
8. **Activate prepares Property before Identity.** Add creates the Identity
   account with `activation=false`, runs projection/occupancy/billing, then
   activates. Activate also syncs Property/Billing before setting
   `activation=true`. A failure leaves the user inactive; a Property/Billing
   success followed by an activation failure still leaves the user inactive and
   the operation is retryable. Edit remains Identity-first because it must be
   actor-authorized before changing Property.
9. **Edit optional fields are unchanged when omitted.** Identity's internal
   update treats `nil` fields as unchanged. The BFF sends `apartmentNumbers`
   (empty array clears the set) and `role` (keeps the current value when
   omitted); omitted `age`, `phone` and `status` stay unchanged in both
   Identity and the Property projection. Clearing them needs a future Identity
   contract change.
10. **Internal tokens are required at startup.** Other services tolerate an
    empty token and reject inbound calls; the BFF fails fast because every
    endpoint would be unusable without outbound tokens.
11. **CORS** uses `APP_CORS_ALLOWED_ORIGINS`, consistent with the other Go
    services.
12. **Resident filters are admin-only.** `/api/residents/filter` requires
    `ROLE_ADMIN`, unlike the core which allowed any authenticated user; only
    admin pages use the filter. `/api/residents/admin/filter` was already
    admin-only.
13. **Apartment detail is owner-only.** The BFF resolves the JWT subject to a
    resident and returns `403` unless the requested apartment is in that
    resident's apartment list or the resident is an ACTIVE occupant. This fixes
    the core IDOR where any authenticated user could read any apartment.
14. **Deactivated users are rejected.** `residentByUsername` returns `403` when
    Identity reports `activation=false`, so a token issued before deactivation
    cannot read apartment detail until expiry.
15. **Admin `age` is flexible.** Add/edit accept both `age: 35` and `age:
    "35"`; non-numeric strings return `400`. This keeps the current React
    `<input>` value working without a frontend change.
16. **Identity must honor `activation=false` on internal create.** The BFF
    sends it and calls `/activate` only after Property/Billing succeed. If an
    older Identity build ignores the field, the account may be active earlier
    than intended; this is an integration requirement.
17. **First-occupancy request IDs use Property occupancy IDs.** Property now
    returns `{apartmentNumber, occupancyId}` entries for ACTIVE occupancies whose
    billing status is PENDING. The BFF uses the occupancy ID so the key is
    stable across retries and unique across re-occupancy. The legacy numeric
    fallback has no tenancy component and is only a compatibility path.

## Run and test

```bash
cd services/bff
go mod tidy
make build
make test
make vet
make run
```

Required environment example:

```bash
export APP_JWT_SECRET="$(printf '0123456789abcdef0123456789abcdef' | base64)"
export IDENTITY_BASE_URL=http://localhost:8082
export IDENTITY_INTERNAL_TOKEN=...
export PROPERTY_BASE_URL=http://localhost:8080
export PROPERTY_INTERNAL_TOKEN=...
export BILLING_BASE_URL=http://localhost:8081
export BILLING_INTERNAL_TOKEN=...
go run ./cmd/api
```

The test suite uses fake Identity/Property/Billing ports and `httptest` servers;
it requires no external services.
