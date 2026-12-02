# Apps

Thư mục này chứa các ứng dụng phía người dùng.

```text
apps/
└── web/          # React frontend hiện tại
```

Tương lai có thể thêm:

```text
apps/admin/       # trang quản trị riêng
apps/mobile/      # mobile app
```

Frontend không gọi trực tiếp pod/service nội bộ. Trình duyệt gọi qua
Ingress/LoadBalancer bằng domain công khai.
