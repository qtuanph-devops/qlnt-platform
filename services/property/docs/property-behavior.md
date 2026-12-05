# Property service — behavior contract

Tài liệu này mô tả hành vi **thực tế của `services/core`** (Java/Spring) cho 10
endpoint public của Property service. Đây là nguồn tham chiếu để viết Go/Gin và
contract test, không phải đặc tả mong muốn.

- Core tham chiếu: commit `05ef573` (`services/core`, Spring Boot 3.4.3, Java 17,
  PostgreSQL, Hibernate `ddl-auto=update`).
- Ngày trích xuất: 2026-12-04.
- Chưa chạy capture runtime. Mọi kết luận dưới đây hoặc đọc trực tiếp từ code,
  hoặc suy ra từ framework; các điểm suy ra được đánh dấu rõ.

## Cách đọc tài liệu

| Marker | Ý nghĩa |
|---|---|
| `[CODE]` | Đọc trực tiếp từ source core, độ tin cậy cao. |
| `[INFER]` | Suy ra từ hành vi Spring/Jackson/Hibernate/JPA, chưa chạy thật. |
| `[VERIFY]` | Bắt buộc kiểm tra lại khi chạy core thật; có thể ảnh hưởng contract. |
| `[DECISION]` | Property phải chọn hành vi; core không đủ rõ hoặc có bug. |

Không endpoint nào trong tài liệu này được bịa thêm. Các endpoint ngoài danh sách
(`/api/residents/**`, `/api/user/apartment-detail`, export, ...) không thuộc
phạm vi Property v1.

## 1. Auth và bảo mật

Nguồn: `services/core/.../security/HomeSecurity.java`,
`.../security/JwtAuthenticationFilter.java`, `.../service/JwtService.java`.

| Rule | Hành vi |
|---|---|
| JWT | Header `Authorization: Bearer <token>`, HS256, secret `APP_JWT_SECRET` (base64). |
| Claim | `sub` = username, `role` = chuỗi authority, ví dụ `ROLE_ADMIN` hoặc `ROLE_USER`. |
| Authority | Filter gán thẳng `new SimpleGrantedAuthority(role)`, không tự thêm prefix `ROLE_`. |
| `/api/auth/**`, `/user/**` | `permitAll`. |
| `/api/admin/**` | `hasAuthority("ROLE_ADMIN")`. |
| `/api/apartments/**` | Rơi vào `anyRequest().authenticated()`; mọi role đã đăng nhập đều gọi được. |
| Token thiếu/sai/hết hạn | Filter log rồi cho request đi tiếp với authentication rỗng. |
| `POST /api/apartments/batch-update-status` | Có `@PreAuthorize("hasAuthority('ROLE_ADMIN')")` nhưng **không có `@EnableMethodSecurity`** trong toàn bộ core. `[CODE]` Annotation này không được enforce; thực tế chỉ cần authenticated. `[VERIFY]` bằng token ROLE_USER. `[DECISION]` **Property enforce `ROLE_ADMIN`** theo đúng ý định thiết kế. Đây là deviation có chủ đích so với core; phải có test riêng (ROLE_USER → 403, ROLE_ADMIN → 200). |

### 401 vs 403

Core không cấu hình `AuthenticationEntryPoint`/`AccessDeniedHandler`. Với Spring
Security 6, khả năng cao:

- Thiếu token, token sai, token hết hạn → **403, body rỗng**. `[INFER]` `[VERIFY]`
- Đã đăng nhập nhưng role không đủ (ROLE_USER gọi `/api/admin/**`) → **403, body
  rỗng**.
- 401 có thể không bao giờ xuất hiện trên các endpoint này. `[VERIFY]`

OpenAPI vẫn khai báo cả 401 và 403 theo chuẩn, nhưng contract test phải dùng kết
quả runtime thực tế.

## 2. Error model

Core **không** dùng Problem Details (`application/problem+json`), không có
`@RestControllerAdvice` chuẩn hóa. Có 3 nhóm error khác nhau:

### 2.1 `GlobalExceptionHandler` bắt `RuntimeException`

Nguồn: `.../exception/GlobalExceptionHandler.java`.

```java
@ExceptionHandler(RuntimeException.class)
public ResponseEntity<String> handleRuntimeException(RuntimeException ex) {
    return new ResponseEntity<>("Runtime Exception occurred: " + ex.getMessage(),
            HttpStatus.INTERNAL_SERVER_ERROR);
}
```

- Status: **500**
- Content-Type: `text/plain`
- Body: `Runtime Exception occurred: <message>`
- Nếu message null: `Runtime Exception occurred: null`

Các lỗi thường gặp bị bắt bởi handler này `[INFER]`:

- `residentService.findById` không thấy resident → `Runtime Exception occurred: Resident not found`.
- `NullPointerException` do `apartmentNumber` không tồn tại hoặc field null.
- `DataIntegrityViolationException` (unique/not-null/FK) → body chứa message
  SQL/Hibernate, không ổn định, **không được assert exact**.
- `HttpMessageNotReadableException` (JSON sai, enum sai) rất có thể bị bắt ở
  đây thay vì trả 400, vì nó là `RuntimeException` và
  `ExceptionHandlerExceptionResolver` chạy trước `DefaultHandlerExceptionResolver`.
  `[VERIFY]`
- `MethodArgumentTypeMismatchException` (path/query sai kiểu, ví dụ
  `/edit-apartment/abc`, `minArea=abc`) cũng rất có thể thành 500 `text/plain`.
  `[VERIFY]`

### 2.2 Handler tự trả plain text

- `POST /api/apartments/batch-update-status` catch toàn bộ `Exception` và trả
  **400 text/plain** với các message cố định hoặc prefix
  `Lỗi khi cập nhật trạng thái: `.
- `POST /add-apartment` và `POST /edit-apartment` trả **200/201 text/plain**
  khi thành công.

### 2.3 Spring Boot default error JSON

Các lỗi framework không bị handler bắt (ví dụ route không tồn tại, sai method,
sai content type) dùng `BasicErrorController`:

