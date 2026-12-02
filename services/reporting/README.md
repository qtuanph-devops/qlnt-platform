# reporting — Reporting Service

## Vai trò

Tổng hợp dữ liệu, thống kê và xuất báo cáo.

## Nhiệm vụ chính

- Thống kê doanh thu, hóa đơn, căn hộ.
- Xuất Excel/PDF.
- Báo cáo theo tháng/quý/năm.
- Dashboard số liệu tổng hợp.
- Cung cấp API read-only cho admin.

## Dữ liệu sở hữu

- Báo cáo đã tạo.
- Dữ liệu tổng hợp/cache.
- File export.

## Không làm

- Không sở hữu dữ liệu gốc của user/apartment/bill.
- Không sửa dữ liệu nghiệp vụ.
- Chỉ đọc qua API/event hoặc data warehouse.

## API dự kiến

```text
GET /api/reports/revenue
GET /api/reports/apartments
GET /api/admin/export/bills
GET /api/export/apartments
```

## Ghi chú

Ban đầu có thể giữ trong `core`. Khi tách, nên dùng read model riêng hoặc
event-driven để tránh gọi quá nhiều service.
