# Hướng dẫn cấu hình & triển khai Kubernetes (`qlnt-platform`)

## 1. Tổng quan kiến trúc

```text
FrontEnd (SPA)
   │
   ▼  (Port 9090 - LoadBalancer / Ingress)
api-gateway
   ├──► orchestrator-service (8085) ──► Điều phối Saga & gộp dữ liệu
   ├──► auth-user-service    (8081) ──► MySQL (auth_user_db) + Redis
   ├──► apartment-service    (8082) ──► MySQL (apartment_db)
   ├──► billing-service      (8083) ──► MySQL (billing_db)
   └──► notification-service (8084) ──► MySQL (notification_db)
```

- **Service Discovery:** Dùng **Kubernetes `Service` + CoreDNS** có sẵn (không dùng Eureka). Các service gọi nhau bằng tên DNS nội bộ (ví dụ `http://apartment-service:8082`).

---

## 2. Ý nghĩa từng file cấu hình trong `k8s/`

### a. Hạ tầng nền (`k8s/base/`)
- **`mysql.yaml`**:
  - `ConfigMap (mysql-init-sql)`: Tự động tạo 4 database riêng (`auth_user_db`, `apartment_db`, `billing_db`, `notification_db`) khi MySQL khởi động lần đầu.
  - `Deployment (mysql)`: Chạy container `mysql:8.0` với `MYSQL_ROOT_PASSWORD=1`.
  - `Service (mysql)`: Mở cổng `3306` nội bộ trong cluster để các service gọi tới qua host `mysql`.
- **`redis.yaml`**:
  - `Deployment (redis)` & `Service (redis)`: Chạy `redis:7-alpine` ở cổng `6379` nội bộ cho `auth-user-service` lưu OTP.

### b. Các Microservice (`k8s/services/`)
Mỗi file YAML gồm 2 phần:
- **`Deployment`**: Khai báo số lượng Pod (`replicas: 1`), tên Docker image (`bluemoon/<tên-service>:latest`), `imagePullPolicy: IfNotPresent` (ưu tiên dùng image local trên Docker Desktop), và cổng container (`containerPort`).
- **`Service`**: Tạo địa chỉ mạng ổn định & cân bằng tải giữa các Pod:
  - `api-gateway.yaml`: Dùng `type: LoadBalancer` để mở cổng `9090` ra ngoài cho `FrontEnd/` gọi vào.
  - `orchestrator-service.yaml`, `auth-user-service.yaml`, `apartment-service.yaml`, `billing-service.yaml`, `notification-service.yaml`: Dùng `ClusterIP` mặc định (chỉ giao tiếp nội bộ trong cluster).

---

## 3. Hướng dẫn chạy từng bước (Step-by-Step)

### Cách A: Chạy trên Docker Desktop Kubernetes (Local)
1. **Bật Kubernetes:** Mở Docker Desktop → *Settings → Kubernetes → tích Enable Kubernetes → Apply & Restart*.
2. **Chọn đúng context:**
   ```powershell
   kubectl config use-context docker-desktop
   ```
3. **Build 6 Docker images:**
   ```powershell
   docker build -t bluemoon/api-gateway:latest ./services/api-gateway
   docker build -t bluemoon/orchestrator-service:latest ./services/orchestrator-service
   docker build -t bluemoon/auth-user-service:latest ./services/auth-user-service
   docker build -t bluemoon/apartment-service:latest ./services/apartment-service
   docker build -t bluemoon/billing-service:latest ./services/billing-service
   docker build -t bluemoon/notification-service:latest ./services/notification-service
   ```
4. **Deploy lên Kubernetes:**
   ```powershell
   kubectl apply -f k8s/base/ -f k8s/services/
   ```
5. **Kiểm tra trạng thái Pod:**
   ```powershell
   kubectl get pods
   ```
   Đảm bảo cả 8/8 Pod đều ở trạng thái `1/1 Running`.

### Cách B: Triển khai lên Rancher RKE2 (Server của nhóm)
1. **Push image lên Registry** (Docker Hub hoặc `ghcr.io`), sau đó cập nhật lại tên `image:` trong `k8s/services/*.yaml`.
2. **Trỏ `kubectl` vào cluster RKE2** bằng file `kubeconfig` từ Rancher UI, rồi chạy:
   ```powershell
   kubectl apply -f k8s/base/ -f k8s/services/
   ```
3. **Expose `api-gateway`:** Nếu RKE2 chưa cấu hình `LoadBalancer` (MetalLB), đổi `type: LoadBalancer` trong `k8s/services/api-gateway.yaml` sang `NodePort` hoặc tạo thêm `Ingress` trỏ vào `api-gateway:9090`.