```json
{
  "timestamp": "2026-12-04T10:00:00.000+00:00",
  "status": 404,
  "error": "Not Found",
  "path": "/api/unknown"
}
```

Boot 3.4 mặc định **không** include `message`. Schema `ErrorResponse` trong
OpenAPI mô tả shape này, không mô tả lỗi runtime của property.

### 2.4 Các body đặc biệt

| Endpoint | Trường hợp | Status | Body |
|---|---|---|---|
| `GET /api/admin/apartment-list/residents/{id}` | apartment không tồn tại | 404 | `[]` (JSON array rỗng), không phải error object |
| `GET /api/admin/apartment-list/edit-apartment/{id}` | không tồn tại | 404 | rỗng, không có JSON |
| `DELETE /api/admin/apartment-list/delete/{id}` | thành công | 204 | rỗng |
| `POST /batch-update-status` | ids rỗng | 400 | `Danh sách ID căn hộ không được trống` |
| `POST /batch-update-status` | status rỗng | 400 | `Trạng thái không được trống` |
| `POST /batch-update-status` | status sai enum | 400 | `Trạng thái không hợp lệ` |
| `POST /batch-update-status` | exception khác | 400 | `Lỗi khi cập nhật trạng thái: <message>` |

## 3. JSON, số, ngày, null

Không có custom `ObjectMapper`/`spring.jackson.*` trong core. Dùng Jackson
default của Spring Boot. `[CODE]`

| Chủ đề | Hành vi core | Rủi ro Go |
|---|---|---|
| Field name | camelCase: `apartmentNumber`, `roomNumber`, `residentName`, `billIds`, `residentIds`, `fullName`, `apartmentNumbers`, ... | Go struct tag phải đúng; không tự snake_case. |
| Enum | `name()` của Java enum, uppercase: `VACANT/RENT/OCCUPIED`, `KIOT/STANDARD/PENHOUSE`, `THUONGTRU/TAMTRU/TAMVANG`, `ADMIN/RESIDENT`. | Không lowercase, không map sang nhãn hiển thị. |
| Null | Jackson default `Include.ALWAYS`; field null vẫn có key với `null`. | Go `omitempty` sẽ làm mất key → sai contract. |
| Missing resident | `GET /apartments/list` gọi `findById` từng ID; thiếu → 500. | Nếu Go LEFT JOIN và trả `""`/skip sẽ khác core. `[DECISION]` |
| Số thực | Java `Double` serialize `20.0`, `25.5`, `68.75`. | Go `float64(20)` → `20`, không phải `20.0`. Cần custom encode/`json.Number`. |
| Số nguyên | `Long`/`Integer` → JSON number không decimal. | Go `int64`/`int` ổn. |
| `area` | `Double`, có thể null ở raw entity; DTO list vẫn `null` nếu DB null. | Không dùng `0` thay null. |
| Ngày | 10 endpoint này **không trả field ngày nào**. | Không áp dụng hôm nay. Nếu thêm `startedAt`/`endedAt` vào response: Boot/Jackson mặc định `LocalDate` → `"YYYY-MM-DD"`, `LocalDateTime` → ISO local; Go `time.Time` mặc định RFC3339 → lệch. Phải chốt format riêng. |
| UTF-8 | Jackson không escape ký tự Việt; response JSON UTF-8. | Đảm bảo file/response UTF-8, không BOM. |
| Array rỗng | Core trả `[]` (list/set đã load từ DB). | Go nil slice → `null`. Luôn khởi tạo `make([]T, 0)`. |
| Thứ tự key | Không đảm bảo (HashMap/Map.of/Jackson). | Contract test so sánh structure, không byte. |

### 3.1 `type` và `status` trong list DTO

`ApartmentAPIController.convertToDto` gọi trực tiếp:

```java
dto.put("status", apartment.getStatus().name());
dto.put("type", apartment.getType().name());
```

Vì vậy:

- Nếu `status` null → NPE → 500.
- Nếu `type` null → NPE → 500.

Điều này xảy ra dù entity cho phép null. `GET /api/apartments/list` và
`/filter` **không bao giờ trả `type: null`**; chúng fail 500 thay vì trả null.
`[CODE]` Trong khi đó `/api/admin/apartment-list` trả raw entity nên có thể trả
`type: null`. Đây là điểm dễ làm Go lệch.

## 4. Bảng tổng hợp endpoint

| # | Method | Path | Auth thực tế | Success | Response |
|---:|---|---|---|---|---|
| 1 | GET | `/api/apartments/list` | authenticated | 200 | `ApartmentListItem[]` |
| 2 | GET | `/api/apartments/filter` | authenticated | 200 | `ApartmentListItem[]` |
| 3 | GET | `/api/apartments/floors` | authenticated | 200 | `int[]` |
| 4 | POST | `/api/apartments/batch-update-status` | authenticated (xem 1) | 200 | `{success,message,updatedCount}` |
| 5 | GET | `/api/admin/apartment-list` | ROLE_ADMIN | 200 | `ApartmentAdmin[]` |
| 6 | POST | `/api/admin/apartment-list/add-apartment` | ROLE_ADMIN | 201 | `text/plain` |
| 7 | GET | `/api/admin/apartment-list/residents/{apartmentId}` | ROLE_ADMIN | 200 | `ResidentView[]` / 404 `[]` |
| 8 | GET | `/api/admin/apartment-list/edit-apartment/{id}` | ROLE_ADMIN | 200 | `ApartmentAdmin` / 404 empty |
| 9 | POST | `/api/admin/apartment-list/edit-apartment` | ROLE_ADMIN | 200 | `text/plain` |
| 10 | DELETE | `/api/admin/apartment-list/delete/{id}` | ROLE_ADMIN | 204 | empty |

Không có phân trang, không có wrapper `data`, không có ETag/cache header.

## 5. Chi tiết từng endpoint

### 5.1 `GET /api/apartments/list`

Nguồn: `ApartmentAPIController#getAllApartments` + `convertToDto`.

**Request**: không query, không body. Query lạ bị bỏ qua.

**Success 200** — JSON array:

