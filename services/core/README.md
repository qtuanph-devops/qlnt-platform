# core — Monolith hiện tại

Đây là backend Spring Boot hiện tại của QuanLyPhongTro.

## Vai trò

Trong giai đoạn hiện tại, `core` chứa toàn bộ nghiệp vụ:

- Đăng ký, đăng nhập, JWT, phân quyền.
- Quản lý người dùng, cư dân.
- Quản lý căn hộ, phòng, hợp đồng thuê.
- Hóa đơn, khoản thu, thanh toán.
- Thông báo, gửi mail OTP.
- Xuất báo cáo, thống kê.

## Nhiệm vụ khi còn là monolith

- Giữ API hiện tại hoạt động ổn định.
- Tổ chức code theo domain để dễ tách:
  - `identity`
  - `property`
  - `billing`
  - `notification`
  - `reporting`
- Không thêm phụ thuộc chéo lung tung giữa các domain.
- Tách cấu hình/secret ra khỏi source code.

## Tương lai

`core` sẽ được tách dần thành các service trong cùng thư mục `services/`.
Sau khi tách xong, `core` có thể:

- Trở thành BFF/API Gateway.
- Hoặc bị loại bỏ nếu mọi domain đã được tách.

## Chạy local

```bash
cd services/core
./mvnw spring-boot:run
```
