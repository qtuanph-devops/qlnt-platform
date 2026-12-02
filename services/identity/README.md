# identity — Auth & User Service

## Vai trò

Quản lý danh tính, xác thực và thông tin người dùng/cư dân.

## Nhiệm vụ chính

- Đăng ký, đăng nhập, đăng xuất.
- Phát hành và xác thực JWT.
- Quản lý role/permission: `ADMIN`, `USER`, ...
- Quản lý hồ sơ người dùng, cư dân.
- OTP qua email cho đăng ký/quên mật khẩu.
- Đổi mật khẩu, reset mật khẩu.
- Quản lý trạng thái kích hoạt tài khoản.

## Dữ liệu sở hữu

- `users`
- `residents`
- `roles` / `permissions`
- OTP cache hoặc bảng OTP
- Refresh token (nếu có)

## Không làm

- Không quản lý căn hộ, hợp đồng.
- Không tạo hóa đơn.
- Không gửi thông báo nghiệp vụ ngoài OTP/auth.

## API dự kiến

```text
POST /api/auth/login
POST /api/auth/register
POST /api/auth/forgot-password
POST /api/auth/reset-password
GET  /api/users/me
```

## Ghi chú

Khi tách khỏi `core`, các service khác xác thực JWT bằng public key hoặc gọi
`identity` để kiểm tra token.