```json
[
  {
    "id": 3,
    "apartmentNumber": "A0003",
    "roomNumber": "201",
    "floor": 2,
    "area": 45.0,
    "status": "OCCUPIED",
    "type": "STANDARD",
    "residentName": "Trần Thị Bình, Lê Văn Cường"
  }
]
```

**Semantics**:

- Lấy `apartmentRepository.findAll()`, không `ORDER BY`.
- `residentName`: duyệt `apartment.getResidentIds()` (Set<Long>), gọi
  `residentService.findById(id)` cho từng ID, lấy `fullName`, join bằng `", "`.
  - Set rỗng hoặc null → `""`.
  - Có ID nhưng resident không tồn tại → `RuntimeException("Resident not found")`
    → 500 `text/plain`. Không skip.
- `status`/`type` lấy `.name()`; null → NPE → 500 (xem 3.1).
- Không side effect. Có N+1 query theo số resident.

**Errors**:

| Status | Body | Khi nào |
|---|---|---|
| 403 | empty | thiếu/sai token `[INFER]` |
| 500 | `Runtime Exception occurred: Resident not found` | resident projection thiếu |
| 500 | `Runtime Exception occurred: null` hoặc NPE message | `status`/`type` null |

**Go pitfalls**:

- `[]` vs `null`; `residentName` luôn string.
- Không đổi `area` 20.0 thành 20.
- `residentIds` là Set; thứ tự tên có thể không theo ID. Với seed hiện tại,
  `HashSet<Long>` cho 102, 103; nhưng không được coi là contract.
- `[DECISION]` Khi projection thiếu: giữ 500 như core, hay skip + log? Nếu skip,
  ghi rõ đây là divergence có chủ đích.

### 5.2 `GET /api/apartments/filter`

Nguồn: `ApartmentAPIController#filterApartments` +
`ApartmentService#filterApartments` + `ApartmentRepository`.

**Query params** (tất cả optional):

| Param | Kiểu nhận | Ghi chú |
|---|---|---|
| `apartmentNumber` | string | substring, case-insensitive |
| `roomNumber` | string | substring, case-insensitive |
| `floors` | string pipe-separated int | **tên là `floors`**, không phải `floor` |
| `minArea` | double | `area >= minArea` |
| `maxArea` | double | `area <= maxArea` |
| `status` | string pipe-separated enum | case-sensitive |
| `type` | string pipe-separated enum | case-sensitive |
| `filterLogic` | `AND`/`OR` | mặc định `AND`, so sánh ignore case |

**Success 200**: cùng shape `ApartmentListItem[]` như 5.1.

**Parse semantics** `[CODE]`:

- Tách bằng `|` (`String.split("\\|")`).
- Bỏ segment rỗng **trước** khi trim.
- `floors`: `Integer.parseInt(s.trim())`; sai số → bỏ segment đó. Nếu không còn
  số nào → không lọc floor.
- `status`: `ApartmentStatus.valueOf(s.trim())`; sai (kể cả lowercase) → bỏ
  segment. Nếu list rỗng → **không** đưa filter status vào.
- `type`: tương tự; nếu list rỗng vẫn đưa vào map nhưng service bỏ qua.
- `apartmentNumber`/`roomNumber`: nếu null hoặc chuỗi rỗng → bỏ qua.
- `minArea`/`maxArea`: chỉ bỏ qua khi null; empty string `?minArea=` được Spring
  convert thành null `[INFER]`; non-numeric → lỗi conversion `[VERIFY]`.

**AND semantics** (mặc định, hoặc bất kỳ giá trị nào không phải `OR`):

- Tất cả điều kiện kết hợp bằng AND.
- `apartmentNumber LIKE '%value%'` với `LOWER(...)`.
- `roomNumber LIKE '%value%'` với `LOWER(...)`.
- `floor IN (floors)`.
- `area >= minArea`, `area <= maxArea`.
- `status IN (...)`, `type IN (...)`.
- Không có điều kiện nào → `findAll()` (tất cả).
- Không có kết quả → `[]`.
- Không `ORDER BY`.

**OR semantics**:

- Hợp (union) của từng điều kiện độc lập.
- `minArea` và `maxArea` **không** tạo thành khoảng; chúng là hai nhánh OR riêng.
  Ví dụ `minArea=30&maxArea=50&filterLogic=OR` trả `area >= 30 OR area <= 50`,
  gần như mọi căn hộ, khác hẳn AND.
- Nếu không có điều kiện nào → **`[]`**, không phải tất cả. Đây là khác biệt lớn
  so với AND.
- Nếu tất cả status/type/floors đều invalid → không có điều kiện → `[]`.
- Dedup dựa trên `HashSet<Apartment>`. Apartment không override
  `equals/hashCode`, nên dedup chỉ xảy ra khi các query trả về **cùng instance**
  trong cùng persistence context. Spring Boot mặc định `open-in-view=true`
  (không bị override trong `application.properties`), nên thực tế thường dedup.
  `[INFER]` `[VERIFY]` Nếu OSIV tắt, kết quả có thể trùng.
- Thứ tự: iteration order của `HashSet` theo identity hash → không đảm bảo, không
  theo ID. `[CODE]`

**Wildcard**: `%` và `_` trong `apartmentNumber`/`roomNumber` không được escape,
nên hoạt động như SQL wildcard. `[CODE]` (JPA `like` + derived `Containing`).

**Errors**:

| Status | Body | Khi nào |
|---|---|---|
| 403 | empty | thiếu/sai token `[INFER]` |
| 500 | text/plain | `minArea`/`maxArea` non-numeric `[VERIFY]` |
| 500 | text/plain | resident thiếu / type/status null (qua convertToDto) |

**Go pitfalls**:

- `filterLogic=or` (lowercase) vẫn là OR; `filterLogic=foo` là AND.
- `floor=1` (số ít) bị bỏ qua hoàn toàn; phải dùng `floors=1`.
- `status=vacant` bị bỏ qua, không báo lỗi; kết quả AND có thể là tất cả.
- `type=PENTHOUSE` bị bỏ qua vì enum là `PENHOUSE`.
- OR rỗng phải trả `[]`, không phải tất cả.
- OR order không ổn định; không assert thứ tự.

