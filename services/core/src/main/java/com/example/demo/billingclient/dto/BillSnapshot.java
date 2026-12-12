package com.example.demo.billingclient.dto;

import com.fasterxml.jackson.annotation.JsonIgnoreProperties;

import java.math.BigDecimal;
import java.time.LocalDate;
import java.time.LocalDateTime;

/**
 * Snapshot của bill trả bởi internal API Billing.
 *
 * <p>Contract: {@code GET /internal/v1/bills/{id}} và các response bill trong
 * {@code /internal/v1/bills}. Các field {@code dueDate}, {@code description},
 * {@code qrCodeUrl}, {@code transactionId}, {@code lastCheckTime},
 * {@code paymentError}, {@code paymentReferenceCode} và {@code invoiceId} có
 * thể null (legacy rows).</p>
 *
 * @param id                   khóa chính của bill.
 * @param apartmentNumber      mã căn hộ.
 * @param billType             loại bill ({@code FIXED_COST}, {@code SERVICE_COST},
 *                             {@code CONTRIBUTION}, {@code ELECTRICITY},
 *                             {@code WATER}, {@code OTHER}).
 * @param amount               số tiền; luôn dùng {@link BigDecimal} để không mất
 *                             độ chính xác.
 * @param dueDate              ngày đến hạn, có thể null.
 * @param description          mô tả, có thể null.
 * @param status               {@code UNPAID} hoặc {@code PAID}.
 * @param createdAt            thời điểm tạo bill.
 * @param qrCodeUrl            URL QR thanh toán, có thể null.
 * @param transactionId        mã giao dịch, có thể null.
 * @param lastCheckTime        lần kiểm tra thanh toán gần nhất, có thể null.
 * @param paymentError         lỗi thanh toán gần nhất, có thể null.
 * @param paymentReferenceCode mã tham chiếu thanh toán, có thể null.
 * @param invoiceId            id hóa đơn liên kết, có thể null.
 * @param paid                 {@code true} khi {@code status == PAID}.
 */
@JsonIgnoreProperties(ignoreUnknown = true)
public record BillSnapshot(
        long id,
        String apartmentNumber,
        String billType,
        BigDecimal amount,
        LocalDate dueDate,
        String description,
        String status,
        LocalDateTime createdAt,
        String qrCodeUrl,
        String transactionId,
        LocalDateTime lastCheckTime,
        String paymentError,
        String paymentReferenceCode,
        Long invoiceId,
        boolean paid
) {
}
