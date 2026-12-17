# Services

Thư mục này chứa backend services.

Hiện tại:

```text
services/
├── core/          # Spring Boot monolith hiện tại
├── property/      # Go/Gin Property service (v1, chưa cutover)
└── billing/       # Go/Gin Billing service (v1, chưa cutover)
```

Tương lai, mỗi service sẽ là một repository riêng:

```text
quanlyphongtro-core/
quanlyphongtro-identity/
quanlyphongtro-property/
quanlyphongtro-billing/
quanlyphongtro-notification/
quanlyphongtro-reporting/
quanlyphongtro-gateway/
```

Các thư mục `identity`, `notification`, `reporting`, `gateway` hiện chỉ là
placeholder + README. `property` và `billing` đã có code v1 nhưng chưa cutover
traffic khỏi core.

## Nguyên tắc

- Mỗi service sở hữu dữ liệu của mình, không đọc/ghi trực tiếp database của
  service khác.
- Giao tiếp qua HTTP API hoặc message/event.
- Mỗi service có một Helm chart, một CI, một ArgoCD Application.
- Trong Kubernetes, service gọi nhau qua DNS nội bộ:
  `http://<service>.<namespace>.svc.cluster.local:<port>`.
- Frontend không gọi trực tiếp service nội bộ; frontend gọi qua Ingress/API
  Gateway.

## Lộ trình tách

1. Giữ `core` là monolith, tổ chức package theo domain.
2. Tách `identity` trước vì ít phụ thuộc.
3. Tách `property`, `billing`, `notification`.
4. Thêm `gateway` khi số lượng service tăng.
5. Chuyển từng service sang repo riêng, chart riêng, CI riêng.