### 5.3 `GET /api/apartments/floors`

Nguồn: `ApartmentAPIController#getAvailableFloors`.

**Success 200**: JSON array số nguyên, distinct, tăng dần:

```json
[1, 2, 15]
```

**Semantics**:

- Lấy floor của **tất cả** apartment, kể cả VACANT/RENT/OCCUPIED.
- `distinct().sorted()` dùng natural order.
- DB rỗng → `[]`.
- Có apartment `floor = null` → `NullPointerException` trong `sorted()` → 500.
  `[CODE]` `[VERIFY]` trên dữ liệu thật.

**Errors**: 403 (auth), 500 (null floor).

**Go pitfalls**: dùng `make([]int32, 0)` để trả `[]`; đừng trả `null`.

### 5.4 `POST /api/apartments/batch-update-status`

Nguồn: `ApartmentAPIController#batchUpdateStatus`.

**Auth**: `@PreAuthorize("hasAuthority('ROLE_ADMIN')")` nhưng method security
không được bật. Trên core thực tế chỉ authenticated. `[CODE]` `[VERIFY]`

`[DECISION]` Property enforce `ROLE_ADMIN` cho endpoint này. Đây là
**deviation có chủ đích** so với core (core thiếu `@EnableMethodSecurity`), cần
test riêng: ROLE_USER → 403, ROLE_ADMIN → 200.

**Request body**:

```json
{
  "ids": [1, 2],
  "status": "RENT"
}
```

- `ids`: JSON array number. Core đọc `Map<String,Object>` rồi cast
  `(List<Long>)`; Jackson thực tế tạo `Integer` cho số nhỏ. `[CODE]`
  Hibernate 6.5 có coercion `Integer -> Long`, nên có khả năng vẫn chạy; phải
  verify. `[VERIFY]`
- `status`: string, `ApartmentStatus.valueOf` exact uppercase.

**Success 200** — JSON:

```json
{
  "success": true,
  "message": "Đã cập nhật trạng thái cho 2 căn hộ",
  "updatedCount": 2
}
```

- `updatedCount` = số apartment `findAllById` trả về, không phải `ids.length`.
- ID không tồn tại bị bỏ qua; nếu tất cả không tồn tại → 200 với count 0.
- `Map.of` không đảm bảo thứ tự key.
- Không có `ORDER BY`, không đảm bảo thứ tự cập nhật.

**Errors** (`text/plain`):

| Status | Body |
|---|---|
| 400 | `Danh sách ID căn hộ không được trống` |
| 400 | `Trạng thái không được trống` |
| 400 | `Trạng thái không hợp lệ` |
| 400 | `Lỗi khi cập nhật trạng thái: <message>` (catch-all) |
| 403 | empty (auth `[INFER]`) |

**Side effects**:

- Set status trực tiếp cho từng apartment; không kiểm tra occupancy.
- Cho phép `OCCUPIED` khi không có resident, `VACANT` khi còn resident.
- Không tạo/xóa bill, không đổi `residentIds`.
- Không có transition rule.

**Go pitfalls**:

- Phải trả **400 text/plain**, không phải JSON `{error}`.
- Message phải khớp tiếng Việt (có dấu) nếu contract test so sánh.
- Không dùng `updatedCount = len(ids)`.
- `[DECISION]` Có enforce ROLE_ADMIN hay không.

### 5.5 `GET /api/admin/apartment-list`

Nguồn: `AdminListApartmentController#getAllApartments`.

**Auth**: ROLE_ADMIN (path rule).

**Success 200**: JSON array raw `Apartment`:

```json
[
  {
    "id": 3,
    "apartmentNumber": "A0003",
    "roomNumber": "201",
    "floor": 2,
    "area": 45.0,
    "status": "OCCUPIED",
    "billIds": [],
    "residentIds": [102, 103],
    "type": "STANDARD"
  }
]
```

**Semantics**:

- Không phải DTO; trả toàn bộ field entity, gồm `billIds`, `residentIds`.
- `billIds`/`residentIds` là `Set<Long>`; Jackson serialize thành array. Với
  entity đọc từ DB, collection rỗng là `[]`, không phải `null` (trừ trường hợp
  entity mới chưa flush).
- `type`/`status` có thể null ở endpoint này (không gọi `.name()`).
- Không `ORDER BY`, không phân trang.
- `billIds` thuộc billing; property v1 không sở hữu. `[DECISION]` Trả `[]` hay
  gọi billing.

**Errors**: 403 auth; 500 nếu lazy/element collection lỗi (hiếm).

### 5.6 `POST /api/admin/apartment-list/add-apartment`

Nguồn: `AdminListApartmentController#addApartment` +
`ApartmentService#saveApartment`.

**Auth**: ROLE_ADMIN.

**Request body** (`ApartmentDTO`):

```json
{
  "apartmentNumber": "A0006",
  "roomNumber": "103",
  "floor": 1,
  "area": 30.5,
  "status": "RENT",
  "type": "KIOT"
}
```

- **Không có `@Valid`**. Các annotation `@NotBlank`, `@NotNull`, `@Min(1)`,
  `@Min(10)`, `@UniqueNumber` không được kích hoạt. `[CODE]`
- `status` được deserialize nhưng `saveApartment` **không set**; entity mới dùng
  default `VACANT`. `[CODE]`
- Service set: `apartmentNumber`, `roomNumber`, `floor`, `area`, `type`.
- Không set `billIds`, `residentIds`.
- Field lạ (`id`, `billIds`, `residentIds`, ...) bị Jackson bỏ qua
  (`FAIL_ON_UNKNOWN_PROPERTIES` mặc định tắt). Frontend có gửi `id: 0`.
- `floor`/`area` có thể null; DB entity cho phép nullable. Nếu migration đặt NOT
  NULL thì thành 500.
- `apartmentNumber`/`roomNumber` null → DB not-null violation → 500.
- `apartmentNumber` trùng → unique violation → 500.
- `area` âm/0, `floor` 0/âm đều được chấp nhận (không validate).

