# billing — Bill & Payment Service

## Vai trò

Quản lý hóa đơn, khoản thu, thanh toán và mã QR.

## Nhiệm vụ chính

- Tạo hóa đơn hàng tháng.
- Quản lý khoản thu/contribution.
- Tính tiền theo căn hộ/hợp đồng.
- Quản lý trạng thái hóa đơn: chưa thanh toán, đã thanh toán, quá hạn.
- Tạo mã QR thanh toán.
- Tích hợp SePay/VNPay/MoMo nếu cần.
- Ghi nhận giao dịch thanh toán.
- Gửi sự kiện `bill.created`, `bill.paid` cho service khác.

## Dữ liệu sở hữu

- `bills`
- `contributions`
- `payments`
- `payment_transactions`
- `qr_codes`

## Không làm

- Không quản lý tài khoản người dùng.
- Không quản lý căn hộ/hợp đồng.
- Không gửi email trực tiếp; gọi `notification`.

## API dự kiến

```text
GET  /api/bills
POST /api/bills
POST /api/bills/{id}/pay
POST /api/payments/process
POST /api/webhook/sepay
```

## Ghi chú

Đây là service cần idempotency và transaction cẩn thận nhất. Không xử lý thanh
toán trùng.
