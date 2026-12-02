# property — Apartment & Rental Service

## Vai trò

Quản lý tài sản: căn hộ, phòng, hợp đồng thuê, phương tiện.

## Nhiệm vụ chính

- CRUD căn hộ/apartment.
- CRUD phòng/room.
- Quản lý hợp đồng thuê.
- Quản lý cư dân thuộc căn hộ.
- Quản lý phương tiện/parking.
- Quản lý trạng thái căn hộ: trống, đang thuê, bảo trì.
- Cung cấp thông tin căn hộ cho service `billing`.

## Dữ liệu sở hữu

- `apartments`
- `rooms`
- `rentals`
- `parking_lots`
- `apartment_residents`

## Không làm

- Không tạo hóa đơn.
- Không xử lý thanh toán.
- Không quản lý tài khoản đăng nhập.

## API dự kiến

```text
GET  /api/apartments
POST /api/apartments
GET  /api/apartments/{id}
GET  /api/rentals
POST /api/rentals
```

## Ghi chú

`billing` chỉ lấy thông tin căn hộ/hợp đồng qua API của `property`, không đọc
trực tiếp database.