**Success 201** — `text/plain`:

```text
Apartment created successfully
```

Không có `Location` header, không trả JSON, không trả entity.

**Errors**:

| Status | Body |
|---|---|
| 403 | empty (auth) |
| 500 | `Runtime Exception occurred: <Hibernate/SQL message>` khi vi phạm DB |
| 500 | `Runtime Exception occurred: ...` khi enum JSON sai `[VERIFY]` |

**Go pitfalls**:

- Nếu Go validate input và trả 400, đó là divergence. `[DECISION]` Có muốn giữ
  bug "không validate" của core không? Khuyến nghị: validate ở Go nhưng ghi rõ
  divergence, hoặc giữ 500 để parity tuyệt đối.
- Phải trả đúng 201 + chuỗi, không phải `{"message": ...}`.
- Phải bỏ qua `status` trong body; nếu Go set status từ body sẽ khác core.
- `type` null được phép; nhưng sau đó `GET /apartments/list` sẽ 500 vì
  `.name()`.

### 5.7 `GET /api/admin/apartment-list/residents/{apartmentId}`

Nguồn: `AdminListApartmentController#getResidentsByApartment`.

**Auth**: ROLE_ADMIN.

**Success 200**: JSON array raw `Resident`:

```json
[
  {
    "id": 102,
    "fullName": "Trần Thị Bình",
    "email": "binh.tran@example.com",
    "phone": "0901000002",
    "age": 29,
    "gender": "FEMALE",
    "apartmentNumbers": ["A0003"],
    "role": "RESIDENT",
    "status": "THUONGTRU"
  }
]
```

**Semantics**:

- Lấy apartment theo ID. Không thấy → **404 body `[]`**.
  `ResponseEntity.status(NOT_FOUND).body(Collections.emptySet())`.
- Nếu thấy: `new HashSet<>(apartment.getResidentIds())` rồi
  `residentService.findByIdIn(...)`.
- `residentIds` null → NPE → 500. Với dữ liệu JPA bình thường, set rỗng chứ
  không null.
- Resident ID không tồn tại trong bảng residents → bị bỏ qua (khác với
  `/apartments/list`).
- Trả `Set<Resident>`; thứ tự không đảm bảo.
- `apartmentNumbers` là `Set<String>` → JSON array, thứ tự không đảm bảo.
- `role` default `RESIDENT`; `status` có thể null; `age`/`gender`/`phone` có thể
  null.

**Errors**: 403; 404 `[]`; 500 NPE nếu set null.

**Go pitfalls**:

- 404 phải là `[]`, không phải `{"error": ...}` và không phải body rỗng.
- `apartmentNumbers` phải là array, không phải `"A0003"`.
- Không sort nếu muốn parity; nhưng contract test nên so sánh set.

### 5.8 `GET /api/admin/apartment-list/edit-apartment/{id}`

Nguồn: `AdminListApartmentController#getApartmentById`.

**Auth**: ROLE_ADMIN.

**Success 200**: raw `Apartment` (cùng schema 5.5), ví dụ
`contract/golden/admin-apartment-edit-3.json`.

**Errors**:

- Không tìm thấy → 404, **body rỗng** (`ResponseEntity.build()`), không JSON.
- `id` không phải số → `MethodArgumentTypeMismatchException` → có thể 500
  `text/plain` thay vì 400. `[VERIFY]`

**Go pitfalls**: đừng trả `{}` hay `null` cho 404; phải empty body.

### 5.9 `POST /api/admin/apartment-list/edit-apartment`

Nguồn: `AdminListApartmentController#updateApartment` +
`ApartmentService#updateApartment`.

**Auth**: ROLE_ADMIN.

**Request body**: raw `Apartment` entity:

```json
{
  "id": 3,
  "apartmentNumber": "A0003",
  "roomNumber": "201",
  "floor": 2,
  "area": 45.0,
  "status": "OCCUPIED",
  "type": "STANDARD"
}
```

**Semantics** `[CODE]`:

- Tìm apartment bằng **`apartmentNumber`**, không bằng `id`.
- `id` trong body bị bỏ qua.
- Chỉ update: `roomNumber`, `floor`, `area`, `status`.
- **Không update `type`** dù body có type.
- **Không update `apartmentNumber`** (nó là khóa tra cứu).
- Không update `billIds`, `residentIds`, `resident.apartmentNumbers`.
- `apartmentNumber` null hoặc không tồn tại → `getApartmentByNumber` trả null →
  NPE khi `apartment.setRoomNumber(...)` → 500.
- `roomNumber` null → DB not-null violation → 500 (nếu DB NOT NULL).
- `status` null → set null; sau đó `/apartments/list` NPE.
- Không có status transition rule; set thẳng.

**Success 200** — `text/plain`:

```text
Apartment updated successfully
```

**Errors**: 403; 500 `Runtime Exception occurred: ...` (NPE/DB).

**Go pitfalls**:

- Không update theo `id`; nếu Go làm vậy sẽ sửa nhầm căn hộ khi `id` và
  `apartmentNumber` không khớp.
- Không update `type`.
- Phải trả text/plain, không JSON.
- Nếu Go trả 404 khi không tìm thấy, khác core (core 500). `[DECISION]`

### 5.10 `DELETE /api/admin/apartment-list/delete/{id}`

Nguồn: `AdminListApartmentController#deleteApartment`.

**Auth**: ROLE_ADMIN.

**Success 204**: body rỗng.

**Semantics**:

- Gọi `apartmentRepository.deleteById(id)`.
- Spring Data JPA 3.4.5: `deleteById` = `findById(id).ifPresent(this::delete)`.
  ID không tồn tại → no-op, vẫn 204. `[CODE]` (đọc source library)
  `[VERIFY]` trên core runtime.
- Hibernate xóa các dòng element collection `apartment_bills`,
  `apartment_residents` khi xóa entity. `[INFER]`
- Không xóa bill thật (billing), không cập nhật `Resident.apartmentNumbers`,
  không đổi status resident.
