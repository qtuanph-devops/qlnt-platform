# identity — Auth, Users & Residents

Go/Gin rewrite of the identity slice of `services/core`. It owns users,
residents, JWT issuance, registration OTP and password reset. The authoritative
HTTP contract is [`docs/microservices-contract.md`](../../docs/microservices-contract.md).

## Scope

In scope:

- Login with HS256 JWT (`sub` = username, `role` = `ROLE_ADMIN`/`ROLE_USER`, 10h).
- Two-step registration: validated session in Redis, then email OTP.
- Forgot/reset password with email OTP.
- Self-service home and change-password.
- Admin user/resident list, add, edit, activate/deactivate, delete, batch
  activate/delete, and resident info.
- Internal user/resident APIs for BFF, Property, Billing and Notification.
- Bootstrap `admin` account on startup.

Out of scope:

- Property occupancy/projection and Billing calls. The public admin write
  endpoints in this service only change Identity data. The BFF is the
  orchestrated entry point that additionally syncs Property/Billing (see
  gateway routing in the contract), so these Identity routes stay local-only.
- `GET /api/export/users`. The gateway contract routes it to the BFF, which
  builds the XLSX from Identity data. It is not implemented here.
- Notification storage.

## Data ownership

| Table | Notes |
|---|---|
| `users` | `name` unique, bcrypt `password_hash`, role `ADMIN`/`USER`, activation, optional `resident_id`, `date_created` (`dd/MM/yyyy`) |
| `residents` | `email` unique, profile fields, resident role (default `RESIDENT`), status |
| `resident_apartment_numbers` | `(resident_id, apartment_number)`; cascades on resident delete |

`notification_batches` belongs to Notification and is not created here.

## API

### Public

```text
POST /api/auth/login                 {name|username,password} -> raw JWT text
POST /api/auth/register              UserDTO -> {message}
GET  /api/auth/send-otp              registration cookie -> {message}
POST /api/auth/verify-otp            {otp} -> {message}
POST /api/auth/resend-otp            registration cookie -> {message}
POST /api/auth/forgot-password       {username} -> {message,success}
POST /api/auth/reset-password        {username,email,otp,newPassword} -> {message,success}

GET  /api/user/home                  authenticated -> {username,resident}
GET  /api/user/change-password       authenticated -> {userId}
POST /api/user/change-password       {userId,oldPassword,newPassword} -> {message}

GET  /admin/home                     ROLE_ADMIN -> user summaries
GET  /admin/change-password          ROLE_ADMIN -> {userId}
POST /admin/change-password          ROLE_ADMIN {userId,oldPassword,newPassword} -> {message}

GET  /api/admin/users                ROLE_ADMIN -> UserSummary[]
POST /api/admin/users/add            ROLE_ADMIN ManualUserDTO -> text
POST /api/admin/users/delete/{id}    ROLE_ADMIN -> text
POST /api/admin/users/deactivate/{id} ROLE_ADMIN -> text
POST /api/admin/users/edit/{id}      ROLE_ADMIN ResidentDTO -> text
GET  /api/admin/users/edit/{id}      ROLE_ADMIN -> {resident}
POST /api/admin/users/activate/{id}  ROLE_ADMIN -> text
GET  /api/admin/users/resident-info/{userId} ROLE_ADMIN -> Resident
POST /api/admin/users/batch/delete   ROLE_ADMIN {ids} -> {success,deletedCount,failedIds}
POST /api/admin/users/batch/activate ROLE_ADMIN {ids} -> {success,activatedCount,failedIds}
```

`UserDTO` is `{name,password,fullName,age,phone,email,apartmentNumbers}`.
`ManualUserDTO` adds `role` and `status`. `ResidentDTO` is
`{fullName,age,phone,role,apartmentNumbers,status}`. Apartment existence is not
checked here because Identity never calls Property; the BFF validates it before
orchestrating an admin add.

### Internal

All routes require `X-Internal-Token`; a missing or wrong token is 401.

User mutation routes additionally require `X-Actor-Subject`, the username of
the authenticated administrator from the JWT `sub`:

```text
POST   /internal/v1/users
PUT    /internal/v1/users/{id}
DELETE /internal/v1/users/{id}
POST   /internal/v1/users/{id}/activate
POST   /internal/v1/users/{id}/deactivate
```

