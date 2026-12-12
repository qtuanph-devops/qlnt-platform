package com.example.demo.billingclient;

import com.example.demo.billingclient.dto.BillSnapshot;
import com.example.demo.billingclient.dto.FeeUnitSnapshot;
import com.example.demo.billingclient.dto.FirstOccupancyResult;

import java.util.List;

/**
 * Client cho internal API của Billing service.
 *
 * <p>Mọi request gửi header {@code X-Internal-Token}; API này chỉ dùng cho
 * traffic service-to-service trong cluster, không expose qua ingress.</p>
 *
 * <p>Quy ước lỗi:</p>
 * <ul>
 *   <li>HTTP 404 &rarr; {@link BillingNotFoundException}.</li>
 *   <li>HTTP 409 &rarr; {@link BillingConflictException} (ví dụ bill đã
 *       {@code PAID}).</li>
 *   <li>4xx/5xx khác hoặc lỗi transport &rarr; {@link BillingClientException}
 *       (có status/body nếu là response lỗi).</li>
 * </ul>
 *
 * <p>Các method ghi đều idempotent theo {@code requestId}; client không tự
 * retry để tránh che giấu lỗi nghiệp vụ.</p>
 */
public interface BillingClient {

    /**
     * Tạo bộ bill khởi tạo cho căn hộ khi có người ở lần đầu. Idempotent theo
     * {@code requestId}: gọi lại cùng request trả {@code created=false} kèm bộ
     * bill đã tạo trước đó.
     *
     * @param apartmentNumber mã căn hộ, không được null/rỗng
     * @param requestId       dedupe/audit key, không được null/rỗng
     * @throws BillingClientException nếu Billing trả lỗi hoặc không kết nối
     *                                được
     */
    FirstOccupancyResult createFirstOccupancyBills(String apartmentNumber, String requestId);

    /**
     * Danh sách bill của căn hộ, lọc theo status nếu có.
     *
     * @param apartmentNumber mã căn hộ, không được null/rỗng
     * @param statuses        {@code UNPAID} và/hoặc {@code PAID}; null hoặc
     *                        rỗng nghĩa là không lọc
     * @throws BillingClientException nếu Billing trả lỗi hoặc không kết nối
     *                                được
     */
    List<BillSnapshot> listBillsByApartment(String apartmentNumber, List<String> statuses);

    /**
     * Lấy bill theo ID.
     *
     * @throws BillingNotFoundException nếu không tồn tại
     * @throws BillingClientException    nếu Billing trả lỗi khác hoặc không kết
     *                                   nối được
     */
    BillSnapshot getBill(long id);

    /**
     * Danh sách bill theo payment reference code.
     *
     * @throws BillingClientException nếu Billing trả lỗi hoặc không kết nối
     *                                được
     */
    List<BillSnapshot> listBillsByReference(String referenceCode);

    /**
     * Xác nhận thanh toán thủ công cho bill. Idempotent theo {@code requestId}
     * ở phía Billing.
     *
     * @param id           ID bill
     * @param requestId    dedupe/audit key, không được null/rỗng
     * @param confirmedBy  người xác nhận; Billing mặc định {@code internal} nếu
     *                     null/rỗng
     * @throws BillingNotFoundException nếu bill không tồn tại
     * @throws BillingConflictException nếu bill đã {@code PAID}
     * @throws BillingClientException    nếu Billing trả lỗi khác hoặc không kết
     *                                   nối được
     */
    BillSnapshot confirmManualPayment(long id, String requestId, String confirmedBy);

    /**
     * Lấy singleton fee unit.
     *
     * @throws BillingClientException nếu Billing trả lỗi hoặc không kết nối
     *                                được
     */
    FeeUnitSnapshot getFeeUnit();
}