- Nếu property DB có FK từ `apartment_occupancies` sang `apartments` không
  `ON DELETE CASCADE`, Go phải xóa occupancy trước trong cùng transaction; nếu
  không sẽ 500.

**Errors**: 403; 500 nếu FK/DB lỗi; `id` sai kiểu có thể 500/400 `[VERIFY]`.

**Go pitfalls**:

- 204 phải không có body.
- `[DECISION]` ID không tồn tại: core 204 (no-op). Go trả 404 sẽ khác.
- Phải dọn occupancy; không đụng resident_projection.

## 6. Filter semantics — bảng tóm tắt

| Input | AND | OR |
|---|---|---|
| Không filter | tất cả | `[]` |
| `status=VACANT\|RENT` | status IN (...) | status IN (...) |
| `status=vacant` | bỏ qua status → tất cả | bỏ qua → `[]` |
| `status=VACANT\|BAD` | chỉ VACANT | chỉ VACANT |
| `floors=1\|2` | floor IN (1,2) | floor IN (1,2) |
| `floors=abc` | bỏ qua floor | bỏ qua → `[]` |
| `minArea=30&maxArea=50` | 30 ≤ area ≤ 50 | area ≥ 30 **hoặc** area ≤ 50 |
| `apartmentNumber=a000` | substring, ignore case | substring, ignore case |
| `filterLogic=OR` | - | OR |
| `filterLogic=or` | - | OR |
| `filterLogic=foo` | AND | - |
| Kết quả trùng | không (một query) | dedup theo identity/OSIV `[VERIFY]` |
| Thứ tự | DB order, không đảm bảo | HashSet order, không đảm bảo |

## 7. Status transition, occupancy và `firstOccupancy`

Các endpoint public ở trên **không** tạo/xóa occupancy. Chúng chỉ set status
trực tiếp (batch, edit) hoặc đọc occupancy (list, residents). Side effect
occupancy nằm ở luồng identity/admin user edit gọi
`ApartmentService.updateResident` / `deleteResident`, và sẽ được Property v1
cung cấp qua internal API (`/internal/v1/apartments/{id}/occupants`).

### 7.1 Thêm resident

Nguồn: `ApartmentService#updateResident(Set<String>, Resident)`.

Với từng apartment number:

1. `residentIds` null → tạo `HashSet` mới.
2. `isFirstResident = residentIds.isEmpty()` **trước** khi add.
3. Add `resident.getId()`.
4. Nếu `isFirstResident` và status hiện tại `VACANT` → set `RENT`.
5. Save apartment.
6. Nếu `isFirstResident`:
   - Nếu status (sau bước 4) là `RENT` → tạo bill tiền thuê:
     `amount = area * apartmentPricePerM2`.
   - Luôn tạo bill dịch vụ: `amount = area * serviceFeePerM2`.
   - Luôn tạo bill quản lý: `amount = area * 7000`.
   - Bill type `FIXED_COST`, `UNPAID`, due date = hôm nay + 10 ngày.
   - Gắn bill ID vào `apartment.billIds` và gửi notification.

Lưu ý:

- Nếu apartment đã `RENT` nhưng `residentIds` rỗng, `isFirstResident=true`,
  không đổi status nhưng vẫn tạo bill.
- Nếu apartment `OCCUPIED` và `residentIds` rỗng, first=true, không đổi status,
  vẫn tạo bill service/management.
- Nếu resident đã có trong set, first=false, không đổi status, không tạo bill.
- `apartmentNumber` không tồn tại → NPE.
- `area` null → NPE khi tính bill.

### 7.2 Xóa resident

Nguồn: `ApartmentService#deleteResident`.

1. Xóa resident ID khỏi `residentIds`.
2. Nếu set rỗng và status `RENT` → `VACANT`.
3. Nếu status `OCCUPIED` → **không** đổi, dù hết cư dân.
4. Không hủy/xóa bill đã tạo.
5. Save apartment.

### 7.3 `firstOccupancy`

Core **không trả** field `firstOccupancy` trong bất kỳ endpoint public nào.
README Property quy định internal API `POST /internal/v1/apartments/{id}/occupants`
trả `firstOccupancy=true` để orchestrator gọi billing, thay vì Property tự tạo
bill. Đây là **thiết kế đích**, không phải hành vi core hiện tại.

`[DECISION]` Property phải định nghĩa:

- `firstOccupancy = true` khi occupancy active đầu tiên được tạo (set trước đó
  rỗng).
- Status transition: VACANT → RENT khi first occupancy; có cho phép
  OCCUPIED → RENT? Core không làm vậy.
- Khi xóa occupancy cuối: RENT → VACANT; OCCUPIED giữ nguyên (theo core) hay
  cũng → VACANT? Cần chốt.
- Không tạo bill trong Property.

## 8. Data ownership và các quyết định cần chốt

Nguồn: `services/property/README.md`.

| Dữ liệu | Owner | Ảnh hưởng contract |
|---|---|---|
| `apartments` | property | source of truth |
| `apartment_occupancies` | property | thay `apartment_residents` + `resident_apartment_numbers` |
| `resident_projection` | property (read-only sync) | cung cấp `residentName`, `ResidentView` |
| `residents` gốc | identity | property không ghi |
| `bills`, `apartment_fee_units` | billing | property không ghi; `billIds` chỉ là shape |
| `notifications` | notification | property không ghi |

### 8.1 `billIds`

Core trả `billIds` trong raw `Apartment` (admin list/edit). Property v1 không
sở hữu billing. Lựa chọn:

1. Trả `[]` — giữ shape, không phụ thuộc billing. Fixture hiện tại dùng cách này.
2. Gọi billing để lấy IDs — đúng dữ liệu nhưng thêm coupling/latency.
3. Bỏ field — **không** được, vì phá contract frontend/entity.

`[DECISION]` Chọn 1 cho v1; ghi rõ trong README.

### 8.2 Resident projection thiếu

Core 500. Property có thể:

1. Giữ 500 để parity.
2. Skip resident thiếu, log/metric, trả các tên còn lại.
3. Trả `residentName` chỉ gồm projection có sẵn, không lỗi.

