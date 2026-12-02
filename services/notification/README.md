# notification — Notification Service

## Vai trò

Gửi thông báo và email cho người dùng.

## Nhiệm vụ chính

- Gửi OTP qua email.
- Gửi email hóa đơn, nhắc thanh toán.
- Gửi thông báo hệ thống.
- Quản lý template email/thông báo.
- Retry khi gửi thất bại.
- Ghi log trạng thái gửi.

## Dữ liệu sở hữu

- `notifications`
- `notification_templates`
- `notification_logs`

## Không làm

- Không quản lý user.
- Không tạo hóa đơn.
- Không quyết định nghiệp vụ; chỉ nhận yêu cầu/sự kiện và gửi.

## API dự kiến

```text
POST /api/notifications/email
POST /api/notifications/otp
GET  /api/notifications
```

## Ghi chú

Có thể nhận sự kiện từ `billing` như `bill.created`, `bill.paid` để gửi email.
