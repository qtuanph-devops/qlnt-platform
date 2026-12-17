package com.example.demo.propertyclient.dto;

import java.util.List;

/**
 * Kết quả full-set sync apartment của resident.
 *
 * <p>Contract luôn trả ba array (có thể rỗng). Record chuẩn hóa null thành list
 * rỗng để caller không phải kiểm tra null.</p>
 *
 * @param added                          apartment number được thêm trong lần sync.
 * @param removed                        apartment number bị kết thúc occupancy.
 * @param firstOccupancyApartmentNumbers apartment number có occupancy
 *                                       {@code ACTIVE} đầu tiên; orchestrator
 *                                       dùng để gọi billing.
 */
public record SyncApartmentsResult(
        List<String> added,
        List<String> removed,
        List<String> firstOccupancyApartmentNumbers
) {
    public SyncApartmentsResult {
        added = added == null ? List.of() : List.copyOf(added);
        removed = removed == null ? List.of() : List.copyOf(removed);
        firstOccupancyApartmentNumbers = firstOccupancyApartmentNumbers == null
                ? List.of()
                : List.copyOf(firstOccupancyApartmentNumbers);
    }
}