A missing/blank actor is 403; there is no unauthenticated fallback. The
service loads the actor, requires an active ADMIN account, and applies the same
hierarchy as the public admin routes, including the non-super promotion/creation
restriction. Internal GETs and `POST /internal/v1/residents/batch-get` remain
token-only reads. The internal create request accepts optional `activation`
(default `true`), so the BFF can create an inactive user, provision
Property/Billing, and activate it last. The contract is documented in
[`api/internal-openapi.yaml`](api/internal-openapi.yaml). The BFF must forward
the caller's JWT subject in this header; otherwise its mutations are rejected.

```text
GET    /internal/v1/users
GET    /internal/v1/users/{id}
GET    /internal/v1/users/by-username/{name}
POST   /internal/v1/users
PUT    /internal/v1/users/{id}
DELETE /internal/v1/users/{id}
POST   /internal/v1/users/{id}/activate
POST   /internal/v1/users/{id}/deactivate

GET  /internal/v1/residents
GET  /internal/v1/residents/{id}
GET  /internal/v1/residents/by-user/{userId}
POST /internal/v1/residents/batch-get   {ids}
```

`GET /internal/v1/residents` accepts `fullName`, `username`, `role`,
`status`, `activation` (`true|false`), and `filterLogic` (`AND` default, `OR`).
`fullName` is a case-insensitive contains; `username` is a case-sensitive
contains; `role` filters the owning user's role; `status` filters the resident
status. List items include `username` and `activation` from the owning user.
An OR filter with no conditions returns an empty list (core behavior).

Internal user responses include the account and its resident, but never
`password_hash`.

## Registration session and OTP

1. `POST /api/auth/register` validates the `UserDTO`, bcrypt-hashes the password
   (the plaintext is never stored) and stores the session in Redis for 15
   minutes under a 256-bit random ID. It sets `registration_id` as an HttpOnly,
   `SameSite=Lax`, `Path=/` cookie. `Secure` comes from
   `REGISTRATION_COOKIE_SECURE`.
2. `send-otp` / `resend-otp` read only the cookie. They generate a 6-digit
   crypto-random code, store its bcrypt hash for 5 minutes, and email it over
   SMTP (STARTTLS by default; plaintext only for a local MailHog relay). At most
   3 sends per email per 15 minutes.
3. `verify-otp` checks the code, atomically consumes it, creates the user +
   resident in one transaction, deletes the registration session, and clears the
   cookie. At most 5 failed checks per issued OTP; a resend resets that counter.
   Consuming compares the stored hash (Redis Lua GET+DEL), so two concurrent
   verifications cannot both succeed.

`forgot-password` always returns the same generic `200` body
(`{"message":"If the account exists, an OTP has been sent","success":true}`)
for unknown, known, rate-limited and mail-failure cases. Attempts are limited
per normalized username (3 per 15 minutes) before the existence lookup. Known
accounts still receive the OTP; the real outcome is logged server-side.
`reset-password` requires the username, the resident email and a valid OTP. Both
OTP verification paths share the 5-attempt limit and atomically consume the
code.

## Security decisions

- Passwords use bcrypt cost 10 and the passay-equivalent policy: 8–16 chars,
  upper/lower/digit/special, no whitespace, no 5-char alphabetical or numeric
  sequence.
- Usernames are 3–64 characters and limited to `[A-Za-z0-9._-]`, so the
  `/internal/v1/users/by-username/{name}` path segment is always safe.
- Login returns one generic `401 {"error":"invalid username or password"}` for
  unknown users, wrong passwords and inactive accounts. Unknown users still run
  a dummy bcrypt comparison so response timing does not reveal existence.
- JWT roles are normalized to `ROLE_ADMIN`/`ROLE_USER`. The raw `ADMIN`/`USER`
  value stays in the database and admin JSON.
- Change-password derives the account from the JWT subject. A body `userId`
  that does not match the authenticated user returns 403
  `{"error":"forbidden"}` (admin route returns `{"message":"error_forbidden"}`
  with its core-compatible 200). Omitting the body ID is treated as a mismatch.
- Admin hierarchy is enforced server-side, not just returned as `canEdit`.
  Username `admin` may manage every other account (create/promote ADMIN
  included) but not itself. Any other ADMIN may manage USER accounts only: it
  cannot edit/delete/deactivate/activate another ADMIN or itself, cannot promote
  a user to ADMIN, and cannot create an ADMIN. Batch operations report
  non-editable IDs in `failedIds` without mutating them. The admin list computes
  `canEdit` with the same rule.