Nếu chọn 2/3, phải ghi rõ divergence và test riêng. Seed contract luôn đủ
resident nên fixture không đổi.

### 8.3 `type` null

Core list/filter 500. Property có thể:

1. Giữ nguyên: nếu `type` null → 500.
2. Fallback `STANDARD` hoặc trả null → khác core.
3. Không cho tạo apartment type null (validate) → ngăn từ đầu.

`[DECISION]` Khuyến nghị validate `type` bắt buộc ở write path, nhưng vẫn phải
xử lý dữ liệu cũ null.

### 8.4 Ordering

Core không `ORDER BY`. Fixture giả định `id ASC` cho dễ đọc/so sánh. Property
nên thêm `ORDER BY id ASC` để ổn định, nhưng đó là **quyết định**, không phải
hành vi core. Contract test nên sort theo `id` trước khi so sánh, trừ khi muốn
khóa hành vi DB.

### 8.5 OR duplicates

Nếu OSIV tắt hoặc query trả instance khác nhau, core OR có thể trả trùng. Property
nên dedup theo `id` (hành vi ổn định hơn). Ghi rõ divergence nếu core thực tế
dedup nhờ OSIV.

### 8.6 Error format

`internal/platform/errors.go` của Go trả `{"error": "..."}`. Không dùng cho
public API này. Core trả:

- `text/plain` cho batch/add/edit/runtime errors.
- `[]` cho 404 residents.
- Spring JSON cho lỗi framework.

Nếu muốn đồng bộ nội bộ, chỉ dùng `{error}` cho internal API hoặc endpoint mới,
không dùng cho 10 endpoint public.

## 9. Checklist verify với core thật

Chạy core với PostgreSQL sạch + `contract/seed.sql`, login admin/user, sau đó:

### 9.1 Shape và format

- [ ] `GET /api/apartments/list` so khớp `golden/apartments-list.json` (sort theo
      id trước khi so).
- [ ] `area` trả `20.0`, `25.5`, `68.75`, `120.0` — kiểm tra raw body, không chỉ
      parse số.
- [ ] `residentName` A0001 là `""`, A0003 là `"Trần Thị Bình, Lê Văn Cường"`.
- [ ] `GET /api/apartments/floors` trả `[1,2,15]`.
- [ ] `GET /api/admin/apartment-list` có `billIds: []`, `residentIds: [102,103]`.
- [ ] `GET /api/admin/apartment-list/residents/3` trả array 2 resident, có
      `apartmentNumbers: ["A0003"]`.
- [ ] `GET /api/admin/apartment-list/residents/999` trả 404 body `[]`.
- [ ] `GET /api/admin/apartment-list/edit-apartment/999` trả 404 body rỗng.

### 9.2 Filter

- [ ] `?status=VACANT|RENT&floors=1|2` → id 1,2,4.
- [ ] `?status=vacant` → tất cả (AND), không lỗi.
- [ ] `?type=PENTHOUSE` → tất cả (AND), vì sai enum.
- [ ] `?filterLogic=OR` không filter → `[]`.
- [ ] `?filterLogic=or&apartmentNumber=A0001&status=OCCUPIED` → id 1,3.
- [ ] `?minArea=30&maxArea=50&filterLogic=OR` → kiểm tra union, không phải range.
- [ ] `?floor=1` → bị bỏ qua (không lọc).
- [ ] `?minArea=abc` → xác nhận 400 hay 500 và body.
- [ ] `?floors=abc` → không lỗi, bỏ filter.

### 9.3 DTO edge cases

- [ ] Tạo apartment `type=null`, gọi list → xác nhận 500 NPE.
- [ ] Update apartment set `status=null`, gọi list → xác nhận 500 NPE.
- [ ] Xóa resident projection 101, gọi list → xác nhận 500
      `Resident not found`.
- [ ] Apartment có `floor=null`, gọi `/floors` → xác nhận 500.

### 9.4 Write paths

- [ ] `POST /add-apartment` với `status=RENT` → DB lưu `VACANT`; response 201
      text đúng.
- [ ] `POST /add-apartment` thiếu `apartmentNumber` → xác nhận 500 (không 400).
- [ ] `POST /add-apartment` trùng number → xác nhận 500 và body.
- [ ] `POST /edit-apartment` đổi `type` → DB không đổi type.
- [ ] `POST /edit-apartment` với `apartmentNumber` không tồn tại → 500 NPE.
- [ ] `POST /edit-apartment` chỉ gửi `id` (không number) → 500 NPE.
- [ ] `DELETE /delete/999` → xác nhận 204 hay 500.
- [ ] `DELETE /delete/3` → occupancy rows bị xóa; resident 102/103 vẫn còn
      trong identity; `resident_projection` không đổi.

### 9.5 Batch và auth

- [ ] Token ROLE_USER gọi `POST /batch-update-status` → xác nhận **200** (do
      `@PreAuthorize` không hoạt động) hay 403.
- [ ] Token ROLE_USER gọi `/api/admin/apartment-list` → 403.
- [ ] Không token gọi `/api/apartments/list` → xác nhận 403 (không 401).
- [ ] Token sai/hết hạn → xác nhận 403 body rỗng.
- [ ] Batch `ids=[1,2]` → xác nhận chạy được; nếu 400, ghi lại message
      `Lỗi khi cập nhật trạng thái: ...`.
- [ ] Batch `ids=[999]` → 200, `updatedCount: 0`.
- [ ] Batch `status=vacant` → 400 `Trạng thái không hợp lệ`.
- [ ] Batch `ids=[]` → 400 `Danh sách ID căn hộ không được trống`.

### 9.6 JSON error framework

- [ ] Gọi route không tồn tại `/api/nope` → ghi lại JSON default (có
      `timestamp/status/error/path`).
- [ ] Gửi JSON sai cú pháp vào `/add-apartment` → xác nhận 400 JSON hay 500
      text.
- [ ] Gửi `status` sai enum trong body `/add-apartment` → xác nhận status/body.

