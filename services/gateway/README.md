# gateway — API Gateway / BFF

## Vai trò

Cửa ngõ duy nhất cho frontend gọi vào backend.

## Nhiệm vụ chính

- Route request tới service phù hợp.
- Xác thực JWT trước khi forward request.
- CORS.
- Rate limiting.
- Logging, tracing, request ID.
- Có thể aggregate dữ liệu cho frontend (BFF).

## Không làm

- Không chứa nghiệp vụ hóa đơn/căn hộ/user.
- Không sở hữu database nghiệp vụ.
- Không thay thế Ingress; Ingress lo TLS/host, gateway lo routing nghiệp vụ.

## API dự kiến

```text
/api/auth/**        -> identity
/api/apartments/**  -> property
/api/bills/**       -> billing
/api/notifications/** -> notification
/api/reports/**     -> reporting
```

## Ghi chú

Chỉ cần thêm gateway khi số service tăng hoặc cần auth/rate-limit tập trung.
Giai đoạn đầu có thể cho Ingress route trực tiếp tới `core`.