- `/api/admin/users/**` and `/admin/**` are `ROLE_ADMIN` only. Regular users use
  `/api/user/**`; `/admin/home` and `/admin/change-password` are admin-only.
- Internal user mutations require `X-Actor-Subject` and enforce the same
  hierarchy as the public routes; missing/blank actor is 403. Internal GETs and
  resident batch-get remain token-only reads. The BFF must forward the JWT
  subject.
- No endpoint serializes `password_hash`.

## Environment

| Variable | Required | Default |
|---|---:|---|
| `PORT` | no | `8082` |
| `DATABASE_URL` | yes | — |
| `APP_JWT_SECRET` | yes | — (standard base64, ≥32 decoded bytes) |
| `APP_CORS_ALLOWED_ORIGINS` | no | `http://localhost:3000` |
| `IDENTITY_INTERNAL_TOKEN` | no | — (internal routes reject everything when empty) |
| `REDIS_URL` | yes | — (`redis://` or `rediss://`) |
| `APP_ADMIN_PASSWORD` | yes | — (bootstrap admin only; never logged) |
| `SMTP_HOST` | for OTP | — |
| `SMTP_PORT` | no | `587` |
| `SMTP_USERNAME` | no | — |
| `SMTP_PASSWORD` | no | — |
| `SMTP_FROM` | no | `SMTP_USERNAME` |
| `SMTP_STARTTLS` | no | `true` (production; set `false` for MailHog/local plaintext SMTP) |
| `REGISTRATION_COOKIE_SECURE` | no | `false` |

The mailer requires STARTTLS by default and uses `net/smtp` with a connection
deadline. A QUIT failure after the server accepted the message is logged and
treated as success, because the OTP was already delivered. Set
`SMTP_STARTTLS=false` only for a local relay such as MailHog on `localhost:1025`,
which does not advertise STARTTLS; SMTP AUTH still runs when `SMTP_USERNAME` is
set. Production deployments must keep `SMTP_STARTTLS=true`. If `SMTP_HOST` is
empty the service still starts, but OTP endpoints return 502.

Local MailHog example (override the identity service environment; MailHog does
not advertise STARTTLS):

```bash
SMTP_HOST=localhost
SMTP_PORT=1025
SMTP_STARTTLS=false
# SMTP_USERNAME / SMTP_PASSWORD are optional for MailHog
```

## Bootstrap

On startup, if no user named `admin` exists, Identity creates it with
`APP_ADMIN_PASSWORD`, role `ADMIN`, and a resident (`admin@gmail.com`). The
password is bcrypt-hashed and never logged. A PostgreSQL advisory lock makes
concurrent replica startup safe.

## Run, migrate, test

```bash
cd services/identity
go mod tidy
go run ./cmd/api
```

Migrations use `golang-migrate` and are not applied at startup:

```bash
make migrate-up
make migrate-down
```

Quality gates:

```bash
gofmt -w .
go build ./...
go test ./...
go vet ./...
```

Integration tests are skipped unless the environment is present:

```bash
DATABASE_URL=postgres://... REDIS_URL=redis://... go test ./...
```

The PostgreSQL test creates and drops an isolated schema; the Redis test uses a
unique key prefix and cleans it up.

## Deviations from the Java core

- Activation/deactivation is idempotent and returns `success` when the user
  exists. The core returned 500 when the state did not change.
- Password policy is enforced on reset/change too, not only on register/admin
  add.
- The change-password owner check (403 on body/token mismatch) is stricter than
  the core, which trusted the body `userId`.
- Emails are stored lowercase and email uniqueness is case-insensitive in
  practice. Names remain case-sensitive.
- `date_created` is populated as `dd/MM/yyyy` on every create because the
  contract declares the column `NOT NULL`.
- Admin write endpoints do not call Property/Billing; the BFF owns orchestration.
- `ManualUserDTO` requires `fullName` and `email` because the columns are
  `NOT NULL`, and validates `phone` when present; the core deferred these
  failures to the database.
- Admin edit treats absent fields as unchanged and only rewrites the apartment
  set when `apartmentNumbers` is present (an empty array clears it).
- `GET /api/export/users` is BFF-owned for this cut.
- `/admin/home` and `/admin/change-password` require `ROLE_ADMIN` here. The
  shared contract currently lists `Auth: user`; the contract and gateway
  documentation must be updated to `admin`. Regular users keep
  `/api/user/home` and `/api/user/change-password`.
- Usernames created before this rule may contain other characters; only new
  writes are validated.