## 10. Những điểm không được tự ý đổi khi viết Go

1. Không đổi path, method, query param name (`floors`, không phải `floor`).
2. Không bọc response trong `{data: ...}`.
3. Không đổi `text/plain` thành JSON cho add/edit success và lỗi handler; batch
   success là `application/json`.
4. Không đổi 404 residents từ `[]` sang error object.
5. Không đổi enum casing hoặc `PENHOUSE` → `PENTHOUSE`.
6. Không trả `null` cho array; luôn `[]`.
7. Không trả `20` cho `area` nếu contract test so sánh lexical; dùng `20.0`.
8. Không update apartment theo `id` ở endpoint edit; dùng `apartmentNumber`.
9. Không set `status` từ body khi tạo apartment; luôn `VACANT`.
10. Không tự tạo bill trong Property; dùng `firstOccupancy` + orchestrator.

## 11. Internal API (Property v1 — không có trong core)

Contract đầy đủ: `api/internal-openapi.yaml`.

Đây là API **thiết kế mới** cho các service nội bộ (billing, reporting,
identity/orchestrator), không trích xuất từ core. Không đưa các route này vào
Ingress/Gateway public.

### 11.1 Bảo mật và phạm vi

- Security scheme `internalToken`: header `X-Internal-Token`, giá trị từ
  `PROPERTY_INTERNAL_TOKEN`.
- Chỉ gọi qua ClusterIP Service + NetworkPolicy/service mesh. Không CORS, không
  JWT user, không expose qua ingress.
- Nếu `PROPERTY_INTERNAL_TOKEN` rỗng, không được deploy route internal ra ngoài;
  property có thể từ chối toàn bộ internal request (tùy implementation, cần
  thống nhất với T5).

### 11.2 Danh sách operation

| Method | Path | Ý nghĩa |
|---|---|---|
| GET | `/internal/v1/apartments` | Danh sách toàn bộ apartment, `ORDER BY id` |
| GET | `/internal/v1/apartments/{id}` | Apartment theo ID |
| GET | `/internal/v1/apartments/by-number/{number}` | Apartment theo number |
| GET | `/internal/v1/apartments/{id}/occupants` | Occupant ACTIVE |
| POST | `/internal/v1/apartments/{id}/occupants` | Gán resident, trả `firstOccupancy` |
| DELETE | `/internal/v1/apartments/{id}/occupants/{residentId}` | Kết thúc occupancy |
| GET | `/internal/v1/residents/{id}/apartments` | Apartment của resident |
| PUT | `/internal/v1/residents/{id}/apartments` | Full-set sync apartment numbers |
| POST | `/internal/v1/residents/{id}/apartments/{apartmentNumber}/billing-complete` | Đánh dấu first occupancy đã được billing |
| PUT | `/internal/v1/residents/{id}/projection` | Upsert projection |
| DELETE | `/internal/v1/residents/{id}/projection` | Xóa projection, 204 |

### 11.3 Idempotency

- `POST .../occupants`: idempotent theo `(apartmentId, residentId)`. Gọi lại →
  `firstOccupancy=false`, status hiện tại. `requestId` là dedupe/audit key tùy
  chọn.
- `DELETE .../occupants/{residentId}`: idempotent. Gọi lại khi không còn ACTIVE →
  `becameVacant=false`, status hiện tại.
- `PUT .../apartments`: full-set sync, không phải append. Gửi lại cùng set → các
  array `added`/`removed`/`firstOccupancyApartmentNumbers` rỗng, nhưng
  `firstOccupancy` vẫn trả các occupancy còn `PENDING`.
- `POST .../billing-complete`: idempotent, 204 kể cả khi đã `DONE`; 404 khi
  resident không có occupancy ACTIVE tại apartment.
- `PUT .../projection`: upsert idempotent.
- `DELETE .../projection`: idempotent, 204 kể cả khi không tồn tại.

### 11.4 Data ownership

- Property **không ghi** bảng `residents` gốc. `resident_projection` chỉ là read
  model từ identity.
- `apartment_occupancies` là source of truth cho quan hệ cư dân-căn hộ.
- Billing vẫn sở hữu bill/fee; property không tạo bill.

### 11.5 `firstOccupancy` và status transition

- `firstOccupancy=true` khi POST occupant tạo occupancy ACTIVE đầu tiên của
  apartment.
- Khi first occupancy: nếu apartment `VACANT` → `RENT`; các status khác giữ
  nguyên (theo core).
- `apartment_occupancies.billing_status` là tín hiệu bền vững: first occupancy
  được tạo với `PENDING`, second occupant trở đi và dữ liệu cũ/seed là `DONE`.
- `firstOccupancy` của PUT sync liệt kê **mọi** occupancy ACTIVE còn `PENDING`
  của resident (kèm `occupancyId`, sắp theo apartment ID), nên retry sau khi
  billing fail vẫn thấy apartment cần tạo bill.
- `firstOccupancyApartmentNumbers` chỉ liệt kê first occupancy tạo trong lần sync
  hiện tại; giữ cho tương thích.
- Sau khi billing thành công, gọi `billing-complete` để chuyển `PENDING` → `DONE`;
  sync thường không bao giờ reset `DONE` về `PENDING`.
- Orchestrator dùng các tín hiệu này để gọi billing; **property không tạo bill**.
- Khi remove occupant cuối: `becameVacant=true` chỉ nếu status `RENT` → `VACANT`;
  `OCCUPIED` giữ nguyên (theo core).

### 11.6 Error format

Internal API dùng JSON `{"error":"..."}` (khác public API). Các status dự kiến:
`400`, `401`, `404`, `500`. OpenAPI internal là nguồn chi tiết.

### 11.7 Liên hệ với public API

- `GET /api/apartments/list` đọc `resident_projection` để tạo `residentName`.
- `GET /api/admin/apartment-list/residents/{id}` đọc occupancy active + projection.
- Khi projection thiếu, public API cần quyết định 500 (core parity) hay skip;
  xem mục 8.2.
- `billIds` vẫn là dữ liệu billing; property trả `[]` ở public API v1.
